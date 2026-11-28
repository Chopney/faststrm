package db

import (
	"context"
	"database/sql"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
)

func TestScrapeRepoCRUD(t *testing.T) {
	conn, err := sql.Open("sqlite", "file::memory:?cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if err := RunMigrations(conn); err != nil {
		t.Fatal(err)
	}

	repo := NewScrapeRepo(conn)
	ctx := context.Background()
	item := &model.ScrapeItem{
		ID:        "item-1",
		Root:      "/media",
		StrmPath:  "/media/Movie.strm",
		MediaType: model.ScrapeMediaTypeMovie,
		Title:     "Movie",
		Year:      2024,
		Status:    model.ScrapeStatusPending,
	}
	if err := repo.Create(ctx, item); err != nil {
		t.Fatal(err)
	}

	got, err := repo.Get(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Title != "Movie" || got.Year != 2024 {
		t.Fatalf("got = %+v", got)
	}
	byPath, err := repo.GetByPath(ctx, item.StrmPath)
	if err != nil || byPath == nil || byPath.ID != item.ID {
		t.Fatalf("byPath = %+v err=%v", byPath, err)
	}

	item.Status = model.ScrapeStatusApplied
	if err := repo.Update(ctx, item); err != nil {
		t.Fatal(err)
	}
	items, total, err := repo.List(ctx, model.ScrapeStatusApplied, "Movie", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("list total=%d items=%+v", total, items)
	}

	if err := repo.SaveRaw(ctx, item.ID, "tmdb", []byte(`{"candidates":[{"id":"1"}]}`)); err != nil {
		t.Fatal(err)
	}
	raw, err := repo.Raw(ctx, item.ID)
	if err != nil || len(raw) != 1 {
		t.Fatalf("raw = %+v err=%v", raw, err)
	}

	stats, err := repo.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Total != 1 || stats.Applied != 1 {
		t.Fatalf("stats = %+v", stats)
	}
}
