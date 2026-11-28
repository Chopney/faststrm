// Package avsox 内置 AVSOX 刮削来源。
//
// AVSOX 是 Vue SPA，元数据通过 Yii JSON API：先 GET 页面取 csrf-token，再
// POST /javu/data/api/search 与 /getMovie。相比 HTML 解析更稳定。
package avsox

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const defaultBaseURL = "https://avsox.click"

var csrfRe = regexp.MustCompile(`(?is)<meta[^>]*name="csrf-token"[^>]*content="([^"]+)"`)

// Provider AVSOX 来源。
type Provider struct {
	baseURL string
	lang    string
	cookie  string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "avsox",
		Name:         "AVSOX",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields: []string{
			"title", "plot", "year", "release", "runtime", "studio", "publisher",
			"series", "directors", "actors", "tags", "images", "externalIds",
		},
		RateLimit: 1,
		ConfigSchema: map[string]any{
			"baseUrl":  map[string]any{"type": "string", "label": "AVSOX Base URL"},
			"language": map[string]any{"type": "string", "label": "语言 cn/tw/ja/en", "default": "cn"},
			"cookie":   map[string]any{"type": "string", "label": "Cookie（可选）"},
		},
	}
}

// New 创建 Provider。
func New(cfg model.ScrapeProviderConfig) *Provider {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	lang := strings.ToLower(strings.TrimSpace(cfg.Language))
	switch lang {
	case "cn", "tw", "ja", "en":
	default:
		lang = "cn"
	}
	cookie := ""
	if cfg.Options != nil {
		cookie = strings.TrimSpace(cfg.Options["cookie"])
	}
	jar, _ := cookiejar.New(nil)
	client := scrape.NewHTTPClient(25 * time.Second)
	client.Jar = jar
	return &Provider{
		baseURL: base,
		lang:    lang,
		cookie:  cookie,
		client:  client,
	}
}

// Descriptor 实现 Provider。
func (p *Provider) Descriptor() scrape.Descriptor { return Descriptor() }

// Search 通过 AVSOX 搜索 API 按番号匹配。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	code := strings.TrimSpace(q.Code)
	if code == "" {
		code = strings.TrimSpace(q.Title)
	}
	if code == "" {
		return nil, nil
	}
	searchURL := fmt.Sprintf("%s/%s/search/%s", p.baseURL, p.lang, url.PathEscape(code))
	data, err := p.api(ctx, "search", []any{
		map[string]any{"search": code, "lang": p.lang},
		60,
		1,
	}, searchURL)
	if err != nil {
		return nil, err
	}
	var movies []struct {
		MovieID     string `json:"movieId"`
		MovieFanHao string `json:"movieFanHao"`
		Title       string `json:"title"`
		TitleCN     string `json:"title_cn"`
		TitleJA     string `json:"title_ja"`
		TitleEN     string `json:"title_en"`
		TitleTW     string `json:"title_tw"`
	}
	if err := json.Unmarshal(data, &movies); err != nil {
		return nil, fmt.Errorf("avsox search 解析失败: %w", err)
	}
	for _, m := range movies {
		if !strings.EqualFold(strings.TrimSpace(m.MovieFanHao), code) || m.MovieID == "" {
			continue
		}
		title := firstNonEmpty(m.Title, m.TitleCN, m.TitleJA, m.TitleEN, m.TitleTW)
		return []scrape.Candidate{{
			Provider:    "avsox",
			ID:          m.MovieID,
			Title:       title,
			ContentType: scrape.ContentAdult,
			Code:        m.MovieFanHao,
			Score:       0.95,
		}}, nil
	}
	return nil, nil
}

type avsoxName struct {
	StudioName   string `json:"studioName"`
	StudioNameCN string `json:"studioName_cn"`
	StudioNameJA string `json:"studioName_ja"`
	StudioNameEN string `json:"studioName_en"`
	StudioNameTW string `json:"studioName_tw"`
	LabelName    string `json:"labelName"`
	LabelNameCN  string `json:"labelName_cn"`
	LabelNameJA  string `json:"labelName_ja"`
	LabelNameEN  string `json:"labelName_en"`
	LabelNameTW  string `json:"labelName_tw"`
	SeriesName   string `json:"seriesName"`
	SeriesNameCN string `json:"seriesName_cn"`
	SeriesNameJA string `json:"seriesName_ja"`
	SeriesNameEN string `json:"seriesName_en"`
	SeriesNameTW string `json:"seriesName_tw"`
	StarName     string `json:"starName"`
	StarNameCN   string `json:"starName_cn"`
	StarNameJA   string `json:"starName_ja"`
	StarNameEN   string `json:"starName_en"`
	StarNameTW   string `json:"starName_tw"`
	DirectorName string `json:"directorName"`
	GenreName    string `json:"genreName"`
	GenreNameCN  string `json:"genreName_cn"`
	GenreNameJA  string `json:"genreName_ja"`
	GenreNameEN  string `json:"genreName_en"`
	GenreNameTW  string `json:"genreName_tw"`
}

