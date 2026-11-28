package dmm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

func TestDMMSearchAndFetch(t *testing.T) {
	var requestedID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		requestedID, _ = body.Variables["id"].(string)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"ppvContent": map[string]any{
					"title":             "DMM Test Title",
					"description":       "plot",
					"deliveryStartDate": "2024-01-02T00:00:00+09:00",
					"duration":          7200,
					"actresses":         []map[string]any{{"name": "Actor A"}},
					"directors":         []map[string]any{{"name": "Director A"}},
					"series":            map[string]any{"name": "Series A"},
					"maker":             map[string]any{"name": "Studio A"},
					"label":             map[string]any{"name": "Label A"},
					"genres":            []map[string]any{{"name": "Tag A"}},
					"packageImage":      map[string]any{"largeUrl": "http://img/large.jpg", "mediumUrl": "http://img/medium.jpg"},
					"sampleImages":      []map[string]any{{"imageUrl": "http://img/s1.jpg", "largeImageUrl": "http://img/s1l.jpg"}},
				},
			},
		})
	}))
	defer srv.Close()

	p := New(model.ScrapeProviderConfig{BaseURL: srv.URL})
	cands, err := p.Search(context.Background(), scrape.Query{Code: "BXA-002", ContentType: scrape.ContentAdult})
	if err != nil {
		t.Fatal(err)
	}
	if requestedID != "bxa00002" {
		t.Fatalf("requested id = %q", requestedID)
	}
	if len(cands) != 1 || cands[0].ID != "bxa00002" {
		t.Fatalf("candidates = %+v", cands)
	}
	meta, err := p.Fetch(context.Background(), cands[0])
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "DMM Test Title" || meta.Year != 2024 || meta.Runtime != 120 {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Studio != "Studio A" || meta.Publisher != "Label A" || meta.Series != "Series A" {
		t.Fatalf("entities = %+v", meta)
	}
	if len(meta.Actors) != 1 || len(meta.Tags) != 1 || len(meta.PosterURLs) != 1 || len(meta.FanartURLs) != 1 {
		t.Fatalf("lists = %+v", meta)
	}
}
