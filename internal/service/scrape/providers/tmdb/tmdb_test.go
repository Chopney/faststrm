package tmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

func TestSearchAndFetchMovie(t *testing.T) {
	var searchQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/search/movie" {
			searchQuery = r.URL.Query().Get("query")
			if r.URL.Query().Get("api_key") != "test-key" {
				t.Errorf("missing api_key")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{{
					"id":             603,
					"title":          "The Matrix",
					"original_title": "The Matrix",
					"release_date":   "1999-03-31",
					"poster_path":    "/poster.jpg",
					"vote_average":   8.2,
					"overview":       "overview",
				}},
			})
			return
		}
		if r.URL.Path == "/movie/603" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":                   603,
				"title":                "The Matrix",
				"original_title":       "The Matrix",
				"overview":             "overview",
				"release_date":         "1999-03-31",
				"runtime":              136,
				"vote_average":         8.2,
				"poster_path":          "/poster.jpg",
				"backdrop_path":        "/backdrop.jpg",
				"genres":               []map[string]any{{"name": "Action"}},
				"production_companies": []map[string]any{{"name": "Warner Bros."}},
				"credits": map[string]any{
					"cast": []map[string]any{{"name": "Keanu Reeves"}},
					"crew": []map[string]any{{"name": "Lana Wachowski", "job": "Director"}},
				},
				"external_ids": map[string]any{"imdb_id": "tt0133093"},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	p := New(model.ScrapeProviderConfig{
		APIKey:   "test-key",
		BaseURL:  srv.URL,
		Language: "zh-CN",
	})
	cands, err := p.Search(context.Background(), scrape.Query{Title: "The Matrix", Year: 1999, ContentType: scrape.ContentMovie})
	if err != nil {
		t.Fatal(err)
	}
	if searchQuery != "The Matrix" {
		t.Fatalf("query = %q", searchQuery)
	}
	if len(cands) != 1 || cands[0].ID != "603" {
		t.Fatalf("candidates = %+v", cands)
	}
	if cands[0].ContentType != scrape.ContentMovie {
		t.Fatalf("content type = %q", cands[0].ContentType)
	}
	if !strings.HasPrefix(cands[0].PosterURL, "https://image.tmdb.org/") {
		t.Fatalf("poster = %q", cands[0].PosterURL)
	}

	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "The Matrix" || meta.Year != 1999 || meta.Runtime != 136 {
		t.Fatalf("meta = %+v", meta)
	}
	if len(meta.Genres) != 1 || meta.Genres[0] != "Action" {
		t.Fatalf("genres = %+v", meta.Genres)
	}
	if len(meta.Actors) != 1 || meta.Actors[0] != "Keanu Reeves" {
		t.Fatalf("actors = %+v", meta.Actors)
	}
	if meta.ExternalIDs["imdb"] != "tt0133093" {
		t.Fatalf("external ids = %+v", meta.ExternalIDs)
	}
	if len(meta.PosterURLs) != 1 || len(meta.FanartURLs) != 1 {
		t.Fatalf("images = %+v / %+v", meta.PosterURLs, meta.FanartURLs)
	}
}

func TestSearchWithoutKey(t *testing.T) {
	p := New(model.ScrapeProviderConfig{})
	if _, err := p.Search(context.Background(), scrape.Query{Title: "x", ContentType: scrape.ContentMovie}); err != scrape.ErrProviderNotConfigured {
		t.Fatalf("err = %v", err)
	}
}