type avsoxMovie struct {
	MovieID       string      `json:"movieId"`
	MovieFanHao   string      `json:"movieFanHao"`
	Title         string      `json:"title"`
	TitleJA       string      `json:"title_ja"`
	TitleEN       string      `json:"title_en"`
	TitleCN       string      `json:"title_cn"`
	TitleTW       string      `json:"title_tw"`
	ReleaseDate   string      `json:"releaseDate"`
	Length        int         `json:"length"`
	Description   string      `json:"description"`
	DescriptionJA string      `json:"description_ja"`
	DescriptionEN string      `json:"description_en"`
	DescriptionCN string      `json:"description_cn"`
	DescriptionTW string      `json:"description_tw"`
	PosterSmall   string      `json:"posterSmall"`
	PosterLarge   string      `json:"posterLarge"`
	SampleLarge   []string    `json:"sampleLarge"`
	Studio        *avsoxName  `json:"studio"`
	Star          []avsoxName `json:"star"`
	Genre         []avsoxName `json:"genre"`
	Director      *avsoxName  `json:"director"`
	Label         *avsoxName  `json:"label"`
	Series        *avsoxName  `json:"series"`
}

// Fetch 拉取 AVSOX 详情。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	id := strings.TrimSpace(c.ID)
	if id == "" {
		return nil, fmt.Errorf("avsox candidate id 为空")
	}
	referer := fmt.Sprintf("%s/%s/movies/%s", p.baseURL, p.lang, url.PathEscape(id))
	data, err := p.api(ctx, "getMovie", []any{id, p.lang}, referer)
	if err != nil {
		return nil, err
	}
	var m avsoxMovie
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("avsox getMovie 解析失败: %w", err)
	}
	if m.MovieFanHao == "" {
		return nil, fmt.Errorf("avsox 条目无番号: %s", id)
	}
	meta := &scrape.Metadata{
		Provider:    "avsox",
		ProviderID:  m.MovieID,
		ContentType: scrape.ContentAdult,
		Title:       firstNonEmpty(m.Title, m.TitleCN, m.TitleJA, m.TitleEN, m.TitleTW),
		Plot:        firstNonEmpty(m.Description, m.DescriptionCN, m.DescriptionJA, m.DescriptionEN, m.DescriptionTW),
		Code:        m.MovieFanHao,
		Release:     strings.TrimSpace(m.ReleaseDate),
		Runtime:     m.Length,
		SourceURL:   referer,
		ExternalIDs: map[string]string{"avsox": m.MovieID},
	}
	if len(meta.Release) >= 4 {
		meta.Year = atoi(meta.Release[:4])
	}
	meta.Studio = nameOf(m.Studio, "studio")
	meta.Publisher = nameOf(m.Label, "label")
	meta.Series = nameOf(m.Series, "series")
	if d := nameOf(m.Director, "director"); d != "" {
		meta.Directors = append(meta.Directors, d)
	}
	for _, s := range m.Star {
		if name := nameOf(&s, "star"); name != "" {
			meta.Actors = append(meta.Actors, name)
		}
	}
	for _, g := range m.Genre {
		if name := nameOf(&g, "genre"); name != "" {
			meta.Tags = append(meta.Tags, name)
		}
	}
	if m.PosterSmall != "" {
		meta.PosterURLs = append(meta.PosterURLs, m.PosterSmall)
	}
	if m.PosterLarge != "" {
		meta.ThumbURLs = append(meta.ThumbURLs, m.PosterLarge)
	}
	for _, s := range m.SampleLarge {
		if strings.TrimSpace(s) != "" {
			meta.FanartURLs = append(meta.FanartURLs, s)
		}
	}
	return meta, nil
}

func (p *Provider) api(ctx context.Context, method string, payload any, referer string) (json.RawMessage, error) {
	page, err := p.get(ctx, fmt.Sprintf("%s/%s/", p.baseURL, p.lang), referer)
	if err != nil {
		return nil, err
	}
	token := ""
	if m := csrfRe.FindStringSubmatch(page); m != nil {
		token = html.UnescapeString(m[1])
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/javu/data/api/%s", p.baseURL, method), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	req.Header.Set("Origin", p.baseURL)
	req.Header.Set("Referer", referer)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	if token != "" {
		req.Header.Set("X-CSRF-Token", token)
	}
	if p.cookie != "" {
		req.Header.Set("Cookie", p.cookie)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("avsox %s HTTP %d", method, resp.StatusCode)
	}
	var env struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&env); err != nil {
		return nil, err
	}
	if env.Code != http.StatusOK {
		return nil, fmt.Errorf("avsox %s API code=%d %s", method, env.Code, env.Message)
	}
	return env.Data, nil
}

func (p *Provider) get(ctx context.Context, target, referer string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	if p.cookie != "" {
		req.Header.Set("Cookie", p.cookie)
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("avsox HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func nameOf(n *avsoxName, prefix string) string {
	if n == nil {
		return ""
	}
	switch prefix {
	case "studio":
		return firstNonEmpty(n.StudioName, n.StudioNameCN, n.StudioNameJA, n.StudioNameEN, n.StudioNameTW)
	case "label":
		return firstNonEmpty(n.LabelName, n.LabelNameCN, n.LabelNameJA, n.LabelNameEN, n.LabelNameTW)
	case "series":
		return firstNonEmpty(n.SeriesName, n.SeriesNameCN, n.SeriesNameJA, n.SeriesNameEN, n.SeriesNameTW)
	case "star":
		return firstNonEmpty(n.StarName, n.StarNameCN, n.StarNameJA, n.StarNameEN, n.StarNameTW)
	case "director":
		return firstNonEmpty(n.DirectorName)
	case "genre":
		return firstNonEmpty(n.GenreName, n.GenreNameCN, n.GenreNameJA, n.GenreNameEN, n.GenreNameTW)
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}
