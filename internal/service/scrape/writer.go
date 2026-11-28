package scrape

import (
	"context"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
)

// WriteOptions NFO/图片写出选项。
type WriteOptions struct {
	WritePolicy    string
	Naming         string
	DownloadImages bool
	ImageTypes     []string
}

// WriteResult 写出结果。
type WriteResult struct {
	NFOPath    string   `json:"nfoPath,omitempty"`
	ImagePaths []string `json:"imagePaths,omitempty"`
	Skipped    bool     `json:"skipped"`
}

// Writer 本地 NFO/图片写出器（不依赖 Provider）。
type Writer struct {
	httpClient *http.Client
}

// NewWriter 创建写出器。
func NewWriter() *Writer {
	return &Writer{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// Write 按条目与元数据写出 NFO 和图片。
//
// 默认 fill_missing：已有 NFO/图片时不覆盖；overwrite 才替换（NFO 先备份）。
// preview_only 只返回计划路径，不落盘。
func (w *Writer) Write(ctx context.Context, item model.ScrapeItem, meta *Metadata, opts WriteOptions) (WriteResult, error) {
	if meta == nil {
		return WriteResult{}, fmt.Errorf("元数据为空")
	}
	dir := filepath.Dir(item.StrmPath)
	base := strings.TrimSuffix(filepath.Base(item.StrmPath), filepath.Ext(item.StrmPath))
	single := countStrm(dir) <= 1
	tv := item.MediaType == model.ScrapeMediaTypeTVShow || meta.ContentType == ContentTVShow || item.MediaType == model.ScrapeMediaTypeEpisode

	autoNaming := opts.Naming == "" || opts.Naming == model.ScrapeNamingAuto
	naming := opts.Naming
	folderNFOName := "movie.nfo"
	if tv {
		if item.MediaType == model.ScrapeMediaTypeEpisode {
			folderNFOName = base + ".nfo"
		} else {
			folderNFOName = "tvshow.nfo"
		}
	}

	nfoPath := filepath.Join(dir, base+".nfo")
	switch {
	case autoNaming:
		// 已有 <basename>.nfo 的库（如 Amane/Jellyfin 整理结果）优先沿用，
		// 避免再写一个 movie.nfo 造成同一目录两份元数据。
		switch {
		case fileExists(filepath.Join(dir, base+".nfo")):
			nfoPath = filepath.Join(dir, base+".nfo")
		case fileExists(filepath.Join(dir, folderNFOName)):
			nfoPath = filepath.Join(dir, folderNFOName)
		case single || tv:
			nfoPath = filepath.Join(dir, folderNFOName)
		default:
			nfoPath = filepath.Join(dir, base+".nfo")
		}
	case naming == model.ScrapeNamingFolder:
		nfoPath = filepath.Join(dir, folderNFOName)
	}

	imageNaming := naming
	if autoNaming {
		if single || tv {
			switch {
			case fileExists(filepath.Join(dir, "poster.jpg")) ||
				fileExists(filepath.Join(dir, "fanart.jpg")) ||
				fileExists(filepath.Join(dir, "thumb.jpg")):
				imageNaming = model.ScrapeNamingFolder
			case fileExists(filepath.Join(dir, base+"-poster.jpg")):
				imageNaming = model.ScrapeNamingPerFile
			default:
				imageNaming = model.ScrapeNamingFolder
			}
		} else {
			imageNaming = model.ScrapeNamingPerFile
		}
	}

	preview := opts.WritePolicy == model.ScrapeWritePolicyPreviewOnly
	fillMissing := opts.WritePolicy != model.ScrapeWritePolicyOverwrite

	result := WriteResult{}
	if !preview {
		writeNFO := true
		if fillMissing {
			if _, err := os.Stat(nfoPath); err == nil {
				writeNFO = false
				result.Skipped = true
			}
		}
		if writeNFO {
			if opts.WritePolicy == model.ScrapeWritePolicyOverwrite {
				_ = backupFile(nfoPath)
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return result, err
			}
			if err := writeAtomic(nfoPath, []byte(buildNFO(item, meta)), 0o644); err != nil {
				return result, err
			}
		}
	}
	result.NFOPath = nfoPath

	if !opts.DownloadImages {
		return result, nil
	}
	imageTypes := normalizeImageTypes(opts.ImageTypes)
	for _, kind := range imageTypes {
		url := pickImageURL(meta, kind)
		if url == "" {
			continue
		}
		dest := imagePath(dir, base, kind, imageNaming)
		if fillMissing {
			if _, err := os.Stat(dest); err == nil {
				result.ImagePaths = append(result.ImagePaths, dest)
				continue
			}
		}
		if preview {
			result.ImagePaths = append(result.ImagePaths, dest)
			continue
		}
		actual, err := w.downloadImage(ctx, url, dest)
		if err != nil {
			// 图片失败不阻塞 NFO；错误留给日志/上层展示。
			continue
		}
		result.ImagePaths = append(result.ImagePaths, actual)
	}
	return result, nil
}

func normalizeImageTypes(types []string) []string {
	if len(types) == 0 {
		return []string{model.ScrapeImagePoster, model.ScrapeImageFanart}
	}
	seen := make(map[string]struct{}, len(types))
	out := make([]string, 0, len(types))
	for _, t := range types {
		t = strings.ToLower(strings.TrimSpace(t))
		switch t {
		case model.ScrapeImagePoster, model.ScrapeImageFanart, model.ScrapeImageThumb:
		default:
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

func pickImageURL(meta *Metadata, kind string) string {
	var urls []string
	switch kind {
	case model.ScrapeImagePoster:
		urls = meta.PosterURLs
	case model.ScrapeImageFanart:
		urls = meta.FanartURLs
	case model.ScrapeImageThumb:
		urls = meta.ThumbURLs
	}
	for _, u := range urls {
		if strings.TrimSpace(u) != "" {
			return u
		}
	}
	return ""
}

func imagePath(dir, base, kind, naming string) string {
	name := kind
	if naming == model.ScrapeNamingPerFile {
		name = base + "-" + kind
	}
	return filepath.Join(dir, name+".jpg")
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func countStrm(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if strings.EqualFold(filepath.Ext(e.Name()), ".strm") {
			n++
		}
	}
	return n
}

func (w *Writer) downloadImage(ctx context.Context, url, dest string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "FastStrm/1.0 (+scrape)")
	if u, uerr := neturl.Parse(url); uerr == nil && u.Host != "" {
		req.Header.Set("Referer", u.Scheme+"://"+u.Host+"/")
	}
	resp, err := w.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("图片下载失败: HTTP %d", resp.StatusCode)
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if ct != "" && !strings.HasPrefix(ct, "image/") {
		return "", fmt.Errorf("图片响应类型异常: %s", ct)
	}
	switch {
	case strings.Contains(ct, "png"):
		dest = strings.TrimSuffix(dest, ".jpg") + ".png"
	case strings.Contains(ct, "webp"):
		dest = strings.TrimSuffix(dest, ".jpg") + ".webp"
	case strings.Contains(ct, "gif"):
		dest = strings.TrimSuffix(dest, ".jpg") + ".gif"
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return "", err
	}
	return dest, writeAtomic(dest, body, 0o644)
}

func backupFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	backup := path + ".bak." + strconv.FormatInt(time.Now().Unix(), 10)
	return writeAtomic(backup, data, 0o644)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func buildNFO(item model.ScrapeItem, meta *Metadata) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	if meta.ContentType == ContentTVShow && item.MediaType != model.ScrapeMediaTypeEpisode {
		b.WriteString("<tvshow>\n")
	} else if item.MediaType == model.ScrapeMediaTypeEpisode || meta.ContentType == ContentEpisode {
		b.WriteString("<episodedetails>\n")
	} else {
		b.WriteString("<movie>\n")
	}

	title := meta.Title
	if title == "" {
		title = item.Title
	}
	code := meta.Code
	if code == "" {
		code = item.Code
	}
	if (item.MediaType == model.ScrapeMediaTypeAdult || meta.ContentType == ContentAdult) && code != "" &&
		!strings.HasPrefix(strings.ToUpper(title), strings.ToUpper(code)) {
		title = strings.TrimSpace(code + " " + title)
	}
	writeTag(&b, "title", title)
	writeTag(&b, "originaltitle", meta.OriginalTitle)
	writeTag(&b, "sorttitle", title)
	if meta.Plot != "" {
		writeTag(&b, "plot", meta.Plot)
		writeTag(&b, "outline", meta.Plot)
	}
	if meta.Year > 0 {
		writeTag(&b, "year", strconv.Itoa(meta.Year))
	}
	if meta.Release != "" {
		writeTag(&b, "premiered", meta.Release)
		writeTag(&b, "releasedate", meta.Release)
	}
	if meta.Runtime > 0 {
		writeTag(&b, "runtime", strconv.Itoa(meta.Runtime))
	}
	if meta.Rating > 0 {
		writeTag(&b, "rating", strconv.FormatFloat(meta.Rating, 'f', 1, 64))
	}
	for _, g := range meta.Genres {
		writeTag(&b, "genre", g)
	}
	for _, t := range meta.Tags {
		writeTag(&b, "tag", t)
	}
	if meta.Studio != "" {
		writeTag(&b, "studio", meta.Studio)
	}
	if meta.Publisher != "" {
		writeTag(&b, "publisher", meta.Publisher)
		writeTag(&b, "label", meta.Publisher)
	}
	for _, d := range meta.Directors {
		writeTag(&b, "director", d)
	}
	for _, a := range meta.Actors {
		b.WriteString("  <actor>\n")
		writeTag(&b, "name", a)
		b.WriteString("    <type>Actor</type>\n")
		b.WriteString("  </actor>\n")
	}
	if item.MediaType == model.ScrapeMediaTypeEpisode || meta.ContentType == ContentEpisode {
		if meta.Season > 0 {
			writeTag(&b, "season", strconv.Itoa(meta.Season))
		}
		if meta.Episode > 0 {
			writeTag(&b, "episode", strconv.Itoa(meta.Episode))
		}
	}
	for site, id := range meta.ExternalIDs {
		if id == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("  <uniqueid type=%q default=%q>%s</uniqueid>\n", site, boolString(site == "tmdb"), xmlEscape(id)))
		switch site {
		case "tmdb":
			writeTag(&b, "tmdbid", id)
		case "imdb":
			writeTag(&b, "imdbid", id)
		case "tvdb":
			writeTag(&b, "tvdbid", id)
		}
	}
	if meta.Series != "" {
		writeTag(&b, "series", meta.Series)
	}

	if meta.ContentType == ContentTVShow && item.MediaType != model.ScrapeMediaTypeEpisode {
		b.WriteString("</tvshow>\n")
	} else if item.MediaType == model.ScrapeMediaTypeEpisode || meta.ContentType == ContentEpisode {
		b.WriteString("</episodedetails>\n")
	} else {
		b.WriteString("</movie>\n")
	}
	return b.String()
}

func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func writeTag(b *strings.Builder, tag, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	b.WriteString("  <" + tag + ">" + xmlEscape(value) + "</" + tag + ">\n")
}

func xmlEscape(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return replacer.Replace(s)
}
