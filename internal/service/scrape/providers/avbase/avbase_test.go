package avbase

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const workJSON = `{
  "work_id":"ABP-123","prefix":"abc","title":"AVBase Test Title",
  "min_date":"Thu Jan 02 2024 09:00:00 GMT+0900 (JST)",
  "casts":[{"actor":{"name":"Actor A"}}],
  "genres":[{"name":"Tag A"}],
  "products":[{
    "product_id":"abp00123","maker":"Studio A","label":"Label A","series":"Series A",
    "director":"Director A","volume":"02:00:00",
    "image_url":"/img/cover.jpg","thumbnail_url":"/img/poster.jpg",
    "sample_image_urls":[{"l":"/img/s1.jpg"}]
  }]
}`

func TestAVBaseSearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/works":
			_, _ = fmt.Fprintf(w, `<html><body><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"works":[%s]}}}</script></body></html>`, workJSON)
		case "/works/abc:ABP-123":
			_, _ = fmt.Fprintf(w, `<html><body><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"work":%s}}}</script></body></html>`, workJSON)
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
	if len(cands) != 1 || cands[0].ID != srv.URL+"/works/abc:ABP-123" {
		t.Fatalf("candidates = %+v", cands)
	}
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "AVBase Test Title" || meta.Code != "ABP-123" || meta.Release != "2024-01-02" {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Studio != "Studio A" || meta.Publisher != "Label A" || meta.Series != "Series A" || meta.Runtime != 120 {
		t.Fatalf("meta = %+v", meta)
	}
	if len(meta.Actors) != 1 || len(meta.Tags) != 1 || len(meta.Directors) != 1 {
		t.Fatalf("lists = %+v", meta)
	}
	if len(meta.PosterURLs) != 1 || len(meta.ThumbURLs) != 1 || len(meta.FanartURLs) != 1 {
		t.Fatalf("images = %+v", meta)
	}
}
