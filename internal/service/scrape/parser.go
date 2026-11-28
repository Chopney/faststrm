package scrape

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	reSeasonEp    = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s(\d{1,2})[\s._-]*e(\d{1,3})(?:[^a-z0-9]|$)`)
	reSeasonEpAlt = regexp.MustCompile(`(?i)(?:^|[^0-9])(\d{1,2})x(\d{1,3})(?:[^0-9]|$)`)
	reCNSeasonEp  = regexp.MustCompile(`第\s*(\d+)\s*季.*?第\s*(\d+)\s*集`)
	reYear        = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)\d{2})(?:[^0-9]|$)`)
	reFC2         = regexp.MustCompile(`(?i)fc2[\s._-]*(?:ppv[\s._-]*)?(\d{5,8})`)
	reDateCode    = regexp.MustCompile(`(?:^|[^0-9])(\d{6})[-_](\d{3})(?:[^0-9]|$)`)
	reCode        = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])([a-z]{2,6})[-_](\d{2,5})(?:[^a-z0-9]|$)`)
	reBrackets    = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|（[^）]*）|【[^】]*】`)
	reNoise       = regexp.MustCompile(`(?i)\b(?:2160p|1080p|720p|480p|4k|8k|hdr10\+?|hdr|dolby\s*vision|web[-_. ]?dl|webrip|bluray|blu[-_. ]?ray|bdrip|remux|x264|x265|h\.?264|h\.?265|hevc|avc|aac\d*|ac3|dts(?:-hd)?|10bit|8bit|complete|uncensored|leaked|leak)\b`)
	reCJKNoise    = regexp.MustCompile(`中文字幕|中字|字幕|简繁|简体|繁体|无码|有码|破解|高清|超清`)
	reSeparators  = regexp.MustCompile(`[._\-]+`)
	reSpaces      = regexp.MustCompile(`\s+`)
	reSeasonDir   = regexp.MustCompile(`(?i)^(?:season|s)\s*\d+$|^(?:specials?|sp)$`)
)

var mediaExts = map[string]bool{
	".mp4": true, ".mkv": true, ".avi": true, ".wmv": true, ".mov": true,
	".m4v": true, ".ts": true, ".m2ts": true, ".mpg": true, ".mpeg": true,
	".iso": true, ".rmvb": true, ".flv": true, ".webm": true,
}

// ParseFilename 从本地 .strm 路径解析搜索 Query。
//
// 解析只做保守推断：识别不到的年份/季集/番号留空，由用户或 Provider 兜底；
// 不在这里做任何网络请求。
func ParseFilename(strmPath string) Query {
	base := filepath.Base(strmPath)
	name := base
	if strings.EqualFold(filepath.Ext(base), ".strm") {
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	// STRM 文件名常保留源视频扩展名（xxx.mp4.strm），解析标题前先剥掉。
	if ext := strings.ToLower(filepath.Ext(name)); mediaExts[ext] {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	original := name

	q := Query{
		OriginalName: original,
		ContentType:  ContentMovie,
	}

	// 季/集：SxxExx、1x01、第x季第x集。
	if m := reSeasonEp.FindStringSubmatch(name); m != nil {
		q.Season, _ = strconv.Atoi(m[1])
		q.Episode, _ = strconv.Atoi(m[2])
	} else if m := reSeasonEpAlt.FindStringSubmatch(name); m != nil {
		q.Season, _ = strconv.Atoi(m[1])
		q.Episode, _ = strconv.Atoi(m[2])
	} else if m := reCNSeasonEp.FindStringSubmatch(name); m != nil {
		q.Season, _ = strconv.Atoi(m[1])
		q.Episode, _ = strconv.Atoi(m[2])
	}

	// 番号/成人内容。
	code, adult := extractCode(name)
	q.Code = code

	// 年份取最后一个命中，避免分辨率/番号里的数字误判。
	cleaned := name
	if years := reYear.FindAllStringSubmatch(name, -1); len(years) > 0 {
		last := years[len(years)-1][1]
		q.Year, _ = strconv.Atoi(last)
		cleaned = reYear.ReplaceAllString(cleaned, " ")
	}

	title := cleanTitle(cleaned, code)
	if title == "" && !adult {
		title = cleanTitle(parentTitle(strmPath), code)
	}
	if title == "" {
		title = code
	}
	if adult && len([]rune(title)) <= 2 {
		title = code
	}
	// FC2 文件名常见后缀（-C / -UC / -cd3）不是标题；短后缀直接用品番号兜底。
	if adult && strings.HasPrefix(code, "FC2-") && len([]rune(title)) <= 4 {
		title = code
	}
	q.Title = title

	switch {
	case q.Season > 0 || q.Episode > 0:
		q.ContentType = ContentEpisode
	case adult:
		q.ContentType = ContentAdult
	default:
		q.ContentType = ContentMovie
	}
	return q
}

// parentTitle 取父目录名；如果父目录是 Season 01 这类，再取上一层剧名。
func parentTitle(strmPath string) string {
	dir := filepath.Dir(strmPath)
	parent := filepath.Base(dir)
	if reSeasonDir.MatchString(strings.TrimSpace(parent)) {
		grand := filepath.Base(filepath.Dir(dir))
		if grand != "." && grand != string(filepath.Separator) {
			return grand
		}
	}
	return parent
}

// extractCode 识别 FC2 / 日期式 / 常规番号；返回规范化番号与是否成人内容。
func extractCode(s string) (string, bool) {
	if m := reFC2.FindStringSubmatch(s); m != nil {
		return "FC2-" + m[1], true
	}
	if m := reDateCode.FindStringSubmatch(s); m != nil {
		return m[1] + "-" + m[2], true
	}
	if m := reCode.FindStringSubmatch(s); m != nil {
		code := strings.ToUpper(m[1]) + "-" + m[2]
		return code, true
	}
	return "", false
}

// cleanTitle 去掉番号/括号/季集/年份/分辨率等噪声，保留可读标题。
func cleanTitle(s, code string) string {
	if code != "" {
		// 同时移除原始大小写形式与规范化形式。
		s = strings.ReplaceAll(s, code, " ")
		parts := strings.SplitN(code, "-", 2)
		if len(parts) == 2 {
			s = strings.ReplaceAll(s, strings.ToLower(parts[0])+"-"+parts[1], " ")
			s = strings.ReplaceAll(s, strings.ToLower(parts[0])+"_"+parts[1], " ")
			s = strings.ReplaceAll(s, strings.ToLower(parts[0])+" "+parts[1], " ")
		}
	}
	s = reBrackets.ReplaceAllString(s, " ")
	s = reSeasonEp.ReplaceAllString(s, " ")
	s = reSeasonEpAlt.ReplaceAllString(s, " ")
	s = reCNSeasonEp.ReplaceAllString(s, " ")
	s = reYear.ReplaceAllString(s, " ")
	s = reNoise.ReplaceAllString(s, " ")
	s = reCJKNoise.ReplaceAllString(s, " ")
	s = reSeparators.ReplaceAllString(s, " ")
	s = reSpaces.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}
