// Package jav321 内置 Jav321 刮削来源。
//
// Jav321 的搜索是 POST /search 表单（字段 sn），命中后 301/302 到 /video/{id}；
// 详情页是传统 HTML，解析标题、品番、メーカー/シリーズ/出演者/ジャンル、封面与剧照。
package jav321

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const defaultBaseURL = "https://www.jav321.com"

var (
	titleRe   = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*panel-heading[^"]*"[^>]*>.*?<h3[^>]*>(.*?)</h3>`)
	numberRe  = regexp.MustCompile(`(?is)<b[^>]*>[^<]*品番[^<]*</b>\s*[:：]?\s*([^<]+)`)
	releaseRe = regexp.MustCompile(`(?is)<b[^>]*>[^<]*配信開始日[^<]*</b>\s*[:：]?\s*([^<]+)`)
	runtimeRe = regexp.MustCompile(`(?is)<b[^>]*>[^<]*収録時間[^<]*</b>\s*[:：]?\s*(\d+)`)
	posterRe  = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*panel-body[^"]*"[^>]*>.*?<img[^>]*src="([^"]+)"`)
	sampleRe  = regexp.MustCompile(`(?is)<a[^>]*href="[^"]*/snapshot/[^"]*"[^>]*>.*?<img[^>]*src="([^"]+)"`)
	plotRe    = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*col-md-12[^"]*"[^>]*>(.*?)</div>`)
	anchorRe  = regexp.MustCompile(`(?is)<a[^>]*>([^<]+)</a>`)
	brRe      = regexp.MustCompile(`(?is)<br\s*/?>`)
)

// Provider Jav321 来源。
type Provider struct {
	baseURL string
	cookie  string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "jav321",
		Name:         "Jav321",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields: []string{
			"title", "plot", "release", "runtime", "studio", "series",
			"actors", "tags", "images", "externalIds",
		},
		RateLimit: 1,
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "Jav321 Base URL"},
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
	return &Provider{
		baseURL: base,
		cookie:  cookie,
		client:  &http.Client{Timeout: 25 * time.Second},
	}
}

// Descriptor 实现 Provider。
func (p *Provider) Descriptor() scrape.Descriptor { return Descriptor() }

// Search POST /search，命中后返回重定向后的详情 URL。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	code := strings.TrimSpace(q.Code)
	if code == "" {
		return nil, nil
	}
	form := url.Values{"sn": {code}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/search", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	req.Header.Set("Referer", p.baseURL+"/")
	if p.cookie != "" {
		req.Header.Set("Cookie", p.cookie)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	finalURL := resp.Request.URL.String()
	text := string(body)
	if !strings.Contains(finalURL, "/video/") {
		// 少数情况下不跳转，尝试从搜索页 dropdown 找详情链接。
		if m := regexp.MustCompile(`(?is)href="([^"]*/video/[^"]+)"`).FindStringSubmatch(text); m != nil {
			finalURL = absoluteURL(p.baseURL, clean(m[1]))
		}
	}
	if !strings.Contains(finalURL, "/video/") {
		return nil, nil
	}
	number := fieldText(text, "品番")
	if number != "" && !strings.EqualFold(strings.TrimSpace(number), code) {
		return nil, nil
	}
	return []scrape.Candidate{{
		Provider:    "jav321",
		ID:          finalURL,
		Title:       code,
		ContentType: scrape.ContentAdult,
		Code:        code,
		Score:       0.9,
	}}, nil
}

// Fetch 解析 Jav321 详情页。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	target := strings.TrimSpace(c.ID)
	if !strings.HasPrefix(target, "http") {
		return nil, fmt.Errorf("jav321 candidate 缺少详情 URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	req.Header.Set("Accept-Language", "ja,en;q=0.8")
	if p.cookie != "" {
		req.Header.Set("Cookie", p.cookie)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jav321 HTTP %d", resp.StatusCode)
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	body := string(data)
	title := first(titleRe, body)
	number := fieldText(body, "品番")
	if title == "" || number == "" {
		return nil, fmt.Errorf("jav321 页面缺少标题/品番")
	}
	meta := &scrape.Metadata{
		Provider:    "jav321",
		ProviderID:  number,
		ContentType: scrape.ContentAdult,
		Title:       title,
		Code:        number,
		Studio:      firstLink(body, "メーカー"),
		Series:      firstLink(body, "シリーズ"),
		Actors:      allLinks(body, "出演者"),
		Tags:        allLinks(body, "ジャンル"),
		ExternalIDs: map[string]string{"jav321": target},
		SourceURL:   target,
	}
	if release := fieldText(body, "配信開始日"); release != "" {
		meta.Release = normalizeDate(release)
		if len(meta.Release) >= 4 {
			meta.Year = atoi(meta.Release[:4])
		}
	}
	if runtime := first(runtimeRe, body); runtime != "" {
		meta.Runtime = atoi(runtime)
	}
	if poster := first(posterRe, body); poster != "" {
		meta.PosterURLs = append(meta.PosterURLs, absoluteURL(p.baseURL, poster))
	}
	if plot := first(plotRe, body); plot != "" {
		meta.Plot = stripTags(plot)
	}
	for _, m := range sampleRe.FindAllStringSubmatch(body, -1) {
		u := absoluteURL(p.baseURL, clean(m[1]))
		if u != "" {
			meta.FanartURLs = append(meta.FanartURLs, u)
		}
	}
	if len(meta.FanartURLs) > 0 {
		meta.ThumbURLs = append(meta.ThumbURLs, meta.FanartURLs[0])
	}
	return meta, nil
}

func fieldText(body, label string) string {
	re := regexp.MustCompile(`(?is)<b[^>]*>[^<]*` + regexp.QuoteMeta(label) + `[^<]*</b>\s*[:：]?\s*([^<]+)`)
	m := re.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return clean(m[1])
}

func firstLink(body, label string) string {
	links := allLinks(body, label)
	if len(links) == 0 {
		return ""
	}
	return links[0]
}

func allLinks(body, label string) []string {
	re := regexp.MustCompile(`(?is)<b[^>]*>[^<]*` + regexp.QuoteMeta(label) + `[^<]*</b>(.*?)(?:<br\s*/?>|</p>)`)
	m := re.FindStringSubmatch(body)
	if m == nil {
		return nil
	}
	var out []string
	seen := map[string]struct{}{}
	for _, a := range anchorRe.FindAllStringSubmatch(m[1], -1) {
		v := clean(a[1])
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func first(re *regexp.Regexp, body string) string {
	m := re.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return clean(m[1])
}

func normalizeDate(s string) string {
	s = clean(s)
	s = strings.ReplaceAll(s, "/", "-")
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

func stripTags(s string) string {
	return clean(brRe.ReplaceAllString(regexp.MustCompile(`(?is)<[^>]+>`).ReplaceAllString(s, " "), " "))
}

func clean(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(strings.TrimSpace(s))), " ")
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
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}
