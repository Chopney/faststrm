package db

import (
	"context"
	"database/sql"
	"testing"

	"github.com/wabisabi926/faststrm/internal/model"
)

func TestScrapeJobRepo(t *testing.T) {
	conn, err := sql.Open("sqlite", "file:jobtest?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if err := RunMigrations(conn); err != nil {
		t.Fatal(err)
	}
	repo := NewScrapeJobRepo(conn)
	ctx := context.Background()
	job := &model.ScrapeJob{ID: "job-1", Mode: model.ScrapeJobModeAuto, Status: model.ScrapeJobStatusRunning, Total: 3}
	if err := repo.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, job.ID)
	if err != nil || got == nil || got.Total != 3 {
		t.Fatalf("get = %+v err=%v", got, err)
	}
	job.Status = model.ScrapeJobStatusCompleted
	job.Succeeded = 3
	if err := repo.Update(ctx, job); err != nil {
		t.Fatal(err)
	}
	jobs, err := repo.List(ctx, 10)
	if err != nil || len(jobs) != 1 || jobs[0].Succeeded != 3 {
		t.Fatalf("list = %+v err=%v", jobs, err)
	}

	job2 := &model.ScrapeJob{ID: "job-2", Mode: model.ScrapeJobModeSearch, Status: model.ScrapeJobStatusRunning}
	if err := repo.Create(ctx, job2); err != nil {
		t.Fatal(err)
	}
	if err := repo.FailRunning(ctx); err != nil {
		t.Fatal(err)
	}
	got2, err := repo.Get(ctx, job2.ID)
	if err != nil || got2.Status != model.ScrapeJobStatusFailed {
		t.Fatalf("fail running = %+v err=%v", got2, err)
	}
}
