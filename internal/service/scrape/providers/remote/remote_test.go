package remote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

func TestRemoteProviderSearchFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/search":
			_ = json.NewEncoder(w).Encode([]map[string]any{{
				"id": "abc", "title": "FC2-1234567", "year": 2024, "score": 0.9, "code": "FC2-1234567",
			}})
		case "/v1/fetch":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"provider": "remote", "providerId": "abc", "contentType": "adult",
				"title": "Title", "code": "FC2-1234567", "plot": "plot",
				"posterUrls": []string{"http://img/poster.jpg"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := New(model.ScrapeProviderConfig{BaseURL: srv.URL, Token: "token"})
	cands, err := p.Search(context.Background(), scrape.Query{Title: "FC2-1234567", ContentType: scrape.ContentAdult})
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || cands[0].Provider != "remote" || cands[0].ContentType != scrape.ContentAdult {
		t.Fatalf("candidates = %+v", cands)
	}
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "Title" || meta.ContentType != scrape.ContentAdult {
		t.Fatalf("meta = %+v", meta)
	}
	if len(meta.PosterURLs) != 1 {
		t.Fatalf("posters = %+v", meta.PosterURLs)
	}
}

func TestRemoteProviderNotConfigured(t *testing.T) {
	p := New(model.ScrapeProviderConfig{})
	if _, err := p.Search(context.Background(), scrape.Query{}); err != scrape.ErrProviderNotConfigured {
		t.Fatalf("err = %v", err)
	}
}
