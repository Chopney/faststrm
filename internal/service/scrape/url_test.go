package scrape

import (
	"strings"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
)

func TestResolveSourceURL(t *testing.T) {
	cfg := model.DefaultScrapeSettings()
	for id := range cfg.Providers {
		p := cfg.Providers[id]
		p.Enabled = true
		cfg.Providers[id] = p
	}

	tests := []struct {
		url      string
		provider string
		id       string
	}{
		{"https://www.javbus.com/ABP-123", "javbus", "https://www.javbus.com/ABP-123"},
		{"https://javdb.com/v/abc123", "javdb", "https://javdb.com/v/abc123"},
		{"https://www.javlibrary.com/cn/?v=javli123", "javlibrary", "https://www.javlibrary.com/cn/?v=javli123"},
		{"https://www.avbase.net/works/abc:ABP-123", "avbase", "https://www.avbase.net/works/abc:ABP-123"},
		{"https://airav.io/video/123", "airav", "https://airav.io/video/123"},
		{"https://www.jav321.com/video/123", "jav321", "https://www.jav321.com/video/123"},
		{"https://adult.contents.fc2.com/article/1234567/", "fc2", "1234567"},
		{"https://fc2ppvdb.com/articles/1234567", "fc2ppvdb", "1234567"},
		{"https://avsox.click/cn/movies/m1", "avsox", "m1"},
		{"https://video.dmm.co.jp/av/content/?id=bxa00002", "dmm", "bxa00002"},
		{"https://theporndb.net/scenes/s1", "theporndb", "s1"},
		{"https://www.themoviedb.org/movie/603", "tmdb", "603"},
		{"https://www.themoviedb.org/tv/1399", "tmdb", "1399"},
	}
	for _, tt := range tests {
		got, err := ResolveSourceURL(tt.url, cfg, NewRegistry())
		if err != nil {
			t.Fatalf("%s: %v", tt.url, err)
		}
		if got.Provider != tt.provider || got.Candidate.ID != tt.id {
			t.Fatalf("%s: got %s/%s, want %s/%s", tt.url, got.Provider, got.Candidate.ID, tt.provider, tt.id)
		}
	}

	disabled := model.DefaultScrapeSettings()
	disabled.Providers["javbus"] = model.ScrapeProviderConfig{Enabled: false}
	if _, err := ResolveSourceURL("https://www.javbus.com/ABP-123", disabled, NewRegistry()); err == nil || !strings.Contains(err.Error(), "未启用") {
		t.Fatalf("expected disabled error, got %v", err)
	}
	if _, err := ResolveSourceURL("https://example.com/foo", cfg, NewRegistry()); err == nil {
		t.Fatal("expected unsupported host error")
	}
}
