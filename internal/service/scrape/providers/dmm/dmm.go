// Package dmm 内置 DMM/FANZA 刮削来源（video.dmm.co.jp GraphQL）。
//
// 由番号推导 DMM cid（字母前缀 + 5 位补零数字），直接查 ppvContent，不需要搜索页。
package dmm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const defaultBaseURL = "https://api.video.dmm.co.jp/graphql"

const digitalQuery = `query FetchDigitalContent($id: ID!) {
  ppvContent(id: $id) {
    title
    description
    deliveryStartDate
    duration
    actresses { name }
    directors { name }
    series { name }
    maker { name }
    label { name }
    genres { name }
    packageImage { largeUrl mediumUrl }
    sampleImages { imageUrl largeImageUrl }
    sample2DMovie { highestMovieUrl }
  }
  reviewSummary(contentId: $id) { average }
}`

var codeRe = regexp.MustCompile(`(?i)^([a-z]+)[-_]?(\d+)$`)

// Provider DMM 来源。
type Provider struct {
	baseURL string
	cookie  string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "dmm",
		Name:         "DMM/FANZA",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields: []string{
			"title", "plot", "year", "release", "runtime", "rating",
			"studio", "publisher", "series", "directors", "actors", "tags", "images", "externalIds",
		},
		RateLimit: 2,
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "DMM GraphQL URL"},
			"cookie":  map[string]any{"type": "string", "label": "Cookie（可选）"},
		},
	}
}

