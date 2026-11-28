package airav

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const searchFixture = `<html><body><div class="oneVideo"><a href="/video/1"><h5>ABP-123 Airav Title</h5></a></div></body></html>`

const detailFixture = `<html><head><meta property="og:image" content="//img.example/cover.jpg"></head><body>
<div class="video-title"><h1>ABP-123 Airav Title</h1></div>
<li>番号 <span>ABP-123</span></li>
<a href="/actor?id=1">Actor A</a>
<a href="/tag?fid=1">Studio A</a>
<a href="/tag?tid=1">Tag A</a>
<div class="video-item"><i class="fa fa-clock-o"></i> 2024-01-02</div>
<div class="video-info"><p>Airav plot</p></div>
</body></html>`

func TestAiravSearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search_result":
			_, _ = w.Write([]byte(searchFixture))
		case "/video/1":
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
	if len(cands) != 1 || cands[0].ID != srv.URL+"/video/1" {
		t.Fatalf("candidates = %+v", cands)
	}
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Code != "ABP-123" || meta.Title != "Airav Title" {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Studio != "Studio A" || meta.Release != "2024-01-02" || meta.Plot != "Airav plot" {
		t.Fatalf("meta = %+v", meta)
	}
	if len(meta.Actors) != 1 || len(meta.Tags) != 1 || len(meta.PosterURLs) != 1 {
		t.Fatalf("lists = %+v", meta)
	}
}
