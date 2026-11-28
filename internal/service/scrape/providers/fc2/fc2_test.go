package fc2

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const fixture = `<html><head>
<meta name="description" content="FC2 plot &amp; more">
</head><body>
<div data-section="userInfo">
  <div class="items_article_MainitemThumb"><span><img src="//img.example/poster.jpg" alt="FC2 Test Title"></span></div>
  <div class="items_article_headerInfo"><ul><li><a href="/studio">Test Studio</a></li></ul></div>
  <p>販売日 2024/01/02</p>
  <a class="tag tagTag" href="/tag/1">Tag A</a>
  <a class="tag tagTag" href="/tag/2">Tag B</a>
  <ul class="items_article_SampleImagesArea">
    <li><a href="//img.example/s1.jpg"></a></li>
    <li><a href="//img.example/s2.jpg"></a></li>
  </ul>
</div>
</body></html>`

func TestFC2SearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/article/3237415/" {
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
	if len(cands) != 1 || cands[0].ID != "3237415" || cands[0].PosterURL != "https://img.example/poster.jpg" {
		t.Fatalf("candidates = %+v", cands)
	}

	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "FC2 Test Title" || meta.Code != "FC2-3237415" {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Release != "2024-01-02" || meta.Year != 2024 {
		t.Fatalf("release = %q year=%d", meta.Release, meta.Year)
	}
	if meta.Studio != "Test Studio" {
		t.Fatalf("studio = %q", meta.Studio)
	}
	if len(meta.Tags) != 2 || meta.Tags[0] != "Tag A" {
		t.Fatalf("tags = %+v", meta.Tags)
	}
	if meta.Plot != "FC2 plot & more" {
		t.Fatalf("plot = %q", meta.Plot)
	}
	if len(meta.PosterURLs) != 1 || len(meta.FanartURLs) != 2 {
		t.Fatalf("images = %+v / %+v", meta.PosterURLs, meta.FanartURLs)
	}
}

func TestFC2SearchWithoutCode(t *testing.T) {
	p := New(model.ScrapeProviderConfig{})
	cands, err := p.Search(context.Background(), scrape.Query{Title: "some title", ContentType: scrape.ContentAdult})
	if err != nil || len(cands) != 0 {
		t.Fatalf("cands=%+v err=%v", cands, err)
	}
}
