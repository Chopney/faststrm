package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
)

// ScrapeRepo 刮削条目/原始结果读写。
type ScrapeRepo struct {
	db *sql.DB
}

// NewScrapeRepo 创建仓库。
func NewScrapeRepo(db *sql.DB) *ScrapeRepo {
	return &ScrapeRepo{db: db}
}

const scrapeItemColumns = `id, root, strm_path, media_type, title, year, season, episode, code,
	status, match_provider, match_id, confidence, nfo_path, poster_path, error, created_at, updated_at`

// Create 插入新条目。
func (r *ScrapeRepo) Create(ctx context.Context, item *model.ScrapeItem) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("scrape repo 未初始化")
	}
	now := time.Now().UnixMilli()
	if item.CreatedAt == 0 {
		item.CreatedAt = now
	}
	item.UpdatedAt = now
	_, err := r.db.ExecContext(ctx, `INSERT INTO scrape_items (`+scrapeItemColumns+`)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		item.ID, item.Root, item.StrmPath, item.MediaType, item.Title, item.Year, item.Season, item.Episode,
		item.Code, item.Status, item.MatchProvider, item.MatchID, item.Confidence, item.NFOPath,
		item.PosterPath, item.Error, item.CreatedAt, item.UpdatedAt)
	return err
}

// Update 更新条目。
func (r *ScrapeRepo) Update(ctx context.Context, item *model.ScrapeItem) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("scrape repo 未初始化")
	}
	item.UpdatedAt = time.Now().UnixMilli()
	_, err := r.db.ExecContext(ctx, `UPDATE scrape_items SET
		root=?, media_type=?, title=?, year=?, season=?, episode=?, code=?, status=?,
		match_provider=?, match_id=?, confidence=?, nfo_path=?, poster_path=?, error=?, updated_at=?
		WHERE id=?`,
		item.Root, item.MediaType, item.Title, item.Year, item.Season, item.Episode, item.Code,
		item.Status, item.MatchProvider, item.MatchID, item.Confidence, item.NFOPath, item.PosterPath,
		item.Error, item.UpdatedAt, item.ID)
	return err
}

// Get 按 ID 读取；不存在返回 (nil, nil)。
func (r *ScrapeRepo) Get(ctx context.Context, id string) (*model.ScrapeItem, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("scrape repo 未初始化")
	}
	row := r.db.QueryRowContext(ctx, `SELECT `+scrapeItemColumns+` FROM scrape_items WHERE id=?`, id)
	item, err := scanScrapeItem(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return item, err
}

// GetByPath 按 STRM 路径读取；不存在返回 (nil, nil)。
func (r *ScrapeRepo) GetByPath(ctx context.Context, strmPath string) (*model.ScrapeItem, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("scrape repo 未初始化")
	}
	row := r.db.QueryRowContext(ctx, `SELECT `+scrapeItemColumns+` FROM scrape_items WHERE strm_path=?`, strmPath)
	item, err := scanScrapeItem(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return item, err
}

// List 分页查询条目。
func (r *ScrapeRepo) List(ctx context.Context, status, query string, limit, offset int) ([]model.ScrapeItem, int, error) {
	if r == nil || r.db == nil {
		return nil, 0, fmt.Errorf("scrape repo 未初始化")
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	var where []string
	var args []any
	if status != "" {
		where = append(where, "status=?")
		args = append(args, status)
	}
	if q := strings.TrimSpace(query); q != "" {
		where = append(where, "(title LIKE ? OR strm_path LIKE ? OR code LIKE ?)")
		like := "%" + q + "%"
		args = append(args, like, like, like)
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scrape_items`+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+scrapeItemColumns+` FROM scrape_items`+clause+
		` ORDER BY updated_at DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.ScrapeItem, 0, limit)
	for rows.Next() {
		item, err := scanScrapeItem(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *item)
	}
	return out, total, rows.Err()
}

// ListLibrary 媒体库分页列表，支持按更新时间/创建时间排序和时间范围过滤。
func (r *ScrapeRepo) ListLibrary(ctx context.Context, status, query, sortBy string, since int64, limit, offset int) ([]model.ScrapeItem, int, error) {
	if r == nil || r.db == nil {
		return nil, 0, fmt.Errorf("scrape repo 未初始化")
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	var where []string
	var args []any
	if status != "" {
		where = append(where, "status=?")
		args = append(args, status)
	}
	if q := strings.TrimSpace(query); q != "" {
		where = append(where, "(title LIKE ? OR strm_path LIKE ? OR code LIKE ?)")
		like := "%" + q + "%"
		args = append(args, like, like, like)
	}
	if since > 0 {
		where = append(where, "updated_at >= ?")
		args = append(args, since)
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scrape_items`+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	orderBy := "updated_at DESC"
	switch sortBy {
	case "created":
		orderBy = "created_at DESC"
	case "title":
		orderBy = "title COLLATE NOCASE ASC, updated_at DESC"
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+scrapeItemColumns+` FROM scrape_items`+clause+
		` ORDER BY `+orderBy+` LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.ScrapeItem, 0, limit)
	for rows.Next() {
		item, err := scanScrapeItem(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *item)
	}
	return out, total, rows.Err()
}

// ListForBatch 返回批量任务候选（默认 pending/matched，按更新时间升序）。
func (r *ScrapeRepo) ListForBatch(ctx context.Context, status string, limit int) ([]model.ScrapeItem, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("scrape repo 未初始化")
	}
	if limit <= 0 || limit > 5000 {
		limit = 500
	}
	query := `SELECT ` + scrapeItemColumns + ` FROM scrape_items`
	var args []any
	if status != "" {
		query += ` WHERE status=?`
		args = append(args, status)
	} else {
		query += ` WHERE status IN (?, ?)`
		args = append(args, model.ScrapeStatusPending, model.ScrapeStatusMatched)
	}
	query += ` ORDER BY updated_at ASC LIMIT ?`
	args = append(args, limit)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.ScrapeItem, 0, limit)
	for rows.Next() {
		item, err := scanScrapeItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

// SaveMetadata 保存编辑/刮削后的完整元数据。
func (r *ScrapeRepo) SaveMetadata(ctx context.Context, itemID string, payload []byte, sourceURL string) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("scrape repo 未初始化")
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO scrape_metadata (item_id, payload, source_url, updated_at)
		VALUES (?,?,?,?)
		ON CONFLICT(item_id) DO UPDATE SET payload=excluded.payload,
		source_url=excluded.source_url, updated_at=excluded.updated_at`,
		itemID, string(payload), sourceURL, time.Now().UnixMilli())
	return err
}

