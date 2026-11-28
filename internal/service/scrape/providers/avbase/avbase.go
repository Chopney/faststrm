// Package avbase 内置 AVBase 刮削来源。
//
// AVBase 是 Next.js 站点，数据在 __NEXT_DATA__ JSON 中；按 /works?q= 搜索后
// 从 pageProps.work 解析作品。站点无公开 API，因此只读页面内嵌数据。
package avbase

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const defaultBaseURL = "https://www.avbase.net"

var (
	nextDataRe = regexp.MustCompile(`(?is)<script[^>]*id="__NEXT_DATA__"[^>]*>(.*?)</script>`)
	nonAlnumRe = regexp.MustCompile(`[^0-9a-z]+`)
	jsDateRe   = regexp.MustCompile(`^(?:[A-Za-z]{3} )?([A-Za-z]{3}) (\d{1,2}) (\d{4})`)
	months     = map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}
)

// Provider AVBase 来源。
type Provider struct {
	baseURL string
	cookie  string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "avbase",
		Name:         "AVBase",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields: []string{
			"title", "release", "runtime", "studio", "publisher", "series",
			"directors", "actors", "tags", "images", "externalIds",
		},
		RateLimit: 1,
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "AVBase Base URL"},
			"cookie":  map[string]any{"type": "string", "label": "Cookie（可选）"},
		},
	}
}

// New 创建 Provider。
func New(cfg model.ScrapeProviderConfig) *Provider {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	cookie := ""
	if cfg.Options != nil {
		cookie = strings.TrimSpace(cfg.Options["cookie"])
	}
	return &Provider{baseURL: base, cookie: cookie, client: &http.Client{Timeout: 25 * time.Second}}
}

// Descriptor 实现 Provider。
func (p *Provider) Descriptor() scrape.Descriptor { return Descriptor() }

type nextData struct {
	Props struct {
		PageProps struct {
			Works []work `json:"works"`
			Work  *work  `json:"work"`
		} `json:"pageProps"`
	} `json:"props"`
}

type work struct {
	WorkID  string `json:"work_id"`
	Prefix  string `json:"prefix"`
	Title   string `json:"title"`
	MinDate string `json:"min_date"`
	Casts   []struct {
		Actor struct {
			Name string `json:"name"`
		} `json:"actor"`
		Note string `json:"note"`
	} `json:"casts"`
	Genres   []nameItem `json:"genres"`
	Products []product  `json:"products"`
}

type nameItem struct {
	Name string `json:"name"`
}

type product struct {
	ProductID       string `json:"product_id"`
	Maker           string `json:"maker"`
	Label           string `json:"label"`
	Series          string `json:"series"`
	Director        string `json:"director"`
	Volume          string `json:"volume"`
	ImageURL        string `json:"image_url"`
	ThumbnailURL    string `json:"thumbnail_url"`
	SampleImageURLs []struct {
		L string `json:"l"`
		S string `json:"s"`
	} `json:"sample_image_urls"`
}

// Search 通过 /works?q= 搜索并精确匹配 work_id。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	code := strings.TrimSpace(q.Code)
	if code == "" {
		return nil, nil
	}
	key := workKey(code)
	forms := []string{code, strings.ReplaceAll(code, "-", "")}
	for _, form := range forms {
		target := p.baseURL + "/works?q=" + url.QueryEscape(form)
		body, err := p.get(ctx, target)
		if err != nil {
			return nil, err
		}
		data, err := parseNextData(body)
		if err != nil || data == nil {
			continue
		}
		for _, w := range data.Props.PageProps.Works {
			if workKey(w.WorkID) != key {
				continue
			}
			return []scrape.Candidate{{
				Provider:    "avbase",
				ID:          workURL(p.baseURL, w.Prefix, w.WorkID),
				Title:       w.Title,
				ContentType: scrape.ContentAdult,
				Code:        w.WorkID,
				Score:       0.85,
			}}, nil
		}
	}
	return nil, nil
}

// Fetch 解析作品详情。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	target := strings.TrimSpace(c.ID)
	if !strings.HasPrefix(target, "http") {
		return nil, fmt.Errorf("avbase candidate 缺少详情 URL")
	}
	body, err := p.get(ctx, target)
	if err != nil {
		return nil, err
	}
	data, err := parseNextData(body)
	if err != nil {
		return nil, err
	}
	if data == nil || data.Props.PageProps.Work == nil {
		return nil, fmt.Errorf("avbase 页面缺少 work 数据")
	}
	return buildMetadata(data.Props.PageProps.Work, target, p.baseURL), nil
}

