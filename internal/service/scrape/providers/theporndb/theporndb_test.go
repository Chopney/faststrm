package theporndb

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

func TestThePornDBSearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		scene := map[string]any{
			"id": "s1", "title": "TPDB Title", "code": "ABP-123", "date": "2024-01-02",
			"duration": 7200, "director": "Director A", "details": "plot",
			"studio": map[string]any{"name": "Studio A"},
			"tags":   []map[string]any{{"name": "Tag A"}},
			"performers": []map[string]any{
				{"as": "", "performer": map[string]any{"name": "Actor A"}},
			},
			"images": []map[string]any{{"url": "http://img/1.jpg"}},
		}
		if strings.Contains(body.Query, "searchScene") {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"searchScene": []any{scene}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"findScene": scene}})
	}))
	defer srv.Close()

	p := New(model.ScrapeProviderConfig{BaseURL: srv.URL, Token: "token"})
	cands, err := p.Search(context.Background(), scrape.Query{Code: "ABP-123", ContentType: scrape.ContentAdult})
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || cands[0].ID != "s1" {
		t.Fatalf("candidates = %+v", cands)
	}
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "TPDB Title" || meta.Code != "ABP-123" || meta.Year != 2024 || meta.Runtime != 120 {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Studio != "Studio A" || len(meta.Actors) != 1 || len(meta.Tags) != 1 {
		t.Fatalf("entities = %+v", meta)
	}
	if len(meta.PosterURLs) != 1 || len(meta.FanartURLs) != 1 {
		t.Fatalf("images = %+v", meta)
	}
}
