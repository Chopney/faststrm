package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/db"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
	"github.com/wabisabi926/faststrm/internal/service/store"
)

type fakeScrapeProvider struct{}

func (fakeScrapeProvider) Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "fake",
		Name:         "Fake",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata},
		ContentTypes: []scrape.ContentType{scrape.ContentMovie},
	}
}

func (fakeScrapeProvider) Search(context.Context, scrape.Query) ([]scrape.Candidate, error) {
	return []scrape.Candidate{{Provider: "fake", ID: "1", Title: "Test Movie", Score: 0.99}}, nil
}

func (fakeScrapeProvider) Fetch(context.Context, scrape.Candidate) (*scrape.Metadata, error) {
	return &scrape.Metadata{
		Provider:    "fake",
		ProviderID:  "1",
		ContentType: scrape.ContentMovie,
		Title:       "Test Movie",
		Plot:        "plot",
		Year:        2024,
		ExternalIDs: map[string]string{"fake": "1"},
	}, nil
}

func newScrapeTestDeps(t *testing.T) (ScrapeDeps, string) {
	t.Helper()
	dir := t.TempDir()
	mediaDir := filepath.Join(dir, "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	strm := filepath.Join(mediaDir, "Test.Movie.2024.strm")
	if err := os.WriteFile(strm, []byte("https://example.com/a"), 0o644); err != nil {
		t.Fatal(err)
	}

	settingsStore := store.NewSettingsStore("salt", dir)
	if _, err := settingsStore.Update(func(s *model.Settings) error {
		s.Scrape.Enabled = true
		s.Scrape.Roots = []string{mediaDir}
		s.Scrape.WritePolicy = model.ScrapeWritePolicyFillMissing
		s.Scrape.Providers["fake"] = model.ScrapeProviderConfig{
			Enabled: true, Priority: 1, APIKey: "secret-key",
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	conn, err := db.OpenNew(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	reg := scrape.NewRegistry()
	if err := reg.Register(scrape.Factory{
		Descriptor: fakeScrapeProvider{}.Descriptor(),
		New:        func(model.ScrapeProviderConfig) scrape.Provider { return fakeScrapeProvider{} },
	}); err != nil {
		t.Fatal(err)
	}
	svc := scrape.New(scrape.Options{
		Settings: func() *model.Settings {
			s, err := settingsStore.ReadSettings()
			if err != nil {
				return nil
			}
			return s
		},
		Repo:     db.NewScrapeRepo(conn),
		Jobs:     db.NewScrapeJobRepo(conn),
		Registry: reg,
	})
	return ScrapeDeps{SettingsStore: settingsStore, Service: svc}, mediaDir
}

func doJSON(t *testing.T, h http.HandlerFunc, method, path string, body any, out any) int {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, reader)
	rr := httptest.NewRecorder()
	h(rr, req)
	if out != nil && rr.Code == http.StatusOK {
		if err := json.Unmarshal(rr.Body.Bytes(), out); err != nil {
			t.Fatalf("decode response: %v body=%s", err, rr.Body.String())
		}
	}
	return rr.Code
}

func TestScrapeHandlersScanSearchApply(t *testing.T) {
	deps, mediaDir := newScrapeTestDeps(t)

	var scanRes scrape.ScanResult
	if code := doJSON(t, HandleScrapeScanPOST(deps), http.MethodPost, "/api/scrape/scan", nil, &scanRes); code != http.StatusOK {
		t.Fatalf("scan code = %d", code)
	}
	if scanRes.Found != 1 || scanRes.Added != 1 {
		t.Fatalf("scan = %+v", scanRes)
	}

	var list struct {
		Items []model.ScrapeItem `json:"items"`
	}
	if code := doJSON(t, HandleScrapeItemsGET(deps), http.MethodGet, "/api/scrape/items", nil, &list); code != http.StatusOK {
		t.Fatalf("list code = %d", code)
	}
	if len(list.Items) != 1 {
		t.Fatalf("items = %+v", list.Items)
	}
	item := list.Items[0]

	var searchRes scrape.SearchResult
	if code := doJSON(t, HandleScrapeSearchPOST(deps), http.MethodPost, "/api/scrape/search", map[string]string{"id": item.ID}, &searchRes); code != http.StatusOK {
		t.Fatalf("search code = %d", code)
	}
	if len(searchRes.Candidates) != 1 || searchRes.Candidates[0].ID != "1" {
		t.Fatalf("candidates = %+v", searchRes.Candidates)
	}

	var applyRes scrape.ApplyResult
	if code := doJSON(t, HandleScrapeApplyPOST(deps), http.MethodPost, "/api/scrape/apply", map[string]any{
		"id": item.ID, "provider": "fake", "candidateId": "1", "writeImages": false,
	}, &applyRes); code != http.StatusOK {
		t.Fatalf("apply code = %d", code)
	}
	if applyRes.Item.Status != model.ScrapeStatusApplied {
		t.Fatalf("status = %s", applyRes.Item.Status)
	}
	nfo := filepath.Join(mediaDir, "movie.nfo")
	if _, err := os.Stat(nfo); err != nil {
		t.Fatalf("nfo missing: %v", err)
	}
}

func TestScrapeSettingsMasksSecrets(t *testing.T) {
	deps, _ := newScrapeTestDeps(t)
	var resp struct {
		Settings model.ScrapeSettings `json:"settings"`
	}
	if code := doJSON(t, HandleScrapeSettingsGET(deps), http.MethodGet, "/api/scrape/settings", nil, &resp); code != http.StatusOK {
		t.Fatalf("settings code = %d", code)
	}
	if got := resp.Settings.Providers["fake"].APIKey; got == "secret-key" || got == "" {
		t.Fatalf("api key not masked: %q", got)
	}

	if code := doJSON(t, HandleScrapeSettingsPOST(deps), http.MethodPost, "/api/scrape/settings", map[string]any{
		"enabled": true,
		"providers": map[string]any{
			"fake": map[string]any{"enabled": true, "priority": 2},
		},
	}, nil); code != http.StatusOK {
		t.Fatalf("settings save code = %d", code)
	}
}

func TestScrapeCompareEndpoint(t *testing.T) {
	deps, _ := newScrapeTestDeps(t)
	if code := doJSON(t, HandleScrapeScanPOST(deps), http.MethodPost, "/api/scrape/scan", nil, nil); code != http.StatusOK {
		t.Fatalf("scan code = %d", code)
	}
	var list struct {
		Items []model.ScrapeItem `json:"items"`
	}
	if code := doJSON(t, HandleScrapeItemsGET(deps), http.MethodGet, "/api/scrape/items", nil, &list); code != http.StatusOK || len(list.Items) != 1 {
		t.Fatalf("list code=%d items=%+v", code, list.Items)
	}
	item := list.Items[0]
	if code := doJSON(t, HandleScrapeSearchPOST(deps), http.MethodPost, "/api/scrape/search", map[string]string{"id": item.ID}, nil); code != http.StatusOK {
		t.Fatalf("search code = %d", code)
	}
	var result scrape.CompareResult
	if code := doJSON(t, HandleScrapeComparePOST(deps), http.MethodPost, "/api/scrape/compare", map[string]string{"id": item.ID}, &result); code != http.StatusOK {
		t.Fatalf("compare code = %d", code)
	}
	if len(result.Sources) != 1 || result.Fields["title"].Selected != "fake" {
		t.Fatalf("compare result = %+v", result)
	}
	if code := doJSON(t, HandleScrapeApplyPOST(deps), http.MethodPost, "/api/scrape/apply", map[string]any{
		"id": item.ID, "provider": "fake", "candidateId": "1", "writeImages": false,
		"fieldSources": map[string]string{"title": "fake"},
	}, nil); code != http.StatusOK {
		t.Fatalf("apply code = %d", code)
	}
}

func TestScrapeScanImportsExistingNFO(t *testing.T) {
	deps, mediaDir := newScrapeTestDeps(t)
	const nfo = `<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <title>Imported Movie</title>
  <year>2024</year>
  <premiered>2024-01-02</premiered>
  <runtime>120</runtime>
  <num>TEST-1</num>
  <actor><name>Actor A</name></actor>
  <tag>Tag A</tag>
</movie>`
	if err := os.WriteFile(filepath.Join(mediaDir, "Test.Movie.2024.nfo"), []byte(nfo), 0o644); err != nil {
		t.Fatal(err)
	}

	var scanRes scrape.ScanResult
	if code := doJSON(t, HandleScrapeScanPOST(deps), http.MethodPost, "/api/scrape/scan", nil, &scanRes); code != http.StatusOK {
		t.Fatalf("scan code = %d", code)
	}
	if scanRes.Added != 1 || scanRes.Imported != 1 {
		t.Fatalf("scan = %+v", scanRes)
	}

	var list struct {
		Items []model.ScrapeItem `json:"items"`
	}
	if code := doJSON(t, HandleScrapeItemsGET(deps), http.MethodGet, "/api/scrape/items", nil, &list); code != http.StatusOK || len(list.Items) != 1 {
		t.Fatalf("items code=%d items=%+v", code, list.Items)
	}
	if list.Items[0].Status != model.ScrapeStatusApplied || list.Items[0].Title != "Imported Movie" {
		t.Fatalf("item = %+v", list.Items[0])
	}

	var lib struct {
		Items []scrape.LibraryItem `json:"items"`
	}
	if code := doJSON(t, HandleScrapeLibraryGET(deps), http.MethodGet, "/api/scrape/library", nil, &lib); code != http.StatusOK || len(lib.Items) != 1 {
		t.Fatalf("library code=%d items=%+v", code, lib.Items)
	}
	if lib.Items[0].Metadata == nil || lib.Items[0].Metadata.Title != "Imported Movie" {
		t.Fatalf("metadata = %+v", lib.Items[0].Metadata)
	}
}

func TestScrapeLibraryAndMetadataEdit(t *testing.T) {
	deps, _ := newScrapeTestDeps(t)
	if code := doJSON(t, HandleScrapeScanPOST(deps), http.MethodPost, "/api/scrape/scan", nil, nil); code != http.StatusOK {
		t.Fatalf("scan code = %d", code)
	}
	var list struct {
		Items []model.ScrapeItem `json:"items"`
	}
	if code := doJSON(t, HandleScrapeItemsGET(deps), http.MethodGet, "/api/scrape/items", nil, &list); code != http.StatusOK || len(list.Items) != 1 {
		t.Fatalf("list code=%d items=%+v", code, list.Items)
	}
	item := list.Items[0]
	if code := doJSON(t, HandleScrapeSearchPOST(deps), http.MethodPost, "/api/scrape/search", map[string]string{"id": item.ID}, nil); code != http.StatusOK {
		t.Fatalf("search code = %d", code)
	}
	if code := doJSON(t, HandleScrapeApplyPOST(deps), http.MethodPost, "/api/scrape/apply", map[string]any{
		"id": item.ID, "provider": "fake", "candidateId": "1", "writeImages": false,
	}, nil); code != http.StatusOK {
		t.Fatalf("apply code = %d", code)
	}

	var lib struct {
		Items []scrape.LibraryItem `json:"items"`
	}
	if code := doJSON(t, HandleScrapeLibraryGET(deps), http.MethodGet, "/api/scrape/library", nil, &lib); code != http.StatusOK || len(lib.Items) != 1 {
		t.Fatalf("library code=%d items=%+v", code, lib.Items)
	}
	if lib.Items[0].Metadata == nil || lib.Items[0].Metadata.Title != "Test Movie" {
		t.Fatalf("metadata = %+v", lib.Items[0].Metadata)
	}

	var updated scrape.LibraryItem
	if code := doJSON(t, HandleScrapeMetadataPUT(deps), http.MethodPut, "/api/scrape/item/metadata", map[string]any{
		"id": item.ID,
		"metadata": map[string]any{
			"provider": "fake", "providerId": "1", "title": "Edited Title", "year": 2024,
			"code": "TEST-1", "plot": "edited plot",
		},
		"writeNfo": false,
	}, &updated); code != http.StatusOK {
		t.Fatalf("metadata update code = %d", code)
	}
	if updated.Metadata == nil || updated.Metadata.Title != "Edited Title" || updated.Item.Status != model.ScrapeStatusMatched {
		t.Fatalf("updated = %+v", updated)
	}
}

func TestScrapeBatchAuto(t *testing.T) {
	deps, mediaDir := newScrapeTestDeps(t)
	if code := doJSON(t, HandleScrapeScanPOST(deps), http.MethodPost, "/api/scrape/scan", nil, nil); code != http.StatusOK {
		t.Fatalf("scan code = %d", code)
	}
	var job model.ScrapeJob
	if code := doJSON(t, HandleScrapeBatchStartPOST(deps), http.MethodPost, "/api/scrape/jobs", map[string]any{
		"mode": "auto", "limit": 10, "writeImages": false,
	}, &job); code != http.StatusOK {
		t.Fatalf("start batch code = %d", code)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var got model.ScrapeJob
		if code := doJSON(t, HandleScrapeJobGET(deps), http.MethodGet, "/api/scrape/job?id="+job.ID, nil, &got); code != http.StatusOK {
			t.Fatalf("get job code = %d", code)
		}
		if got.Status == model.ScrapeJobStatusCompleted || got.Status == model.ScrapeJobStatusFailed || got.Status == model.ScrapeJobStatusCancelled {
			job = got
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if job.Status != model.ScrapeJobStatusCompleted {
		t.Fatalf("job status = %s error=%s", job.Status, job.Error)
	}
	if job.Succeeded != 1 {
		t.Fatalf("job = %+v", job)
	}
	if _, err := os.Stat(filepath.Join(mediaDir, "movie.nfo")); err != nil {
		t.Fatalf("nfo missing: %v", err)
	}
}
