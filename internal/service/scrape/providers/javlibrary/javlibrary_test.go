package javlibrary

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const fixture = `<html><head><link rel="canonical" href="/cn/?v=javli123"></head><body>
<div id="video_id"><table><tr><td class="text">ABP-123</td></tr></table></div>
<h3 class="post-title"><a href="/cn/?v=javli123">JavLibrary Test Title</a></h3>
<div id="video_date"><table><tr><td class="text">2024-01-02</td></tr></table></div>
<div id="video_length"><table><tr><td><span class="text">120</span></td></tr></table></div>
<div id="video_director"><table><tr><td class="text"><a href="/director/1">Director A</a></td></tr></table></div>
<div id="video_maker"><table><tr><td class="text"><a href="/maker/1">Studio A</a></td></tr></table></div>
<div id="video_label"><table><tr><td class="text"><a href="/label/1">Label A</a></td></tr></table></div>
<span class="cast"><span class="star"><a href="/star/1">Actor A</a></span></span>
<div id="video_genres"><table><tr><td class="text"><span class="genre"><a href="/genre/1">Tag A</a></span></td></tr></table></div>
<img id="video_jacket_img" src="/pics/cover/1.jpg">
<span class="score">(8.5)</span>
</body></html>`

func TestJavLibrarySearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cn/vl_searchbyid.php" && r.URL.Path != "/cn/" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(fixture))
	}))
	defer srv.Close()

	p := New(model.ScrapeProviderConfig{BaseURL: srv.URL})
	cands, err := p.Search(context.Background(), scrape.Query{Code: "ABP-123", ContentType: scrape.ContentAdult})
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || cands[0].Code != "ABP-123" {
		t.Fatalf("candidates = %+v", cands)
	}
	if cands[0].ID != srv.URL+"/cn/?v=javli123" {
		t.Fatalf("candidate id = %q", cands[0].ID)
	}
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "JavLibrary Test Title" || meta.Code != "ABP-123" {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Release != "2024-01-02" || meta.Runtime != 120 || meta.Rating != 8.5 {
		t.Fatalf("release/runtime/rating = %q/%d/%f", meta.Release, meta.Runtime, meta.Rating)
	}
	if meta.Studio != "Studio A" || meta.Publisher != "Label A" || len(meta.Directors) != 1 {
		t.Fatalf("entities = %+v", meta)
	}
	if len(meta.Actors) != 1 || len(meta.Tags) != 1 || len(meta.PosterURLs) != 1 {
		t.Fatalf("lists = %+v", meta)
	}
}
