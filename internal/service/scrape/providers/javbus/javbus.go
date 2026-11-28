// Package javbus 内置 JavBus 刮削来源。
//
// JavBus 支持按番号直达详情页（{base}/{code}），无需先搜索；解析失败时再走
// 站内搜索兜底。页面为 HTML，站点可能要求 Cookie/更换域名，均通过 baseURL/cookie 配置。
package javbus

import (
	"context"
	"fmt"
	"html"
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

const defaultBaseURL = "https://www.javbus.com"

var (
	titleRe     = regexp.MustCompile(`(?is)<h3[^>]*>(.*?)</h3>`)
	numberRe    = regexp.MustCompile(`(?is)(?:識別碼|识别码)\s*:?\s*</span>\s*<span[^>]*>([^<]+)</span>`)
	actorRe     = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*star-name[^"]*"[^>]*>\s*<a[^>]*>([^<]+)</a>`)
	coverRe     = regexp.MustCompile(`(?is)<a[^>]*class="[^"]*bigImage[^"]*"[^>]*href="([^"]+)"`)
	releaseRe   = regexp.MustCompile(`(?is)(?:發行日期|发行日期)\s*:?\s*</span>\s*([^<]+)`)
	runtimeRe   = regexp.MustCompile(`(?is)(?:長度|长度)\s*:?\s*</span>\s*(\d+)`)
	studioRe    = regexp.MustCompile(`(?is)<a[^>]*href="[^"]*/studio/[^"]*"[^>]*>([^<]+)</a>`)
	publisherRe = regexp.MustCompile(`(?is)<a[^>]*href="[^"]*/label/[^"]*"[^>]*>([^<]+)</a>`)
	directorRe  = regexp.MustCompile(`(?is)<a[^>]*href="[^"]*/director/[^"]*"[^>]*>([^<]+)</a>`)
	seriesRe    = regexp.MustCompile(`(?is)<a[^>]*href="[^"]*/series/[^"]*"[^>]*>([^<]+)</a>`)
	tagRe       = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*genre[^"]*"[^>]*>.*?<a[^>]*>([^<]+)</a>`)
	sampleRe    = regexp.MustCompile(`(?is)<div[^>]*id="sample-waterfall"[^>]*>(.*?)</div>`)
	sampleHref  = regexp.MustCompile(`(?is)<a[^>]*href="([^"]+)"`)
	movieBoxRe  = regexp.MustCompile(`(?is)<a[^>]*class="[^"]*movie-box[^"]*"[^>]*href="([^"]+)"`)
	dateRe      = regexp.MustCompile(`(?is)<date[^>]*>([^<]+)</date>`)
)

// Provider JavBus 来源。
type Provider struct {
	baseURL string
	cookie  string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "javbus",
		Name:         "JavBus",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields: []string{
			"title", "release", "runtime", "studio", "publisher", "series",
			"directors", "actors", "tags", "images", "externalIds",
		},
		RateLimit: 1,
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "JavBus Base URL"},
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
	cookie := "existmag=mag; dv=1"
	if cfg.Options != nil && strings.TrimSpace(cfg.Options["cookie"]) != "" {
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

// Search 先直达详情页，失败后走站内搜索。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	code := normalizeCode(q.Code)
	if code == "" {
		code = normalizeCode(q.Title)
	}
	if code == "" {
		return nil, nil
	}
	direct := p.baseURL + "/" + url.PathEscape(code)
	body, err := p.get(ctx, direct)
	if err != nil {
		return nil, err
	}
	if body != "" && titleRe.MatchString(body) {
		return []scrape.Candidate{{
			Provider:    "javbus",
			ID:          direct,
			Title:       code,
			ContentType: scrape.ContentAdult,
			Code:        code,
			Score:       0.95,
		}}, nil
	}

	searchURL := p.baseURL + "/search/" + url.PathEscape(code) + "&type=&parent=ce"
	body, err = p.get(ctx, searchURL)
	if err != nil || body == "" {
		return nil, err
	}
	links := movieBoxRe.FindAllStringSubmatch(body, -1)
	dates := dateRe.FindAllStringSubmatch(body, -1)
	for i, m := range links {
		href := absoluteURL(p.baseURL, clean(m[1]))
		if href == "" {
			continue
		}
		found := ""
		if i < len(dates) {
			found = normalizeCode(dates[i][1])
		}
		if found == code || i == 0 {
			return []scrape.Candidate{{
				Provider:    "javbus",
				ID:          href,
				Title:       code,
				ContentType: scrape.ContentAdult,
				Code:        code,
				Score:       0.9,
			}}, nil
		}
	}
	return nil, nil
}

// Fetch 解析 JavBus 详情页。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	target := strings.TrimSpace(c.ID)
	if !strings.HasPrefix(target, "http") {
		target = p.baseURL + "/" + url.PathEscape(normalizeCode(c.Code))
	}
	body, err := p.get(ctx, target)
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, fmt.Errorf("javbus 详情页不存在: %s", target)
	}
	title := first(titleRe, body)
	if title == "" {
		return nil, fmt.Errorf("javbus 页面无标题")
	}
	code := normalizeCode(first(numberRe, body))
	if code == "" {
		code = normalizeCode(c.Code)
	}
	meta := &scrape.Metadata{
		Provider:    "javbus",
		ProviderID:  code,
		ContentType: scrape.ContentAdult,
		Title:       title,
		Code:        code,
		Studio:      first(studioRe, body),
		Publisher:   first(publisherRe, body),
		Series:      first(seriesRe, body),
		Directors:   all(directorRe, body),
		Actors:      all(actorRe, body),
		Tags:        all(tagRe, body),
		ExternalIDs: map[string]string{"javbus": target},
		SourceURL:   target,
	}
	if release := first(releaseRe, body); release != "" {
		meta.Release = normalizeDate(release)
		if len(meta.Release) >= 4 {
			meta.Year = atoi(meta.Release[:4])
		}
	}
	if runtime := first(runtimeRe, body); runtime != "" {
		meta.Runtime = atoi(runtime)
	}
	if cover := first(coverRe, body); cover != "" {
		meta.PosterURLs = append(meta.PosterURLs, absoluteURL(p.baseURL, cover))
		meta.ThumbURLs = append(meta.ThumbURLs, absoluteURL(p.baseURL, cover))
	}
	if block := sampleRe.FindStringSubmatch(body); block != nil {
		for _, href := range sampleHref.FindAllStringSubmatch(block[1], -1) {
			u := absoluteURL(p.baseURL, clean(href[1]))
			if u != "" {
				meta.FanartURLs = append(meta.FanartURLs, u)
			}
		}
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
		return "", fmt.Errorf("javbus HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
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

func all(re *regexp.Regexp, body string) []string {
	var out []string
	seen := map[string]struct{}{}
	for _, m := range re.FindAllStringSubmatch(body, -1) {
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
	return out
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
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