// GetMetadata 读取完整元数据；不存在返回 (nil,"",nil)。
func (r *ScrapeRepo) GetMetadata(ctx context.Context, itemID string) ([]byte, string, error) {
	if r == nil || r.db == nil {
		return nil, "", fmt.Errorf("scrape repo 未初始化")
	}
	var payload, sourceURL string
	err := r.db.QueryRowContext(ctx, `SELECT payload, source_url FROM scrape_metadata WHERE item_id=?`, itemID).Scan(&payload, &sourceURL)
	if err == sql.ErrNoRows {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	return []byte(payload), sourceURL, nil
}

// ScrapeMetadataRecord 批量读取的元数据。
type ScrapeMetadataRecord struct {
	Payload   []byte
	SourceURL string
}

// ListMetadata 批量读取条目元数据，避免媒体库列表 N+1 查询。
func (r *ScrapeRepo) ListMetadata(ctx context.Context, ids []string) (map[string]ScrapeMetadataRecord, error) {
	out := make(map[string]ScrapeMetadataRecord, len(ids))
	if r == nil || r.db == nil {
		return out, fmt.Errorf("scrape repo 未初始化")
	}
	for start := 0; start < len(ids); start += 500 {
		end := start + 500
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, 0, len(chunk))
		for _, id := range chunk {
			args = append(args, id)
		}
		rows, err := r.db.QueryContext(ctx,
			`SELECT item_id, payload, source_url FROM scrape_metadata WHERE item_id IN (`+placeholders+`)`,
			args...,
		)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var itemID, payload, sourceURL string
			if err := rows.Scan(&itemID, &payload, &sourceURL); err != nil {
				rows.Close()
				return out, err
			}
			out[itemID] = ScrapeMetadataRecord{Payload: []byte(payload), SourceURL: sourceURL}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, err
		}
		rows.Close()
	}
	return out, nil
}

// SaveRaw 保存某来源的原始响应。
func (r *ScrapeRepo) SaveRaw(ctx context.Context, itemID, provider string, payload []byte) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("scrape repo 未初始化")
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO scrape_raw (item_id, provider, payload, fetched_at)
		VALUES (?,?,?,?)
		ON CONFLICT(item_id, provider) DO UPDATE SET payload=excluded.payload, fetched_at=excluded.fetched_at`,
		itemID, provider, string(payload), time.Now().UnixMilli())
	return err
}

// Raw 读取条目的全部来源原始响应。
func (r *ScrapeRepo) Raw(ctx context.Context, itemID string) (map[string]json.RawMessage, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("scrape repo 未初始化")
	}
	rows, err := r.db.QueryContext(ctx, `SELECT provider, payload FROM scrape_raw WHERE item_id=?`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]json.RawMessage)
	for rows.Next() {
		var provider, payload string
		if err := rows.Scan(&provider, &payload); err != nil {
			return nil, err
		}
		out[provider] = json.RawMessage(payload)
	}
	return out, rows.Err()
}

// Stats 队列统计。
func (r *ScrapeRepo) Stats(ctx context.Context) (model.ScrapeStats, error) {
	var out model.ScrapeStats
	if r == nil || r.db == nil {
		return out, fmt.Errorf("scrape repo 未初始化")
	}
	rows, err := r.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM scrape_items GROUP BY status`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return out, err
		}
		out.Total += n
		switch status {
		case model.ScrapeStatusPending:
			out.Pending = n
		case model.ScrapeStatusMatched:
			out.Matched = n
		case model.ScrapeStatusApplied:
			out.Applied = n
		case model.ScrapeStatusFailed:
			out.Failed = n
		case model.ScrapeStatusSkipped:
			out.Skipped = n
		}
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanScrapeItem(row rowScanner) (*model.ScrapeItem, error) {
	var item model.ScrapeItem
	err := row.Scan(&item.ID, &item.Root, &item.StrmPath, &item.MediaType, &item.Title, &item.Year,
		&item.Season, &item.Episode, &item.Code, &item.Status, &item.MatchProvider, &item.MatchID,
		&item.Confidence, &item.NFOPath, &item.PosterPath, &item.Error, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &item, nil
}
