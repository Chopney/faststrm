package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
)

// ScrapeJobRepo 批量刮削任务读写。
type ScrapeJobRepo struct {
	db *sql.DB
}

// NewScrapeJobRepo 创建任务仓库。
func NewScrapeJobRepo(db *sql.DB) *ScrapeJobRepo {
	return &ScrapeJobRepo{db: db}
}

const scrapeJobColumns = `id, mode, status, total, processed, succeeded, failed, skipped,
	current, error, created_at, updated_at, started_at, ended_at`

// Create 插入任务。
func (r *ScrapeJobRepo) Create(ctx context.Context, job *model.ScrapeJob) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("scrape job repo 未初始化")
	}
	now := time.Now().UnixMilli()
	if job.CreatedAt == 0 {
		job.CreatedAt = now
	}
	job.UpdatedAt = now
	_, err := r.db.ExecContext(ctx, `INSERT INTO scrape_jobs (`+scrapeJobColumns+`)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		job.ID, job.Mode, job.Status, job.Total, job.Processed, job.Succeeded, job.Failed,
		job.Skipped, job.Current, job.Error, job.CreatedAt, job.UpdatedAt, job.StartedAt, job.EndedAt)
	return err
}

// Update 更新任务。
func (r *ScrapeJobRepo) Update(ctx context.Context, job *model.ScrapeJob) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("scrape job repo 未初始化")
	}
	job.UpdatedAt = time.Now().UnixMilli()
	_, err := r.db.ExecContext(ctx, `UPDATE scrape_jobs SET
		mode=?, status=?, total=?, processed=?, succeeded=?, failed=?, skipped=?,
		current=?, error=?, updated_at=?, started_at=?, ended_at=?
		WHERE id=?`,
		job.Mode, job.Status, job.Total, job.Processed, job.Succeeded, job.Failed, job.Skipped,
		job.Current, job.Error, job.UpdatedAt, job.StartedAt, job.EndedAt, job.ID)
	return err
}

// Get 按 ID 读取；不存在返回 (nil, nil)。
func (r *ScrapeJobRepo) Get(ctx context.Context, id string) (*model.ScrapeJob, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("scrape job repo 未初始化")
	}
	row := r.db.QueryRowContext(ctx, `SELECT `+scrapeJobColumns+` FROM scrape_jobs WHERE id=?`, id)
	job, err := scanScrapeJob(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return job, err
}

// List 返回最近的任务。
func (r *ScrapeJobRepo) List(ctx context.Context, limit int) ([]model.ScrapeJob, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("scrape job repo 未初始化")
	}
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+scrapeJobColumns+` FROM scrape_jobs
		ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.ScrapeJob, 0, limit)
	for rows.Next() {
		job, err := scanScrapeJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *job)
	}
	return out, rows.Err()
}

// FailRunning 服务重启时把未完成任务标记失败，避免前端看到永久 running。
func (r *ScrapeJobRepo) FailRunning(ctx context.Context) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("scrape job repo 未初始化")
	}
	now := time.Now().UnixMilli()
	_, err := r.db.ExecContext(ctx, `UPDATE scrape_jobs
		SET status=?, error=?, updated_at=?, ended_at=?
		WHERE status IN (?, ?)`,
		model.ScrapeJobStatusFailed, "服务重启，任务中断", now, now,
		model.ScrapeJobStatusQueued, model.ScrapeJobStatusRunning)
	return err
}

func scanScrapeJob(row rowScanner) (*model.ScrapeJob, error) {
	var job model.ScrapeJob
	err := row.Scan(&job.ID, &job.Mode, &job.Status, &job.Total, &job.Processed, &job.Succeeded,
		&job.Failed, &job.Skipped, &job.Current, &job.Error, &job.CreatedAt, &job.UpdatedAt,
		&job.StartedAt, &job.EndedAt)
	if err != nil {
		return nil, err
	}
	return &job, nil
}
