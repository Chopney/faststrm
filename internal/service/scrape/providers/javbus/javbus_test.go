package javbus

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const fixture = `<html><body>
<h3>Test JavBus Title</h3>
<span class="header">識別碼:</span><span>ABP-123</span>
<div class="star-name"><a href="/star/1">Actor A</a></div>
<a class="bigImage" href="/pics/cover/abc_b.jpg"><img src="/pics/cover/abc.jpg"></a>
<p><span class="header">發行日期:</span> 2024-01-02</p>
<p><span class="header">長度:</span> 120</p>
<a href="/studio/1">Studio A</a>
<a href="/label/1">Label A</a>
<a href="/director/1">Director A</a>
<a href="/series/1">Series A</a>
<span class="genre"><label><a href="/genre/1">Tag A</a></label></span>
<div id="sample-waterfall"><a href="/sample/1.jpg"></a><a href="/sample/2.jpg"></a></div>
</body></html>`

func TestJavBusSearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ABP-123" {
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
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "Test JavBus Title" || meta.Code != "ABP-123" {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Release != "2024-01-02" || meta.Runtime != 120 {
		t.Fatalf("release/runtime = %q/%d", meta.Release, meta.Runtime)
	}
	if meta.Studio != "Studio A" || meta.Publisher != "Label A" || meta.Series != "Series A" {
		t.Fatalf("studio/publisher/series = %+v", meta)
	}
	if len(meta.Actors) != 1 || meta.Actors[0] != "Actor A" {
		t.Fatalf("actors = %+v", meta.Actors)
	}
	if len(meta.Tags) != 1 || meta.Tags[0] != "Tag A" {
		t.Fatalf("tags = %+v", meta.Tags)
	}
	if len(meta.PosterURLs) != 1 || len(meta.FanartURLs) != 2 {
		t.Fatalf("images = %+v / %+v", meta.PosterURLs, meta.FanartURLs)
	}
}