func buildMetadata(w *work, sourceURL, baseURL string) *scrape.Metadata {
	meta := &scrape.Metadata{
		Provider:    "avbase",
		ProviderID:  w.WorkID,
		ContentType: scrape.ContentAdult,
		Title:       w.Title,
		Code:        w.WorkID,
		Release:     parseJSDate(w.MinDate),
		ExternalIDs: map[string]string{"avbase": w.WorkID},
		SourceURL:   sourceURL,
	}
	if len(meta.Release) >= 4 {
		meta.Year = atoi(meta.Release[:4])
	}
	for _, c := range w.Casts {
		if c.Actor.Name != "" {
			meta.Actors = append(meta.Actors, c.Actor.Name)
		}
	}
	for _, g := range w.Genres {
		if g.Name != "" {
			meta.Tags = append(meta.Tags, g.Name)
		}
	}
	if len(w.Products) == 0 {
		return meta
	}
	prod := pickProduct(w.Products)
	meta.Studio = prod.Maker
	meta.Publisher = prod.Label
	meta.Series = prod.Series
	if prod.Director != "" {
		meta.Directors = append(meta.Directors, prod.Director)
	}
	meta.Runtime = parseRuntime(prod.Volume)
	if prod.ThumbnailURL != "" {
		meta.PosterURLs = append(meta.PosterURLs, absoluteURL(baseURL, prod.ThumbnailURL))
	}
	if prod.ImageURL != "" {
		meta.ThumbURLs = append(meta.ThumbURLs, absoluteURL(baseURL, prod.ImageURL))
	}
	for _, s := range prod.SampleImageURLs {
		u := s.L
		if u == "" {
			u = s.S
		}
		if u != "" {
			meta.FanartURLs = append(meta.FanartURLs, u)
		}
	}
	return meta
}

func pickProduct(products []product) product {
	for _, p := range products {
		if p.ImageURL != "" || p.ThumbnailURL != "" {
			return p
		}
	}
	return products[0]
}

func parseNextData(body string) (*nextData, error) {
	m := nextDataRe.FindStringSubmatch(body)
	if m == nil {
		return nil, fmt.Errorf("avbase 缺少 __NEXT_DATA__")
	}
	var data nextData
	if err := json.Unmarshal([]byte(m[1]), &data); err != nil {
		return nil, err
	}
	return &data, nil
}

func workURL(base, prefix, id string) string {
	if prefix == "" {
		return base + "/works/" + url.PathEscape(id)
	}
	return base + "/works/" + url.PathEscape(prefix) + ":" + url.PathEscape(id)
}

func workKey(value string) string {
	compact := nonAlnumRe.ReplaceAllString(strings.ToLower(value), "")
	re := regexp.MustCompile(`\d+|[a-z]+`)
	parts := re.FindAllString(compact, -1)
	for i, part := range parts {
		if isDigits(part) {
			n, _ := strconv.Atoi(part)
			parts[i] = strconv.Itoa(n)
		}
	}
	return strings.Join(parts, "")
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func parseJSDate(s string) string {
	m := jsDateRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return ""
	}
	mon := months[strings.ToLower(m[1])]
	if mon == 0 {
		return ""
	}
	return fmt.Sprintf("%s-%02d-%02d", m[3], mon, atoi(m[2]))
}

func parseRuntime(s string) int {
	s = strings.TrimSpace(s)
	if parts := strings.Split(s, ":"); len(parts) == 3 {
		return atoi(parts[0])*60 + atoi(parts[1])
	}
	return atoi(s)
}

func (p *Provider) get(ctx context.Context, target string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	if p.cookie != "" {
		req.Header.Set("Cookie", p.cookie)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("avbase HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func absoluteURL(base, u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return ""
	}
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	if strings.HasPrefix(u, "http") {
		return u
	}
	b, err := url.Parse(base)
	if err != nil {
		return u
	}
	ref, err := url.Parse(u)
	if err != nil {
		return u
	}
	return b.ResolveReference(ref).String()
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