// New 创建 Provider。
func New(cfg model.ScrapeProviderConfig) *Provider {
	base := strings.TrimSpace(cfg.BaseURL)
	if base == "" {
		base = defaultBaseURL
	}
	cookie := ""
	if cfg.Options != nil {
		cookie = strings.TrimSpace(cfg.Options["cookie"])
	}
	return &Provider{
		baseURL: base,
		cookie:  cookie,
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

// Descriptor 实现 Provider。
func (p *Provider) Descriptor() scrape.Descriptor { return Descriptor() }

type digitalContent struct {
	Title         string `json:"title"`
	Description   string `json:"description"`
	DeliveryStart string `json:"deliveryStartDate"`
	Duration      int    `json:"duration"`
	Actresses     []struct {
		Name string `json:"name"`
	} `json:"actresses"`
	Directors []struct {
		Name string `json:"name"`
	} `json:"directors"`
	Series *struct {
		Name string `json:"name"`
	} `json:"series"`
	Maker *struct {
		Name string `json:"name"`
	} `json:"maker"`
	Label *struct {
		Name string `json:"name"`
	} `json:"label"`
	Genres []struct {
		Name string `json:"name"`
	} `json:"genres"`
	PackageImage *struct {
		LargeURL  string `json:"largeUrl"`
		MediumURL string `json:"mediumUrl"`
	} `json:"packageImage"`
	SampleImages []struct {
		ImageURL      string `json:"imageUrl"`
		LargeImageURL string `json:"largeImageUrl"`
	} `json:"sampleImages"`
	Sample2DMovie *struct {
		HighestMovieURL string `json:"highestMovieUrl"`
	} `json:"sample2DMovie"`
}

type digitalResponse struct {
	Data struct {
		PPVContent    *digitalContent `json:"ppvContent"`
		ReviewSummary *struct {
			Average float64 `json:"average"`
		} `json:"reviewSummary"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// Search 由番号推导 cid，查询 ppvContent 是否存在。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	code := strings.TrimSpace(q.Code)
	if code == "" {
		return nil, nil
	}
	for _, cid := range cidCandidates(code) {
		data, err := p.query(ctx, cid)
		if err != nil {
			return nil, err
		}
		if data == nil || data.Title == "" {
			continue
		}
		return []scrape.Candidate{{
			Provider:    "dmm",
			ID:          cid,
			Title:       data.Title,
			ContentType: scrape.ContentAdult,
			Code:        code,
			Score:       0.92,
		}}, nil
	}
	return nil, nil
}

// Fetch 查询 DMM 详情。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	cid := strings.TrimSpace(c.ID)
	if cid == "" {
		cid = strings.ToLower(strings.ReplaceAll(c.Code, "-", ""))
	}
	if cid == "" {
		return nil, fmt.Errorf("dmm candidate id 为空")
	}
	data, err := p.query(ctx, cid)
	if err != nil {
		return nil, err
	}
	if data == nil || data.Title == "" {
		return nil, fmt.Errorf("dmm 条目不存在: %s", cid)
	}
	meta := &scrape.Metadata{
		Provider:    "dmm",
		ProviderID:  cid,
		ContentType: scrape.ContentAdult,
		Title:       data.Title,
		Plot:        data.Description,
		Release:     normalizeDate(data.DeliveryStart),
		Runtime:     data.Duration / 60,
		Code:        c.Code,
		SourceURL:   "https://video.dmm.co.jp/av/content/?id=" + cid,
		ExternalIDs: map[string]string{"dmm": cid},
	}
	if len(meta.Release) >= 4 {
		meta.Year = atoi(meta.Release[:4])
	}
	if data.Maker != nil {
		meta.Studio = data.Maker.Name
	}
	if data.Label != nil {
		meta.Publisher = data.Label.Name
	}
	if data.Series != nil {
		meta.Series = data.Series.Name
	}
	for _, a := range data.Actresses {
		if a.Name != "" {
			meta.Actors = append(meta.Actors, a.Name)
		}
	}
	for _, d := range data.Directors {
		if d.Name != "" {
			meta.Directors = append(meta.Directors, d.Name)
		}
	}
	for _, g := range data.Genres {
		if g.Name != "" {
			meta.Tags = append(meta.Tags, g.Name)
		}
	}
	if data.PackageImage != nil {
		if data.PackageImage.MediumURL != "" {
			meta.PosterURLs = append(meta.PosterURLs, data.PackageImage.MediumURL)
		}
		u := firstNonEmpty(data.PackageImage.LargeURL, data.PackageImage.MediumURL)
		if u != "" {
			meta.ThumbURLs = append(meta.ThumbURLs, u)
		}
	}
	for _, s := range data.SampleImages {
		u := firstNonEmpty(s.LargeImageURL, s.ImageURL)
		if u != "" {
			meta.FanartURLs = append(meta.FanartURLs, u)
		}
	}
	// rating 通过 query 额外返回，单独查一次会多一次请求；P1 暂不解析。
	return meta, nil
}

func (p *Provider) query(ctx context.Context, cid string) (*digitalContent, error) {
	body, err := json.Marshal(map[string]any{
		"query":     digitalQuery,
		"variables": map[string]any{"id": cid},
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	if p.cookie != "" {
		req.Header.Set("Cookie", p.cookie)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("dmm HTTP %d", resp.StatusCode)
	}
	var out digitalResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("dmm graphql: %s", out.Errors[0].Message)
	}
	return out.Data.PPVContent, nil
}

func cidCandidates(code string) []string {
	code = strings.TrimSpace(code)
	m := codeRe.FindStringSubmatch(code)
	if m == nil {
		// 已经是 cid 形式（如 bxa00002）也接受。
		cid := strings.ToLower(strings.ReplaceAll(code, "-", ""))
		if cid != "" {
			return []string{cid}
		}
		return nil
	}
	prefix := strings.ToLower(m[1])
	digits := m[2]
	padded := fmt.Sprintf("%05d", atoi(digits))
	raw := prefix + digits
	out := []string{prefix + padded}
	if raw != out[0] {
		out = append(out, raw)
	}
	return out
}

func normalizeDate(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		return strings.ReplaceAll(s[:10], "/", "-")
	}
	return s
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
	n, _ := strconv.Atoi(s)
	return n
}
