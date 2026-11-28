package scrape

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
)

func writeTestStrm(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("https://example.com/stream"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWriterPreservesExistingPerFileNFO(t *testing.T) {
	dir := t.TempDir()
	strm := filepath.Join(dir, "DWS-01.strm")
	writeTestStrm(t, strm)
	existingNFO := filepath.Join(dir, "DWS-01.nfo")
	if err := os.WriteFile(existingNFO, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "poster.jpg"), []byte("poster"), 0o644); err != nil {
		t.Fatal(err)
	}

	item := model.ScrapeItem{StrmPath: strm, MediaType: model.ScrapeMediaTypeAdult, Code: "DWS-01"}
	meta := &Metadata{ContentType: ContentAdult, Title: "New", Code: "DWS-01", PosterURLs: []string{"http://example.com/p.jpg"}}
	res, err := NewWriter().Write(context.Background(), item, meta, WriteOptions{
		WritePolicy:    model.ScrapeWritePolicyFillMissing,
		Naming:         model.ScrapeNamingAuto,
		DownloadImages: true,
		ImageTypes:     []string{model.ScrapeImagePoster},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.NFOPath != existingNFO || !res.Skipped {
		t.Fatalf("res = %+v, want skip existing %s", res, existingNFO)
	}
	if _, err := os.Stat(filepath.Join(dir, "movie.nfo")); !os.IsNotExist(err) {
		t.Fatalf("should not create movie.nfo: %v", err)
	}
	if len(res.ImagePaths) != 1 || res.ImagePaths[0] != filepath.Join(dir, "poster.jpg") {
		t.Fatalf("image paths = %+v", res.ImagePaths)
	}
}

func TestWriterMovieNFO(t *testing.T) {
	dir := t.TempDir()
	strm := filepath.Join(dir, "The.Matrix.1999.strm")
	writeTestStrm(t, strm)

	item := model.ScrapeItem{
		ID:        "1",
		StrmPath:  strm,
		MediaType: model.ScrapeMediaTypeMovie,
		Title:     "The Matrix",
	}
	meta := &Metadata{
		Provider:    "tmdb",
		ContentType: ContentMovie,
		Title:       "The Matrix",
		Plot:        "A & B <test>",
		Year:        1999,
		Release:     "1999-03-31",
		Runtime:     136,
		Rating:      8.2,
		Genres:      []string{"Action"},
		Directors:   []string{"Lana Wachowski"},
		Actors:      []string{"Keanu Reeves"},
		ExternalIDs: map[string]string{"tmdb": "603", "imdb": "tt0133093"},
	}

	res, err := NewWriter().Write(context.Background(), item, meta, WriteOptions{
		WritePolicy: model.ScrapeWritePolicyFillMissing,
		Naming:      model.ScrapeNamingAuto,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.NFOPath != filepath.Join(dir, "movie.nfo") {
		t.Fatalf("nfo path = %q", res.NFOPath)
	}
	data, err := os.ReadFile(res.NFOPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"<title>The Matrix</title>",
		"<year>1999</year>",
		"<plot>A &amp; B &lt;test&gt;</plot>",
		"<uniqueid type=\"tmdb\" default=\"true\">603</uniqueid>",
		"<imdbid>tt0133093</imdbid>",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("nfo missing %q:\n%s", want, text)
		}
	}
}

func TestWriterFillMissingDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	strm := filepath.Join(dir, "Movie.strm")
	writeTestStrm(t, strm)
	nfo := filepath.Join(dir, "movie.nfo")
	if err := os.WriteFile(nfo, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}

	item := model.ScrapeItem{StrmPath: strm, MediaType: model.ScrapeMediaTypeMovie}
	meta := &Metadata{ContentType: ContentMovie, Title: "New Title"}
	res, err := NewWriter().Write(context.Background(), item, meta, WriteOptions{
		WritePolicy: model.ScrapeWritePolicyFillMissing,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Skipped {
		t.Fatal("expected skipped")
	}
	data, _ := os.ReadFile(nfo)
	if string(data) != "existing" {
		t.Fatalf("nfo overwritten: %q", string(data))
	}
}

func TestWriterPerFileNaming(t *testing.T) {
	dir := t.TempDir()
	writeTestStrm(t, filepath.Join(dir, "A.strm"))
	writeTestStrm(t, filepath.Join(dir, "B.strm"))

	item := model.ScrapeItem{StrmPath: filepath.Join(dir, "A.strm"), MediaType: model.ScrapeMediaTypeMovie}
	meta := &Metadata{ContentType: ContentMovie, Title: "A"}
	res, err := NewWriter().Write(context.Background(), item, meta, WriteOptions{
		WritePolicy: model.ScrapeWritePolicyOverwrite,
		Naming:      model.ScrapeNamingPerFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.NFOPath != filepath.Join(dir, "A.nfo") {
		t.Fatalf("nfo path = %q", res.NFOPath)
	}
}

func TestWriterTVShowNFO(t *testing.T) {
	dir := t.TempDir()
	strm := filepath.Join(dir, "Show.strm")
	writeTestStrm(t, strm)
	item := model.ScrapeItem{StrmPath: strm, MediaType: model.ScrapeMediaTypeTVShow}
	meta := &Metadata{ContentType: ContentTVShow, Title: "Show", Plot: "plot"}
	res, err := NewWriter().Write(context.Background(), item, meta, WriteOptions{
		WritePolicy: model.ScrapeWritePolicyOverwrite,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.NFOPath != filepath.Join(dir, "tvshow.nfo") {
		t.Fatalf("nfo path = %q", res.NFOPath)
	}
}

func TestWriterPreviewDoesNotWrite(t *testing.T) {
	dir := t.TempDir()
	strm := filepath.Join(dir, "Movie.strm")
	writeTestStrm(t, strm)
	res, err := NewWriter().Write(context.Background(), model.ScrapeItem{StrmPath: strm, MediaType: model.ScrapeMediaTypeMovie},
		&Metadata{ContentType: ContentMovie, Title: "Movie"}, WriteOptions{
			WritePolicy: model.ScrapeWritePolicyPreviewOnly,
		})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(res.NFOPath); !os.IsNotExist(err) {
		t.Fatalf("preview should not write: %v", err)
	}
}

func TestWriterDownloadsPoster(t *testing.T) {
	dir := t.TempDir()
	strm := filepath.Join(dir, "Movie.strm")
	writeTestStrm(t, strm)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("jpeg-bytes"))
	}))
	defer srv.Close()

	item := model.ScrapeItem{StrmPath: strm, MediaType: model.ScrapeMediaTypeMovie}
	meta := &Metadata{ContentType: ContentMovie, Title: "Movie", PosterURLs: []string{srv.URL + "/poster.jpg"}}
	res, err := NewWriter().Write(context.Background(), item, meta, WriteOptions{
		WritePolicy:    model.ScrapeWritePolicyFillMissing,
		DownloadImages: true,
		ImageTypes:     []string{model.ScrapeImagePoster},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.ImagePaths) != 1 {
		t.Fatalf("images = %v", res.ImagePaths)
	}
	data, err := os.ReadFile(res.ImagePaths[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "jpeg-bytes" {
		t.Fatalf("image content = %q", string(data))
	}
}
