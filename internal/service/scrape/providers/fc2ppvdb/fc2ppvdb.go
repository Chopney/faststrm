// Package fc2ppvdb 内置 FC2PPVDB 刮削来源。
//
// 与官方 FC2 商品页互补：FC2PPVDB 通常保留标题/演员/标签，适合官方页失效或
// 需要演员信息时使用；按数字 ID 直达 /articles/{id}。
package fc2ppvdb

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const defaultBaseURL = "https://fc2ppvdb.com"

var (
	digitsRe   = regexp.MustCompile(`(?i)fc2[\s._-]*(?:ppv[\s._-]*)?(\d{5,8})`)
	plainRe    = regexp.MustCompile(`^\d{5,8}$`)
	titleRe    = regexp.MustCompile(`(?is)<h[12][^>]*class="[^"]*title[^"]*"[^>]*>(.*?)</h[12]>`)
	actorRe    = regexp.MustCompile(`(?is)<a[^>]*href="[^"]*/actresses/[^"]*"[^>]*>([^<]+)</a>`)
	coverRe    = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*article-image[^"]*"[^>]*>.*?<img[^>]*src="([^"]+)"`)
	tagRe      = regexp.MustCompile(`(?is)<a[^>]*href="[^"]*/tags/[^"]*"[^>]*>([^<]+)</a>`)
	timeRe     = regexp.MustCompile(`(?is)<time[^>]*datetime="([^"]+)"`)
	timeTextRe = regexp.MustCompile(`(?is)<time[^>]*>([^<]+)</time>`)
	dateRe     = regexp.MustCompile(`(\d{4})[-/](\d{1,2})[-/](\d{1,2})`)
)

// Provider FC2PPVDB 来源。
type Provider struct {
	baseURL string
	cookie  string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "fc2ppvdb",
		Name:         "FC2PPVDB",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields:       []string{"title", "release", "actors", "tags", "images", "externalIds"},
		RateLimit:    1,
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "FC2PPVDB Base URL"},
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

// Search 按 FC2 番号直达文章页。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	digits := extractDigits(q.Code)
	if digits == "" {
		digits = extractDigits(q.Title)
	}
	if digits == "" {
		return nil, nil
	}
	body, err := p.get(ctx, digits)
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, nil
	}
	if !titleRe.MatchString(body) {
		return nil, nil
	}
	return []scrape.Candidate{{
		Provider:    "fc2ppvdb",
		ID:          digits,
		Title:       "FC2-" + digits,
		ContentType: scrape.ContentAdult,
		Code:        "FC2-" + digits,
		Score:       0.9,
	}}, nil
}

// Fetch 解析 FC2PPVDB 文章页。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	digits := extractDigits(c.ID)
	if digits == "" {
		digits = extractDigits(c.Code)
	}
	if digits == "" {
		return nil, fmt.Errorf("fc2ppvdb candidate id 非法: %q", c.ID)
	}
	body, err := p.get(ctx, digits)
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, fmt.Errorf("fc2ppvdb 文章不存在: %s", digits)
	}
	title := first(titleRe, body)
	if title == "" {
		return nil, fmt.Errorf("fc2ppvdb 页面无标题: %s", digits)
	}
	meta := &scrape.Metadata{
		Provider:    "fc2ppvdb",
		ProviderID:  digits,
		ContentType: scrape.ContentAdult,
		Title:       title,
		Code:        "FC2-" + digits,
		Actors:      all(actorRe, body),
		Tags:        all(tagRe, body),
		ExternalIDs: map[string]string{"fc2ppvdb": digits},
		SourceURL:   p.baseURL + "/articles/" + digits,
	}
	if cover := first(coverRe, body); cover != "" {
		cover = ensureHTTPS(cover)
		meta.PosterURLs = append(meta.PosterURLs, cover)
		meta.ThumbURLs = append(meta.ThumbURLs, cover)
	}
	if release := parseRelease(body); release != "" {
		meta.Release = release
		if len(release) >= 4 {
			meta.Year = atoi(release[:4])
		}
	}
	return meta, nil
}

func (p *Provider) get(ctx context.Context, digits string) (string, error) {
	target := p.baseURL + "/articles/" + digits
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	req.Header.Set("Accept-Language", "ja,en;q=0.8")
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
		return "", fmt.Errorf("fc2ppvdb HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func extractDigits(s string) string {
	s = strings.TrimSpace(s)
	if plainRe.MatchString(s) {
		return s
	}
	if m := digitsRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

func parseRelease(body string) string {
	raw := first(timeRe, body)
	if raw == "" {
		raw = first(timeTextRe, body)
	}
	if m := dateRe.FindStringSubmatch(raw); m != nil {
		return fmt.Sprintf("%s-%02d-%02d", m[1], atoi(m[2]), atoi(m[3]))
	}
	return ""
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

func ensureHTTPS(u string) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	return u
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
