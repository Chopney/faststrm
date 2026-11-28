package avsox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

func TestAVSOXSearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/cn/" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`<html><head><meta name="csrf-token" content="tok"></head></html>`))
		case r.URL.Path == "/javu/data/api/search" && r.Method == http.MethodPost:
			if r.Header.Get("X-CSRF-Token") != "tok" {
				http.Error(w, "missing csrf", http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": []map[string]any{{"movieId": "m1", "movieFanHao": "ABP-123", "title": "AVSOX Title"}},
			})
		case r.URL.Path == "/javu/data/api/getMovie" && r.Method == http.MethodPost:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]any{
					"movieId": "m1", "movieFanHao": "ABP-123",
					"title": "AVSOX Title", "releaseDate": "2024-01-02", "length": 120,
					"description": "plot", "posterSmall": "http://img/poster.jpg",
					"posterLarge": "http://img/poster_l.jpg", "sampleLarge": []string{"http://img/s1.jpg"},
					"studio":   map[string]any{"studioName": "Studio A"},
					"label":    map[string]any{"labelName": "Label A"},
					"series":   map[string]any{"seriesName": "Series A"},
					"star":     []map[string]any{{"starName": "Actor A"}},
					"genre":    []map[string]any{{"genreName": "Tag A"}},
					"director": map[string]any{"directorName": "Director A"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := New(model.ScrapeProviderConfig{BaseURL: srv.URL, Language: "cn"})
	cands, err := p.Search(context.Background(), scrape.Query{Code: "ABP-123", ContentType: scrape.ContentAdult})
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || cands[0].ID != "m1" {
		t.Fatalf("candidates = %+v", cands)
	}
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "AVSOX Title" || meta.Code != "ABP-123" || meta.Year != 2024 || meta.Runtime != 120 {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Studio != "Studio A" || meta.Publisher != "Label A" || meta.Series != "Series A" {
		t.Fatalf("entities = %+v", meta)
	}
	if len(meta.Actors) != 1 || len(meta.Tags) != 1 || len(meta.PosterURLs) != 1 || len(meta.FanartURLs) != 1 {
		t.Fatalf("lists = %+v", meta)
	}
}
