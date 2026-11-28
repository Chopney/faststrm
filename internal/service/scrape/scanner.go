package scrape

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Found 扫描到的一个待刮削 STRM。
type Found struct {
	Root  string
	Path  string
	Rel   string
	Query Query
}

var skippedDirs = map[string]struct{}{
	".git":         {},
	".svn":         {},
	"@eadir":       {},
	"#recycle":     {},
	".trash":       {},
	"trash":        {},
	"lost+found":   {},
	"node_modules": {},
}

// Scan 遍历媒体根目录下的 .strm 文件。
//
// 只读、无网络；跳过隐藏目录/常见回收站目录/临时文件。
func Scan(ctx context.Context, roots []string) ([]Found, error) {
	if len(roots) == 0 {
		return nil, fmt.Errorf("未配置刮削根目录")
	}
	seen := make(map[string]struct{})
	var out []Found

	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, fmt.Errorf("解析根目录 %q: %w", root, err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("根目录不可用 %q: %w", root, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("根目录不是目录: %s", abs)
		}

		err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil // 单个目录无权限时跳过，不中断整批扫描
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			if d.IsDir() {
				if path != abs && shouldSkipDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if shouldSkipFile(name) {
				return nil
			}
			lower := strings.ToLower(name)
			if !strings.HasSuffix(lower, ".strm") || strings.HasSuffix(lower, ".strm.tmp") {
				return nil
			}
			absPath, aerr := filepath.Abs(path)
			if aerr != nil {
				return nil
			}
			if _, ok := seen[absPath]; ok {
				return nil
			}
			seen[absPath] = struct{}{}
			rel, rerr := filepath.Rel(abs, absPath)
			if rerr != nil {
				rel = name
			}
			out = append(out, Found{
				Root:  abs,
				Path:  absPath,
				Rel:   filepath.ToSlash(rel),
				Query: ParseFilename(absPath),
			})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func shouldSkipDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	_, ok := skippedDirs[strings.ToLower(name)]
	return ok
}

func shouldSkipFile(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".tmp") || strings.HasSuffix(lower, ".part")
}
