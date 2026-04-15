package db

import (
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	db.SetMaxOpenConns(1)

	if err := migrate(db); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}

	return db, nil
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
		PRAGMA journal_mode=WAL;
		PRAGMA foreign_keys=ON;

		CREATE TABLE IF NOT EXISTS projects (
			id                INTEGER PRIMARY KEY AUTOINCREMENT,
			name              TEXT    NOT NULL DEFAULT 'Untitled',
			system_prompt     TEXT    NOT NULL DEFAULT '',
			storyline_context TEXT    NOT NULL DEFAULT 'medium',
			editor_endpoint   TEXT    NOT NULL DEFAULT '',
			editor_model      TEXT    NOT NULL DEFAULT '',
			editor_api_key    TEXT    NOT NULL DEFAULT '',
			chat_endpoint     TEXT    NOT NULL DEFAULT '',
			chat_model        TEXT    NOT NULL DEFAULT '',
			chat_api_key      TEXT    NOT NULL DEFAULT '',
			created_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS documents (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			type       TEXT    NOT NULL CHECK(type IN ('chapter','storyline','character')),
			title      TEXT    NOT NULL DEFAULT 'Untitled',
			file_path  TEXT    NOT NULL DEFAULT '',
			position   INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS drafts (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			document_id INTEGER NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
			title       TEXT    NOT NULL DEFAULT 'Draft',
			file_path   TEXT    NOT NULL DEFAULT '',
			created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS settings (
			id                INTEGER PRIMARY KEY CHECK(id = 1),
			editor_endpoint   TEXT    NOT NULL DEFAULT '',
			editor_model      TEXT    NOT NULL DEFAULT '',
			editor_api_key    TEXT    NOT NULL DEFAULT '',
			chat_endpoint     TEXT    NOT NULL DEFAULT '',
			chat_model        TEXT    NOT NULL DEFAULT '',
			chat_api_key      TEXT    NOT NULL DEFAULT '',
			theme             TEXT    NOT NULL DEFAULT 'light',
			storyline_context TEXT    NOT NULL DEFAULT 'medium'
		);

		INSERT OR IGNORE INTO settings (id) VALUES (1);
	`)
	if err != nil {
		return err
	}

	// Additive migrations — safe to re-run on existing databases
	for _, stmt := range []string{
		`ALTER TABLE settings ADD COLUMN editor_system_prompt       TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN complete_prompt            TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN rewrite_prompt             TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN expand_prompt              TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN summarize_prompt           TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN chat_system_prompt         TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN storyline_system_prompt    TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN storyline_complete_prompt  TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN storyline_rewrite_prompt   TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN storyline_expand_prompt    TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN storyline_summarize_prompt TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN mcp_endpoint TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE settings ADD COLUMN mcp_api_key  TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := db.Exec(stmt); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return err
		}
	}
	return nil
}
