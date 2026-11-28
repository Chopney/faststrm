package scrape

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Asset 媒体库图片资源。
type Asset struct {
	Reader      io.ReadCloser
	ContentType string
}

// OpenAsset 打开条目的本地预览图；没有本地文件时按元数据 URL 代理下载。
//
// kind: poster / fanart / thumb / extrafanart；extrafanart 使用 index 选择第 N 张。
func (s *Service) OpenAsset(ctx context.Context, id, kind string, index int) (*Asset, error) {
	if s.opts.Repo == nil {
		return nil, fmt.Errorf("刮削存储未初始化")
	}
	item, err := s.opts.Repo.Get(ctx, id)
	if err != nil || item == nil {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("条目不存在")
	}
	cfg := s.cfg()
	for _, path := range localAssetPaths(item.StrmPath, item.PosterPath, kind, index) {
		if !underRoots(path, cfg.EffectiveRoots()) {
			continue
		}
		if f, ferr := os.Open(path); ferr == nil {
			return &Asset{Reader: f, ContentType: contentTypeForPath(path)}, nil
		}
	}

	meta, _ := s.loadMetadata(ctx, item.ID)
	if meta == nil {
		return nil, fmt.Errorf("没有可用预览图")
	}
	var urls []string
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "", "poster":
		urls = meta.PosterURLs
	case "fanart":
		urls = meta.FanartURLs
	case "thumb":
		urls = meta.ThumbURLs
	case "extrafanart":
		urls = meta.FanartURLs
	}
	if index >= 0 && index < len(urls) {
		urls = urls[index:]
	}
	for _, raw := range urls {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		asset, derr := downloadAsset(ctx, raw)
		if derr == nil {
			return asset, nil
		}
	}
	return nil, fmt.Errorf("没有可用预览图")
}

// OpenPoster 兼容旧调用：只取海报。
func (s *Service) OpenPoster(ctx context.Context, id string) (*Asset, error) {
	return s.OpenAsset(ctx, id, "poster", 0)
}

func localAssetPaths(strmPath, posterPath, kind string, index int) []string {
	dir := filepath.Dir(strmPath)
	base := strings.TrimSuffix(filepath.Base(strmPath), filepath.Ext(strmPath))
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "", "poster":
		out := []string{}
		if posterPath != "" {
			out = append(out, posterPath)
		}
		return append(out,
			filepath.Join(dir, base+"-poster.jpg"),
			filepath.Join(dir, "poster.jpg"),
			filepath.Join(dir, base+"-poster.png"),
			filepath.Join(dir, "poster.png"),
		)
	case "fanart":
		return []string{
			filepath.Join(dir, base+"-fanart.jpg"),
			filepath.Join(dir, "fanart.jpg"),
			filepath.Join(dir, base+"-fanart.png"),
			filepath.Join(dir, "fanart.png"),
		}
	case "thumb":
		return []string{
			filepath.Join(dir, base+"-thumb.jpg"),
			filepath.Join(dir, "thumb.jpg"),
			filepath.Join(dir, base+"-thumb.png"),
			filepath.Join(dir, "thumb.png"),
		}
	case "extrafanart":
		entries, err := os.ReadDir(filepath.Join(dir, "extrafanart"))
		if err != nil {
			return nil
		}
		var out []string
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp" {
				out = append(out, filepath.Join(dir, "extrafanart", e.Name()))
			}
		}
		sort.Strings(out)
		if index >= 0 && index < len(out) {
			return []string{out[index]}
		}
		return out
	}
	return nil
}

func contentTypeForPath(path string) string {
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if ct == "" {
		return "image/jpeg"
	}
	return ct
}

func downloadAsset(ctx context.Context, raw string) (*Asset, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "FastStrm/1.0 (+scrape)")
	if u, uerr := neturl.Parse(raw); uerr == nil && u.Host != "" {
		req.Header.Set("Referer", u.Scheme+"://"+u.Host+"/")
	}
	resp, err := NewHTTPClient(30 * time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("预览图下载失败 HTTP %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "image/jpeg"
	}
	return &Asset{Reader: resp.Body, ContentType: ct}, nil
}

func underRoots(path string, roots []string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(rootAbs, abs)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
