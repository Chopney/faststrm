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
	"strings"
	"time"
)

// Asset 媒体库图片资源。
type Asset struct {
	Reader      io.ReadCloser
	ContentType string
}

// OpenPoster 打开条目的本地海报；没有本地文件时按元数据海报 URL 代理下载。
func (s *Service) OpenPoster(ctx context.Context, id string) (*Asset, error) {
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
	if item.PosterPath != "" && underRoots(item.PosterPath, cfg.EffectiveRoots()) {
		if f, ferr := os.Open(item.PosterPath); ferr == nil {
			ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(item.PosterPath)))
			if ct == "" {
				ct = "image/jpeg"
			}
			return &Asset{Reader: f, ContentType: ct}, nil
		}
	}
	meta, _ := s.loadMetadata(ctx, item.ID)
	if meta == nil {
		return nil, fmt.Errorf("没有可用海报")
	}
	raw := firstURL(meta.PosterURLs)
	if raw == "" {
		return nil, fmt.Errorf("没有可用海报")
	}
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
		return nil, fmt.Errorf("海报下载失败 HTTP %d", resp.StatusCode)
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
