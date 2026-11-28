// Package javdb 内置 JavDB 刮削来源。
//
// JavDB 以番号搜索为主，详情页字段最全（片商/發行/系列/導演/類別/演員/评分）；
// 站点可能要求登录或 Cloudflare 校验，可通过 baseURL/cookie 配置。
package javdb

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

const defaultBaseURL = "https://javdb.com"

var (
	boxRe      = regexp.MustCompile(`(?is)<a[^>]*class="[^"]*box[^"]*"[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	boxTitleRe = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*video-title[^"]*"[^>]*>.*?<strong[^>]*>([^<]+)</strong>`)
	codeRe     = regexp.MustCompile(`(?is)data-clipboard-text="([^"]+)"`)
	titleRe    = regexp.MustCompile(`(?is)<h2[^>]*class="[^"]*title[^"]*"[^>]*>.*?<strong[^>]*class="[^"]*current-title[^"]*"[^>]*>(.*?)</strong>`)
	coverRe    = regexp.MustCompile(`(?is)<img[^>]*class="[^"]*video-cover[^"]*"[^>]*src="([^"]+)"`)
	anchorRe   = regexp.MustCompile(`(?is)<a[^>]*>([^<]+)</a>`)
	scoreRe    = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*score-stars[^"]*"[^>]*>.*?</span>\s*([0-9.]+)`)
)

// Provider JavDB 来源。
type Provider struct {
	baseURL string
	cookie  string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "javdb",
		Name:         "JavDB",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields: []string{
			"title", "release", "runtime", "studio", "publisher", "series",
			"directors", "actors", "tags", "images", "rating", "externalIds",
		},
		RateLimit: 1,
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "JavDB Base URL"},
			"cookie":  map[string]any{"type": "string", "label": "Cookie（可选，登录/Cloudflare）"},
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

// Search 按番号搜索并选第一条精确匹配。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	code := normalizeCode(q.Code)
	if code == "" {
		code = normalizeCode(q.Title)
	}
	if code == "" {
		return nil, nil
	}
	target := p.baseURL + "/search?q=" + url.QueryEscape(code) + "&locale=zh"
	body, err := p.get(ctx, target)
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, nil
	}
	if strings.Contains(body, `class="auth-view"`) || strings.Contains(body, "auth-view") {
		return nil, fmt.Errorf("javdb 需要登录 Cookie")
	}
	blocks := boxRe.FindAllStringSubmatch(body, -1)
	for _, b := range blocks {
		href := absoluteURL(p.baseURL, clean(b[1]))
		title := ""
		if m := boxTitleRe.FindStringSubmatch(b[2]); m != nil {
			title = clean(m[1])
		}
		if title == "" || normalizeCode(title) != code {
			continue
		}
		return []scrape.Candidate{{
			Provider:    "javdb",
			ID:          href,
			Title:       code,
			ContentType: scrape.ContentAdult,
			Code:        code,
			Score:       0.95,
		}}, nil
	}
	return nil, nil
}

// Fetch 解析 JavDB 详情页。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	target := strings.TrimSpace(c.ID)
	if !strings.HasPrefix(target, "http") {
		return nil, fmt.Errorf("javdb candidate 缺少详情 URL")
	}
	body, err := p.get(ctx, target)
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, fmt.Errorf("javdb 详情页不存在: %s", target)
	}
	if strings.Contains(body, "auth-view") {
		return nil, fmt.Errorf("javdb 需要登录 Cookie")
	}
	title := first(titleRe, body)
	if title == "" {
		return nil, fmt.Errorf("javdb 页面无标题")
	}
	code := normalizeCode(first(codeRe, body))
	if code == "" {
		code = normalizeCode(c.Code)
	}
	meta := &scrape.Metadata{
		Provider:    "javdb",
		ProviderID:  code,
		ContentType: scrape.ContentAdult,
		Title:       title,
		Code:        code,
		Studio:      firstLabel(body, "片商", "出版商"),
		Publisher:   firstLabel(body, "發行", "发行"),
		Series:      firstLabel(body, "系列"),
		Directors:   allLabel(body, "導演", "导演"),
		Actors:      allLabel(body, "演員", "演员"),
		Tags:        allLabel(body, "類別", "类别"),
		ExternalIDs: map[string]string{"javdb": target},
		SourceURL:   target,
	}
	if release := firstLabel(body, "日期", "發行日期", "发行日期"); release != "" {
		meta.Release = normalizeDate(release)
		if len(meta.Release) >= 4 {
			meta.Year = atoi(meta.Release[:4])
		}
	}
	if runtime := firstLabel(body, "時長", "时长"); runtime != "" {
		meta.Runtime = atoi(runtime)
	}
	if score := first(scoreRe, body); score != "" {
		meta.Rating = atof(score)
	}
	if cover := first(coverRe, body); cover != "" {
		cover = absoluteURL(p.baseURL, cover)
		meta.PosterURLs = append(meta.PosterURLs, cover)
		meta.ThumbURLs = append(meta.ThumbURLs, cover)
	}
	return meta, nil
}

func (p *Provider) get(ctx context.Context, target string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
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
		return "", fmt.Errorf("javdb HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func firstLabel(body string, labels ...string) string {
	block := labelBlock(body, labels...)
	if block == "" {
		return ""
	}
	if m := anchorRe.FindStringSubmatch(block); m != nil {
		return clean(m[1])
	}
	return clean(stripTags(block))
}

func allLabel(body string, labels ...string) []string {
	block := labelBlock(body, labels...)
	if block == "" {
		return nil
	}
	var out []string
	seen := map[string]struct{}{}
	for _, m := range anchorRe.FindAllStringSubmatch(block, -1) {
		v := clean(m[1])
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	if len(out) == 0 {
		if v := clean(stripTags(block)); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func labelBlock(body string, labels ...string) string {
	pattern := "(?is)(" + strings.Join(labels, "|") + `)\s*[:：]?\s*</strong>\s*<span[^>]*>(.*?)</span>`
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}
	m := re.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return m[2]
}

func stripTags(s string) string {
	re := regexp.MustCompile(`(?is)<[^>]+>`)
	return strings.Join(strings.Fields(re.ReplaceAllString(s, " ")), " ")
}

func normalizeCode(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	return s
}

func normalizeDate(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "/", "-")
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

func first(re *regexp.Regexp, body string) string {
	m := re.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return clean(m[1])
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
	started := false
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n = n*10 + int(r-'0')
			started = true
			continue
		}
		if started {
			break
		}
	}
	return n
}

func atof(s string) float64 {
	var f float64
	_, _ = fmt.Sscanf(strings.TrimSpace(s), "%f", &f)
	return f
}
