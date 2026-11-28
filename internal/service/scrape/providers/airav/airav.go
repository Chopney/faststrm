// Package airav 内置 Airav 刮削来源。
//
// Airav 聚合 Caribbeancom/1pondo/10musume/Pacopacomama 等来源；按番号搜索后从
// 详情页解析标题、演员、片商、日期、标签、封面与简介。
package airav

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

const defaultBaseURL = "https://airav.io"

var (
	videoBlockRe = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*oneVideo[^"]*"[^>]*>(.*?)</div>`)
	hrefRe       = regexp.MustCompile(`(?is)<a[^>]*href="([^"]+)"`)
	titleRe      = regexp.MustCompile(`(?is)<h5[^>]*>(.*?)</h5>`)
	numberRe     = regexp.MustCompile(`(?is)<li[^>]*>[^<]*番[^<]*<span[^>]*>([^<]+)</span>`)
	headingRe    = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*video-title[^"]*"[^>]*>.*?<h1[^>]*>(.*?)</h1>`)
	coverRe      = regexp.MustCompile(`(?is)<meta[^>]*property="og:image"[^>]*content="([^"]+)"`)
	actorRe      = regexp.MustCompile(`(?is)<a[^>]*href="[^"]*actor\?id=[^"]*"[^>]*>([^<]+)</a>`)
	studioRe     = regexp.MustCompile(`(?is)<a[^>]*href="[^"]*tag\?fid=[^"]*"[^>]*>([^<]+)</a>`)
	tagRe        = regexp.MustCompile(`(?is)<a[^>]*href="[^"]*tag\?tid=[^"]*"[^>]*>([^<]+)</a>`)
	releaseRe    = regexp.MustCompile(`(?is)<i[^>]*class="[^"]*fa-clock[^"]*"[^>]*>\s*</i>\s*([^<]+)`)
	plotRe       = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*video-info[^"]*"[^>]*>\s*<p[^>]*>(.*?)</p>`)
)

// Provider Airav 来源。
type Provider struct {
	baseURL string
	cookie  string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "airav",
		Name:         "Airav",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields: []string{
			"title", "plot", "release", "studio", "actors", "tags", "images", "externalIds",
		},
		RateLimit: 1,
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "Airav Base URL"},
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

// Search 搜索并选择标题包含番号的条目。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	code := strings.TrimSpace(q.Code)
	if code == "" {
		return nil, nil
	}
	target := fmt.Sprintf("%s/search_result?kw=%s", p.baseURL, url.QueryEscape(code))
	body, err := p.get(ctx, target)
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, nil
	}
	for _, block := range videoBlockRe.FindAllStringSubmatch(body, -1) {
		m := hrefRe.FindStringSubmatch(block[1])
		if m == nil {
			continue
		}
		href := absoluteURL(p.baseURL, clean(m[1]))
		title := first(titleRe, block[1])
		if strings.Contains(strings.ToUpper(title), strings.ToUpper(code)) {
			return []scrape.Candidate{{
				Provider:    "airav",
				ID:          href,
				Title:       code,
				ContentType: scrape.ContentAdult,
				Code:        code,
				Score:       0.85,
			}}, nil
		}
	}
	return nil, nil
}

// Fetch 解析 Airav 详情页。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	target := strings.TrimSpace(c.ID)
	if !strings.HasPrefix(target, "http") {
		return nil, fmt.Errorf("airav candidate 缺少详情 URL")
	}
	body, err := p.get(ctx, target)
	if err != nil {
		return nil, err
	}
	number := stripSourceLabel(first(numberRe, body))
	heading := first(headingRe, body)
	if number == "" || heading == "" {
		return nil, fmt.Errorf("airav 页面缺少番号/标题")
	}
	token, title := splitLeadingToken(heading)
	if strings.EqualFold(stripSourceLabel(token), number) {
		heading = title
	}
	meta := &scrape.Metadata{
		Provider:    "airav",
		ProviderID:  number,
		ContentType: scrape.ContentAdult,
		Title:       heading,
		Code:        number,
		Studio:      first(studioRe, body),
		Actors:      all(actorRe, body),
		Tags:        all(tagRe, body),
		Plot:        first(plotRe, body),
		ExternalIDs: map[string]string{"airav": target},
		SourceURL:   target,
	}
	if release := first(releaseRe, body); release != "" {
		meta.Release = normalizeDate(release)
		if len(meta.Release) >= 4 {
			meta.Year = atoi(meta.Release[:4])
		}
	}
	if cover := first(coverRe, body); cover != "" {
		u := absoluteURL(p.baseURL, cover)
		meta.PosterURLs = append(meta.PosterURLs, u)
		meta.ThumbURLs = append(meta.ThumbURLs, u)
	}
	return meta, nil
}

func (p *Provider) get(ctx context.Context, target string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,ja;q=0.8")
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
		return "", fmt.Errorf("airav HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

var sourceLabels = []string{"caribbeancom", "1pondo", "10musume", "pacopacomama"}

func stripSourceLabel(number string) string {
	folded := strings.ToLower(number)
	for _, label := range sourceLabels {
		if !strings.HasPrefix(folded, label) {
			continue
		}
		rest := number[len(label):]
		if strings.HasPrefix(rest, "_") || strings.HasPrefix(rest, "-") {
			rest = rest[1:]
		} else if rest == "" || rest[0] < '0' || rest[0] > '9' {
			continue
		}
		if rest != "" {
			return rest
		}
	}
	return number
}

func splitLeadingToken(s string) (string, string) {
	fields := strings.Fields(s)
	if len(fields) <= 1 {
		return s, ""
	}
	return fields[0], strings.Join(fields[1:], " ")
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

func normalizeDate(s string) string {
	s = strings.ReplaceAll(clean(s), "/", "-")
	if len(s) >= 10 {
		return s[:10]
	}
	return s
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
