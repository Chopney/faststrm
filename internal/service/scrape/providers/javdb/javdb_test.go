package javdb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const searchFixture = `<html><body>
<a class="box" href="/v/abc123">
  <div class="video-title"><strong>ABP-123</strong></div>
</a>
</body></html>`

const detailFixture = `<html><body>
<a class="button is-white copy-to-clipboard" data-clipboard-text="ABP-123"></a>
<h2 class="title is-4"><strong class="current-title">JavDB Test Title</strong></h2>
<strong>片商:</strong><span><a href="/makers/1">Studio A</a></span>
<strong>發行:</strong><span><a href="/publishers/1">Publisher A</a></span>
<strong>日期:</strong><span>2024-01-02</span>
<strong>時長:</strong><span>120 分</span>
<strong>系列:</strong><span><a href="/series/1">Series A</a></span>
<strong>導演:</strong><span><a href="/directors/1">Director A</a></span>
<strong>演員:</strong><span class="value"><a class="actor-female" href="/actors/1">Actor A</a></span>
<strong>類別:</strong><span><a href="/tags/1">Tag A</a></span>
<img class="video-cover" src="//img.example/cover.jpg">
<span class="score-stars"></span> 8.5
</body></html>`

func TestJavDBSearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/search":
			_, _ = w.Write([]byte(searchFixture))
		case r.URL.Path == "/v/abc123":
			_, _ = w.Write([]byte(detailFixture))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := New(model.ScrapeProviderConfig{BaseURL: srv.URL})
	cands, err := p.Search(context.Background(), scrape.Query{Code: "ABP-123", ContentType: scrape.ContentAdult})
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || cands[0].ID != srv.URL+"/v/abc123" {
		t.Fatalf("candidates = %+v", cands)
	}
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "JavDB Test Title" || meta.Code != "ABP-123" {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Studio != "Studio A" || meta.Publisher != "Publisher A" || meta.Series != "Series A" {
		t.Fatalf("studio/publisher/series = %+v", meta)
	}
	if meta.Release != "2024-01-02" || meta.Runtime != 120 {
		t.Fatalf("release/runtime = %q/%d", meta.Release, meta.Runtime)
	}
	if len(meta.Actors) != 1 || meta.Actors[0] != "Actor A" {
		t.Fatalf("actors = %+v", meta.Actors)
	}
	if len(meta.Tags) != 1 || meta.Tags[0] != "Tag A" {
		t.Fatalf("tags = %+v", meta.Tags)
	}
	if len(meta.PosterURLs) != 1 || meta.PosterURLs[0] != "https://img.example/cover.jpg" {
		t.Fatalf("posters = %+v", meta.PosterURLs)
	}
}
