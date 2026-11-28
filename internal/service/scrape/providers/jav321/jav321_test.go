package jav321

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const fixture = `<html><body>
<div class="panel-heading"><h3>Jav321 Test Title</h3></div>
<div class="panel-body">
  <img src="/img/poster.jpg">
  <b>品番</b>: ABP-123<br>
  <b>メーカー</b>: <a href="/maker/1">Studio A</a><br>
  <b>シリーズ</b>: <a href="/series/1">Series A</a><br>
  <b>出演者</b>: <a href="/actor/1">Actor A</a><br>
  <b>ジャンル</b>: <a href="/genre/1">Tag A</a><br>
  <b>配信開始日</b>: 2024-01-02<br>
  <b>収録時間</b>: 120<br>
  <div class="col-md-12">Jav321 plot</div>
  <a href="/snapshot/1"><img src="/img/s1.jpg"></a>
</div>
</body></html>`

func TestJav321SearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/search" && r.Method == http.MethodPost:
			if err := r.ParseForm(); err != nil || r.Form.Get("sn") != "ABP-123" {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			http.Redirect(w, r, "/video/abc", http.StatusFound)
		case r.URL.Path == "/video/abc":
			_, _ = w.Write([]byte(fixture))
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
	if len(cands) != 1 || cands[0].ID != srv.URL+"/video/abc" {
		t.Fatalf("candidates = %+v", cands)
	}
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "Jav321 Test Title" || meta.Code != "ABP-123" {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Release != "2024-01-02" || meta.Runtime != 120 {
		t.Fatalf("release/runtime = %q/%d", meta.Release, meta.Runtime)
	}
	if meta.Studio != "Studio A" || meta.Series != "Series A" {
		t.Fatalf("studio/series = %+v", meta)
	}
	if len(meta.Actors) != 1 || len(meta.Tags) != 1 {
		t.Fatalf("actors/tags = %+v", meta)
	}
	if len(meta.PosterURLs) != 1 || len(meta.FanartURLs) != 1 {
		t.Fatalf("images = %+v / %+v", meta.PosterURLs, meta.FanartURLs)
	}
}
