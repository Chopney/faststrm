package scrape

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadExistingNFO(t *testing.T) {
	dir := t.TempDir()
	strmPath := filepath.Join(dir, "ABP-123.strm")
	nfoPath := filepath.Join(dir, "ABP-123.nfo")
	posterPath := filepath.Join(dir, "poster.jpg")
	if err := os.WriteFile(strmPath, []byte("https://example.com"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(posterPath, []byte("poster"), 0o644); err != nil {
		t.Fatal(err)
	}
	const nfo = `<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <title>Existing NFO Title</title>
  <originaltitle>Original Title</originaltitle>
  <plot>Existing plot</plot>
  <year>2024</year>
  <premiered>2024-01-02</premiered>
  <runtime>120</runtime>
  <rating>8.5</rating>
  <studio>Studio A</studio>
  <publisher>Label A</publisher>
  <series>Series A</series>
  <num>ABP-123</num>
  <tag>Tag A</tag>
  <genre>Genre A</genre>
  <director>Director A</director>
  <actor><name>Actor A</name></actor>
  <poster>https://img.example/poster.jpg</poster>
  <fanart><thumb>https://img.example/fanart.jpg</thumb></fanart>
</movie>`
	if err := os.WriteFile(nfoPath, []byte(nfo), 0o644); err != nil {
		t.Fatal(err)
	}

	imp := readExistingNFO(strmPath, "adult")
	if imp == nil || imp.Metadata == nil {
		t.Fatal("expected imported NFO")
	}
	meta := imp.Metadata
	if meta.Provider != "nfo" || meta.Title != "Existing NFO Title" || meta.Code != "ABP-123" {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Year != 2024 || meta.Runtime != 120 || meta.Rating != 8.5 {
		t.Fatalf("numbers = %+v", meta)
	}
	if meta.Studio != "Studio A" || meta.Publisher != "Label A" || meta.Series != "Series A" {
		t.Fatalf("entities = %+v", meta)
	}
	if len(meta.Actors) != 1 || len(meta.Tags) != 1 || len(meta.Genres) != 1 || len(meta.Directors) != 1 {
		t.Fatalf("lists = %+v", meta)
	}
	if imp.NFOPath != nfoPath || imp.PosterPath != posterPath {
		t.Fatalf("paths = %+v", imp)
	}
}
