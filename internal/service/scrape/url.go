package scrape

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/wabisabi926/faststrm/internal/model"
)

// URLResolution 从详情页 URL 解析出的来源与候选。
type URLResolution struct {
	Provider  string
	Candidate Candidate
}

var (
	tmdbPathRe   = regexp.MustCompile(`^/(movie|tv)/(\d+)`)
	javbusCodeRe = regexp.MustCompile(`(?i)[a-z]{2,8}[-_]?\d{2,5}`)
	fc2PathRe    = regexp.MustCompile(`^/article/(\d+)`)
	fc2ppvdbRe   = regexp.MustCompile(`^/articles/(\d+)`)
	avsoxPathRe  = regexp.MustCompile(`^/(?:cn|tw|ja|en)/movies/([^/]+)`)
	avbasePathRe = regexp.MustCompile(`^/works/(.+)$`)
	javdbPathRe  = regexp.MustCompile(`^/v/([^/]+)`)
	scenePathRe  = regexp.MustCompile(`^/scenes/([^/]+)`)
)

// ResolveSourceURL 校验并解析用户输入的详情页 URL。
//
// 只接受当前已注册且已启用的来源域名；不支持/未启用的站点直接报错，避免任意 URL SSRF。
func ResolveSourceURL(raw string, cfg model.ScrapeSettings, registry *Registry) (URLResolution, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return URLResolution{}, fmt.Errorf("请输入详情页链接")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return URLResolution{}, fmt.Errorf("无效的 URL")
	}
	host := strings.ToLower(u.Hostname())
	path := u.Path

	enabled := func(id string) bool {
		return cfg.Providers[id].Enabled
	}
	failDisabled := func(id, name string) (URLResolution, error) {
		return URLResolution{}, fmt.Errorf("%s 站点未启用，请先在刮削设置中开启", name)
	}

	// TMDB
	if hostMatches(host, "themoviedb.org") {
		if !enabled("tmdb") {
			return failDisabled("tmdb", "TMDB")
		}
		m := tmdbPathRe.FindStringSubmatch(path)
		if m == nil {
			return URLResolution{}, fmt.Errorf("无法识别 TMDB 电影/剧集链接")
		}
		ct := ContentMovie
		if m[1] == "tv" {
			ct = ContentTVShow
		}
		return URLResolution{Provider: "tmdb", Candidate: Candidate{
			Provider: "tmdb", ID: m[2], ContentType: ct, Score: 1,
		}}, nil
	}

	// FC2 官方
	if hostMatches(host, "adult.contents.fc2.com") {
		if !enabled("fc2") {
			return failDisabled("fc2", "FC2")
		}
		m := fc2PathRe.FindStringSubmatch(path)
		if m == nil {
			return URLResolution{}, fmt.Errorf("无法识别 FC2 商品链接")
		}
		return URLResolution{Provider: "fc2", Candidate: Candidate{
			Provider: "fc2", ID: m[1], Code: "FC2-" + m[1],
			Title: "FC2-" + m[1], ContentType: ContentAdult, Score: 1,
		}}, nil
	}
	if hostMatches(host, "fc2ppvdb.com") {
		if !enabled("fc2ppvdb") {
			return failDisabled("fc2ppvdb", "FC2PPVDB")
		}
		m := fc2ppvdbRe.FindStringSubmatch(path)
		if m == nil {
			return URLResolution{}, fmt.Errorf("无法识别 FC2PPVDB 文章链接")
		}
		return URLResolution{Provider: "fc2ppvdb", Candidate: Candidate{
			Provider: "fc2ppvdb", ID: m[1], Code: "FC2-" + m[1],
			Title: "FC2-" + m[1], ContentType: ContentAdult, Score: 1,
		}}, nil
	}

	// JavBus
	if hostMatches(host, "javbus.com") {
		if !enabled("javbus") {
			return failDisabled("javbus", "JavBus")
		}
		code := strings.ToUpper(strings.Trim(strings.TrimSpace(path), "/"))
		if !javbusCodeRe.MatchString(code) || strings.Contains(code, "/") {
			return URLResolution{}, fmt.Errorf("无法识别 JavBus 番号链接")
		}
		return URLResolution{Provider: "javbus", Candidate: Candidate{
			Provider: "javbus", ID: raw, Code: code, Title: code,
			ContentType: ContentAdult, Score: 1,
		}}, nil
	}

	// JavDB
	if hostMatches(host, "javdb.com") {
		if !enabled("javdb") {
			return failDisabled("javdb", "JavDB")
		}
		if javdbPathRe.FindStringSubmatch(path) == nil {
			return URLResolution{}, fmt.Errorf("无法识别 JavDB 详情链接")
		}
		return URLResolution{Provider: "javdb", Candidate: Candidate{
			Provider: "javdb", ID: raw, ContentType: ContentAdult, Score: 1,
		}}, nil
	}

	// JavLibrary
	if hostMatches(host, "javlibrary.com") {
		if !enabled("javlibrary") {
			return failDisabled("javlibrary", "JavLibrary")
		}
		if !strings.Contains(path, "/cn/") && !strings.Contains(path, "/ja/") && !strings.Contains(path, "/en/") {
			return URLResolution{}, fmt.Errorf("无法识别 JavLibrary 详情链接")
		}
		return URLResolution{Provider: "javlibrary", Candidate: Candidate{
			Provider: "javlibrary", ID: raw, ContentType: ContentAdult, Score: 1,
		}}, nil
	}

	// AVBase
	if hostMatches(host, "avbase.net") {
		if !enabled("avbase") {
			return failDisabled("avbase", "AVBase")
		}
		m := avbasePathRe.FindStringSubmatch(path)
		if m == nil {
			return URLResolution{}, fmt.Errorf("无法识别 AVBase 作品链接")
		}
		return URLResolution{Provider: "avbase", Candidate: Candidate{
			Provider: "avbase", ID: raw, ContentType: ContentAdult, Score: 1,
		}}, nil
	}

	// Airav
	if hostMatches(host, "airav.io") {
		if !enabled("airav") {
			return failDisabled("airav", "Airav")
		}
		if !strings.HasPrefix(path, "/video/") {
			return URLResolution{}, fmt.Errorf("无法识别 Airav 视频链接")
		}
		return URLResolution{Provider: "airav", Candidate: Candidate{
			Provider: "airav", ID: raw, ContentType: ContentAdult, Score: 1,
		}}, nil
	}

	// Jav321
	if hostMatches(host, "jav321.com") {
		if !enabled("jav321") {
			return failDisabled("jav321", "Jav321")
		}
		if !strings.HasPrefix(path, "/video/") {
			return URLResolution{}, fmt.Errorf("无法识别 Jav321 视频链接")
		}
		return URLResolution{Provider: "jav321", Candidate: Candidate{
			Provider: "jav321", ID: raw, ContentType: ContentAdult, Score: 1,
		}}, nil
	}

	// AVSOX
	if hostMatches(host, "avsox.click") {
		if !enabled("avsox") {
			return failDisabled("avsox", "AVSOX")
		}
		m := avsoxPathRe.FindStringSubmatch(path)
		if m == nil {
			return URLResolution{}, fmt.Errorf("无法识别 AVSOX 影片链接")
		}
		return URLResolution{Provider: "avsox", Candidate: Candidate{
			Provider: "avsox", ID: m[1], ContentType: ContentAdult, Score: 1,
		}}, nil
	}

	// DMM / FANZA
	if hostMatches(host, "video.dmm.co.jp") || hostMatches(host, "www.dmm.co.jp") || hostMatches(host, "dmm.co.jp") {
		if !enabled("dmm") {
			return failDisabled("dmm", "DMM")
		}
		cid := u.Query().Get("id")
		if cid == "" {
			cid = u.Query().Get("cid")
		}
		if cid == "" {
			return URLResolution{}, fmt.Errorf("DMM 链接缺少 id/cid 参数")
		}
		return URLResolution{Provider: "dmm", Candidate: Candidate{
			Provider: "dmm", ID: strings.ToLower(cid), ContentType: ContentAdult, Score: 1,
		}}, nil
	}

	// ThePornDB
	if hostMatches(host, "theporndb.net") {
		if !enabled("theporndb") {
			return failDisabled("theporndb", "ThePornDB")
		}
		m := scenePathRe.FindStringSubmatch(path)
		if m == nil {
			return URLResolution{}, fmt.Errorf("无法识别 ThePornDB 场景链接")
		}
		return URLResolution{Provider: "theporndb", Candidate: Candidate{
			Provider: "theporndb", ID: m[1], ContentType: ContentAdult, Score: 1,
		}}, nil
	}

	return URLResolution{}, fmt.Errorf("不支持的站点链接：%s", host)
}

func hostMatches(host, suffix string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	suffix = strings.ToLower(strings.TrimSpace(suffix))
	return host == suffix || strings.HasSuffix(host, "."+suffix)
}
