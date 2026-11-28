// Package javlibrary 内置 JavLibrary 刮削来源。
//
// JavLibrary 按番号检索：/cn/vl_searchbyid.php?keyword=...，唯一命中会直接
// 302 到详情页；解析 video_id/title/date/length/maker/label/cast/genre 等。
package javlibrary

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

const defaultBaseURL = "https://www.javlibrary.com"

var (
	videoBlockRe = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*\bvideo\b[^"]*"[^>]*>(.*?)</div>`)
	anchorHrefRe = regexp.MustCompile(`(?is)<a[^>]*href="([^"]+)"[^>]*title="([^"]*)"`)
	anchorRevRe  = regexp.MustCompile(`(?is)<a[^>]*title="([^"]*)"[^>]*href="([^"]+)"`)
	canonicalRe  = regexp.MustCompile(`(?is)<link[^>]*rel="canonical"[^>]*href="([^"]+)"`)
	numberRe     = regexp.MustCompile(`(?is)<div[^>]*id="video_id"[^>]*>.*?<td[^>]*class="[^"]*text[^"]*"[^>]*>(.*?)</td>`)
	titleRe      = regexp.MustCompile(`(?is)<h3[^>]*class="[^"]*post-title[^"]*"[^>]*>.*?<a[^>]*>(.*?)</a>`)
	releaseRe    = regexp.MustCompile(`(?is)<div[^>]*id="video_date"[^>]*>.*?<td[^>]*class="[^"]*text[^"]*"[^>]*>(.*?)</td>`)
	runtimeRe    = regexp.MustCompile(`(?is)<div[^>]*id="video_length"[^>]*>.*?<span[^>]*class="[^"]*text[^"]*"[^>]*>(\d+)`)
	directorRe   = regexp.MustCompile(`(?is)<div[^>]*id="video_director"[^>]*>.*?<td[^>]*class="[^"]*text[^"]*"[^>]*>(.*?)</td>`)
	studioRe     = regexp.MustCompile(`(?is)<div[^>]*id="video_maker"[^>]*>.*?<td[^>]*class="[^"]*text[^"]*"[^>]*>(.*?)</td>`)
	publisherRe  = regexp.MustCompile(`(?is)<div[^>]*id="video_label"[^>]*>.*?<td[^>]*class="[^"]*text[^"]*"[^>]*>(.*?)</td>`)
	actorRe      = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*star[^"]*"[^>]*>\s*<a[^>]*>([^<]+)</a>`)
	tagRe        = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*genre[^"]*"[^>]*>\s*<a[^>]*>([^<]+)</a>`)
	coverRe      = regexp.MustCompile(`(?is)<img[^>]*id="video_jacket_img"[^>]*src="([^"]+)"`)
	scoreRe      = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*score[^"]*"[^>]*>\(([0-9.]+)\)`)
	anchorRe     = regexp.MustCompile(`(?is)<a[^>]*>([^<]+)</a>`)
)

// Provider JavLibrary 来源。
type Provider struct {
	baseURL string
	cookie  string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "javlibrary",
		Name:         "JavLibrary",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields: []string{
			"title", "release", "runtime", "rating", "studio", "publisher",
			"directors", "actors", "tags", "images", "externalIds",
		},
		RateLimit: 1,
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "JavLibrary Base URL"},
			"cookie":  map[string]any{"type": "string", "label": "Cookie（可选）", "default": "over18=18"},
		},
	}
}

// New 创建 Provider。
func New(cfg model.ScrapeProviderConfig) *Provider {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	cookie := "over18=18"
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

// Search 按番号检索。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	code := strings.TrimSpace(q.Code)
	if code == "" {
		return nil, nil
	}
	searchURL := fmt.Sprintf("%s/cn/vl_searchbyid.php?keyword=%s", p.baseURL, url.QueryEscape(code))
	body, finalURL, err := p.get(ctx, searchURL)
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, nil
	}
	// 唯一命中时直接是详情页。
	if number := first(numberRe, body); number != "" {
		target := finalURL
		if c := first(canonicalRe, body); c != "" {
			target = absoluteURL(p.baseURL, c)
		}
		if strings.EqualFold(number, code) || code == "" {
			return []scrape.Candidate{{
				Provider:    "javlibrary",
				ID:          target,
				Title:       code,
				ContentType: scrape.ContentAdult,
				Code:        code,
				Score:       0.9,
			}}, nil
		}
	}
	// 结果列表。
	var fallback string
	for _, block := range videoBlockRe.FindAllStringSubmatch(body, -1) {
		href, title := "", ""
		if m := anchorHrefRe.FindStringSubmatch(block[1]); m != nil {
			href, title = clean(m[1]), clean(m[2])
		} else if m := anchorRevRe.FindStringSubmatch(block[1]); m != nil {
			title, href = clean(m[1]), clean(m[2])
		}
		if href == "" {
			continue
		}
		target := absoluteURL(searchURL, href)
		if fallback == "" {
			fallback = target
		}
		if strings.Contains(strings.ToUpper(title), strings.ToUpper(code)) {
			return []scrape.Candidate{{
				Provider:    "javlibrary",
				ID:          target,
				Title:       title,
				ContentType: scrape.ContentAdult,
				Code:        code,
				Score:       0.9,
			}}, nil
		}
	}
	if fallback != "" {
		return []scrape.Candidate{{
			Provider: "javlibrary", ID: fallback, Title: code,
			ContentType: scrape.ContentAdult, Code: code, Score: 0.8,
		}}, nil
	}
	return nil, nil
}

// Fetch 解析详情页。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	target := strings.TrimSpace(c.ID)
	if !strings.HasPrefix(target, "http") {
		return nil, fmt.Errorf("javlibrary candidate 缺少详情 URL")
	}
	body, _, err := p.get(ctx, target)
	if err != nil {
		return nil, err
	}
	number := first(numberRe, body)
	title := first(titleRe, body)
	if number == "" || title == "" {
		return nil, fmt.Errorf("javlibrary 页面缺少番号/标题")
	}
	meta := &scrape.Metadata{
		Provider:    "javlibrary",
		ProviderID:  number,
		ContentType: scrape.ContentAdult,
		Title:       title,
		Code:        number,
		Studio:      stripTags(first(studioRe, body)),
		Publisher:   stripTags(first(publisherRe, body)),
		Directors:   anchorTexts(directorRe, body),
		Actors:      all(actorRe, body),
		Tags:        all(tagRe, body),
		ExternalIDs: map[string]string{"javlibrary": target},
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
	if score := first(scoreRe, body); score != "" {
		meta.Rating = atof(score)
	}
	if cover := first(coverRe, body); cover != "" {
		u := absoluteURL(p.baseURL, cover)
		meta.PosterURLs = append(meta.PosterURLs, u)
		meta.ThumbURLs = append(meta.ThumbURLs, u)
	}
	return meta, nil
}

func (p *Provider) get(ctx context.Context, target string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,ja;q=0.8")
	if p.cookie != "" {
		req.Header.Set("Cookie", p.cookie)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", resp.Request.URL.String(), nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("javlibrary HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", "", err
	}
	return string(data), resp.Request.URL.String(), nil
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

func links(re *regexp.Regexp, body string) []string {
	return all(re, body)
}

func anchorTexts(re *regexp.Regexp, body string) []string {
	block := first(re, body)
	if block == "" {
		return nil
	}
	return all(anchorRe, block)
}

func stripTags(s string) string {
	return strings.Join(strings.Fields(regexp.MustCompile(`(?is)<[^>]+>`).ReplaceAllString(s, " ")), " ")
}

func stripLink(s string) string {
	return clean(s)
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

func atof(s string) float64 {
	var f float64
	_, _ = fmt.Sscanf(strings.TrimSpace(s), "%f", &f)
	return f
}
