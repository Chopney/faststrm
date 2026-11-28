// Package fc2 内置 FC2（adult.contents.fc2.com）刮削来源。
//
// FC2 商品页由数字 ID 直接拼出 URL，不需要搜索接口；本 Provider 只做
// 「番号 → 商品页 → 标题/封面/样图/标签」的解析，不处理登录/购买。
package fc2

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

const defaultBaseURL = "https://adult.contents.fc2.com"

var (
	codeDigitsRe = regexp.MustCompile(`(?i)fc2[\s._-]*(?:ppv[\s._-]*)?(\d{5,8})`)
	plainDigits  = regexp.MustCompile(`^\d{5,8}$`)

	mainBlockRe = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*items_article_MainitemThumb[^"]*"[^>]*>(.*?)</div>`)
	altRe       = regexp.MustCompile(`(?is)<img[^>]*alt="([^"]*)"`)
	srcRe       = regexp.MustCompile(`(?is)<img[^>]*src="([^"]+)"`)
	sampleRe    = regexp.MustCompile(`(?is)<ul[^>]*class="[^"]*items_article_SampleImagesArea[^"]*"[^>]*>(.*?)</ul>`)
	hrefRe      = regexp.MustCompile(`(?is)<a[^>]*href="([^"]+)"`)
	releaseRe   = regexp.MustCompile(`(?:販売日|発売日)[^0-9]*(\d{4})[/-](\d{1,2})[/-](\d{1,2})`)
	headerRe    = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*items_article_headerInfo[^"]*"[^>]*>(.*?)</div>`)
	headerLink  = regexp.MustCompile(`(?is)<a[^>]*>([^<]+)</a>`)
	tagRe       = regexp.MustCompile(`(?is)<a[^>]*class="[^"]*tag[^"]*tagTag[^"]*"[^>]*>([^<]+)</a>`)
	descRe      = regexp.MustCompile(`(?is)<meta[^>]*name="description"[^>]*content="([^"]*)"`)
	articleRe   = regexp.MustCompile(`(?is)data-section="userInfo"`)
)

// Provider FC2 来源。
type Provider struct {
	baseURL string
	cookie  string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "fc2",
		Name:         "FC2",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields: []string{
			"title", "plot", "release", "studio", "tags", "images", "externalIds",
		},
		RateLimit: 1,
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "FC2 Base URL"},
			"cookie":  map[string]any{"type": "string", "label": "Cookie（可选，成人确认）"},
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

// Search 根据番号直接访问 FC2 商品页，存在则返回单个候选。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	digits := extractDigits(q.Code)
	if digits == "" {
		digits = extractDigits(q.Title)
	}
	if digits == "" {
		return nil, nil
	}
	body, err := p.getPage(ctx, digits)
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, nil
	}
	title := parseTitle(body)
	if title == "" && !articleRe.MatchString(body) {
		return nil, nil
	}
	c := scrape.Candidate{
		Provider:    "fc2",
		ID:          digits,
		Title:       title,
		ContentType: scrape.ContentAdult,
		Code:        "FC2-" + digits,
		Score:       0.99,
	}
	if poster := parsePoster(body); poster != "" {
		c.PosterURL = poster
	}
	return []scrape.Candidate{c}, nil
}

// Fetch 解析 FC2 商品页详情。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	digits := extractDigits(c.ID)
	if digits == "" {
		digits = extractDigits(c.Code)
	}
	if digits == "" {
		return nil, fmt.Errorf("fc2 candidate id 非法: %q", c.ID)
	}
	body, err := p.getPage(ctx, digits)
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, fmt.Errorf("fc2 商品页不存在: %s", digits)
	}
	title := parseTitle(body)
	if title == "" {
		return nil, fmt.Errorf("fc2 页面无标题: %s", digits)
	}
	meta := &scrape.Metadata{
		Provider:    "fc2",
		ProviderID:  digits,
		ContentType: scrape.ContentAdult,
		Title:       title,
		Code:        "FC2-" + digits,
		Studio:      parseStudio(body),
		Plot:        parsePlot(body),
		Tags:        parseTags(body),
		ExternalIDs: map[string]string{"fc2": digits},
		SourceURL:   p.articleURL(digits),
	}
	if release := parseRelease(body); release != "" {
		meta.Release = release
		if len(release) >= 4 {
			meta.Year = atoi(release[:4])
		}
	}
	if poster := parsePoster(body); poster != "" {
		meta.PosterURLs = append(meta.PosterURLs, poster)
		meta.ThumbURLs = append(meta.ThumbURLs, poster)
	}
	samples := parseSamples(body)
	if len(samples) > 0 {
		meta.FanartURLs = append(meta.FanartURLs, samples...)
		if len(meta.ThumbURLs) == 0 {
			meta.ThumbURLs = append(meta.ThumbURLs, samples[0])
		}
	}
	return meta, nil
}

func (p *Provider) articleURL(digits string) string {
	return p.baseURL + "/article/" + digits + "/"
}

func (p *Provider) getPage(ctx context.Context, digits string) (string, error) {
	url := p.articleURL(digits)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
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
		return "", fmt.Errorf("fc2 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func extractDigits(s string) string {
	s = strings.TrimSpace(s)
	if plainDigits.MatchString(s) {
		return s
	}
	if m := codeDigitsRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

func parseTitle(body string) string {
	if m := mainBlockRe.FindStringSubmatch(body); m != nil {
		if alt := altRe.FindStringSubmatch(m[1]); alt != nil {
			return cleanText(alt[1])
		}
	}
	return ""
}

func parsePoster(body string) string {
	if m := mainBlockRe.FindStringSubmatch(body); m != nil {
		if src := srcRe.FindStringSubmatch(m[1]); src != nil {
			return ensureHTTPS(cleanText(src[1]))
		}
	}
	return ""
}

func parseSamples(body string) []string {
	m := sampleRe.FindStringSubmatch(body)
	if m == nil {
		return nil
	}
	var out []string
	for _, h := range hrefRe.FindAllStringSubmatch(m[1], -1) {
		u := ensureHTTPS(cleanText(h[1]))
		if u != "" {
			out = append(out, u)
		}
	}
	return out
}

func parseRelease(body string) string {
	m := releaseRe.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return fmt.Sprintf("%s-%02d-%02d", m[1], atoi(m[2]), atoi(m[3]))
}

func parseStudio(body string) string {
	m := headerRe.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	links := headerLink.FindAllStringSubmatch(m[1], -1)
	if len(links) == 0 {
		return ""
	}
	return cleanText(links[len(links)-1][1])
}

func parseTags(body string) []string {
	var out []string
	seen := map[string]struct{}{}
	for _, m := range tagRe.FindAllStringSubmatch(body, -1) {
		tag := cleanText(m[1])
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}

func parsePlot(body string) string {
	if m := descRe.FindStringSubmatch(body); m != nil {
		return cleanText(m[1])
	}
	return ""
}

func cleanText(s string) string {
	s = html.UnescapeString(strings.TrimSpace(s))
	s = strings.Join(strings.Fields(s), " ")
	return s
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
