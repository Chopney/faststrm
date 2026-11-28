package db

import "database/sql"

// 刮削相关表：P0 只保存条目与各来源原始结果；批量 job/字段级来源在后续迁移补。
func init() {
	RegisterMigration(3, "scrape_tables", func(tx *sql.Tx) error {
		stmts := []string{
			`CREATE TABLE IF NOT EXISTS scrape_items (
				id             TEXT PRIMARY KEY,
				root           TEXT NOT NULL DEFAULT '',
				strm_path      TEXT NOT NULL UNIQUE,
				media_type     TEXT NOT NULL DEFAULT '',
				title          TEXT NOT NULL DEFAULT '',
				year           INTEGER NOT NULL DEFAULT 0,
				season         INTEGER NOT NULL DEFAULT 0,
				episode        INTEGER NOT NULL DEFAULT 0,
				code           TEXT NOT NULL DEFAULT '',
				status         TEXT NOT NULL DEFAULT 'pending',
				match_provider TEXT NOT NULL DEFAULT '',
				match_id       TEXT NOT NULL DEFAULT '',
				confidence     REAL NOT NULL DEFAULT 0,
				nfo_path       TEXT NOT NULL DEFAULT '',
				poster_path    TEXT NOT NULL DEFAULT '',
				error          TEXT NOT NULL DEFAULT '',
				created_at     INTEGER NOT NULL DEFAULT 0,
				updated_at     INTEGER NOT NULL DEFAULT 0
			)`,
			`CREATE INDEX IF NOT EXISTS idx_scrape_items_status ON scrape_items(status)`,
			`CREATE INDEX IF NOT EXISTS idx_scrape_items_root ON scrape_items(root)`,
			`CREATE TABLE IF NOT EXISTS scrape_raw (
				item_id    TEXT NOT NULL,
				provider   TEXT NOT NULL,
				payload    TEXT NOT NULL,
				fetched_at INTEGER NOT NULL DEFAULT 0,
				PRIMARY KEY (item_id, provider)
			)`,
		}
		for _, stmt := range stmts {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
		return nil
	})

	// migrations.go 的 init 在其文件内先执行，officialRegistry 快照会漏掉本文件的 v3/v4；
	// 这里补一次快照，保证测试隔离恢复时包含刮削表。
	officialRegistry = make([]migration, len(registry))
	copy(officialRegistry, registry)
}

func init() {
	RegisterMigration(4, "scrape_jobs", func(tx *sql.Tx) error {
		stmts := []string{
			`CREATE TABLE IF NOT EXISTS scrape_jobs (
				id         TEXT PRIMARY KEY,
				mode       TEXT NOT NULL DEFAULT 'auto',
				status     TEXT NOT NULL DEFAULT 'queued',
				total      INTEGER NOT NULL DEFAULT 0,
				processed  INTEGER NOT NULL DEFAULT 0,
				succeeded  INTEGER NOT NULL DEFAULT 0,
				failed     INTEGER NOT NULL DEFAULT 0,
				skipped    INTEGER NOT NULL DEFAULT 0,
				current    TEXT NOT NULL DEFAULT '',
				error      TEXT NOT NULL DEFAULT '',
				created_at INTEGER NOT NULL DEFAULT 0,
				updated_at INTEGER NOT NULL DEFAULT 0,
				started_at INTEGER NOT NULL DEFAULT 0,
				ended_at   INTEGER NOT NULL DEFAULT 0
			)`,
			`CREATE INDEX IF NOT EXISTS idx_scrape_jobs_status ON scrape_jobs(status)`,
			`CREATE INDEX IF NOT EXISTS idx_scrape_jobs_created ON scrape_jobs(created_at)`,
		}
		for _, stmt := range stmts {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
		return nil
	})

	// v4 在另一个 init 中注册；再次刷新快照，确保 resetForTest 能看到完整官方迁移。
	officialRegistry = make([]migration, len(registry))
	copy(officialRegistry, registry)
}

func init() {
	RegisterMigration(5, "scrape_metadata", func(tx *sql.Tx) error {
		stmts := []string{
			`CREATE TABLE IF NOT EXISTS scrape_metadata (
				item_id    TEXT PRIMARY KEY,
				payload    TEXT NOT NULL DEFAULT '{}',
				source_url TEXT NOT NULL DEFAULT '',
				updated_at INTEGER NOT NULL DEFAULT 0
			)`,
		}
		for _, stmt := range stmts {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
		return nil
	})
	officialRegistry = make([]migration, len(registry))
	copy(officialRegistry, registry)
}

func init() {
	RegisterMigration(6, "scrape_items_updated_at_index", func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_scrape_items_updated_at ON scrape_items(updated_at DESC)`)
		return err
	})
	officialRegistry = make([]migration, len(registry))
	copy(officialRegistry, registry)
}

func init() {
	RegisterMigration(7, "scrape_items_created_at_index", func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_scrape_items_created_at ON scrape_items(created_at DESC)`)
		return err
	})
	officialRegistry = make([]migration, len(registry))
	copy(officialRegistry, registry)
}
