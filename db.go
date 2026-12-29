package main

import (
	"database/sql"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

const (
	dbDir  = "db"
	schema = `
	CREATE TABLE IF NOT EXISTS photos (
		id INTEGER PRIMARY KEY,
		sha256 TEXT NOT NULL UNIQUE,
		path TEXT NOT NULL UNIQUE,
		size INTEGER NOT NULL,
		original_name TEXT NOT NULL,
		added_at INTEGER NOT NULL
	);
	CREATE TABLE IF NOT EXISTS uploads (
		id TEXT PRIMARY KEY,
		sha256 TEXT NOT NULL,
		size INTEGER NOT NULL CHECK (size > 0),
		saved INTEGER NOT NULL DEFAULT 0 CHECK (saved BETWEEN 0 AND size),
		original_name TEXT NOT NULL,
		updated_at INTEGER NOT NULL
	);
`
)

func openDB(dataDir string) (*sql.DB, error) {
	for _, name := range []string{dbDir, "partial", "incoming"} {
		if err := os.MkdirAll(filepath.Join(dataDir, name), 0o700); err != nil {
			return nil, err
		}
	}
	dsn := "file:" + filepath.Join(dataDir, "db", "photos.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
