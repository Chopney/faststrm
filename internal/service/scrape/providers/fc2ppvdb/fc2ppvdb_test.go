package fc2ppvdb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const fixture = `<html><body>
<h1 class="title">FC2PPVDB Test Title</h1>
<a href="/actresses/1">Actor A</a>
<div class="article-image"><img src="//img.example/cover.jpg"></div>
<a href="/tags/1">Tag A</a>
<time datetime="2024-01-02T00:00:00+09:00"></time>
</body></html>`

func TestFC2PPVDBSearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/articles/3237415" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(fixture))
	}))
	defer srv.Close()

	p := New(model.ScrapeProviderConfig{BaseURL: srv.URL})
	cands, err := p.Search(context.Background(), scrape.Query{Code: "FC2-3237415", ContentType: scrape.ContentAdult})
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || cands[0].ID != "3237415" {
		t.Fatalf("candidates = %+v", cands)
	}
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "FC2PPVDB Test Title" || meta.Code != "FC2-3237415" {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Release != "2024-01-02" || meta.Year != 2024 {
		t.Fatalf("release = %q year=%d", meta.Release, meta.Year)
	}
	if len(meta.Actors) != 1 || len(meta.Tags) != 1 {
		t.Fatalf("actors/tags = %+v / %+v", meta.Actors, meta.Tags)
	}
	if len(meta.PosterURLs) != 1 || meta.PosterURLs[0] != "https://img.example/cover.jpg" {
		t.Fatalf("posters = %+v", meta.PosterURLs)
	}
}
