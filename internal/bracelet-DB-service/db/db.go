package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DBInstance struct {
	Conn *pgxpool.Pool
}

type rowsWithCancel struct {
	pgx.Rows
	cancel context.CancelFunc
}

func (rows *rowsWithCancel) Close() {
	rows.Rows.Close()
	rows.cancel()
}

func New(DBUrl string) (DBInstance, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	db, err := pgxpool.New(ctx, DBUrl)
	if err != nil {
		fmt.Errorf("[Database Connectivity Error] Failed to create db connection pool : %v\n", err)
		return DBInstance{}, err
	}

	err = db.Ping(ctx)
	if err != nil {
		db.Close()
		fmt.Errorf("[Database Connectivity Error] Failed to connect to the db : %v\n", err)
		return DBInstance{}, err
	}

	instance := DBInstance{Conn: db}
	if err := instance.Migrate(); err != nil {
		db.Close()
		return DBInstance{}, fmt.Errorf("[Database Migration Error] %w", err)
	}

	return instance, nil
}

func (db *DBInstance) Migrate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	statements := []string{
		`CREATE TABLE IF NOT EXISTS "user" (
			id         TEXT PRIMARY KEY,
			created_at TIMESTAMPTZ DEFAULT NOW(),
			email      TEXT UNIQUE NOT NULL,
			username   TEXT UNIQUE NOT NULL,
			password   TEXT NOT NULL
		)`,
		`DO $$ BEGIN
			CREATE TYPE Status AS ENUM ('pending', 'running', 'passed', 'failed', 'cancelled');
		EXCEPTION WHEN duplicate_object THEN NULL;
		END $$`,
		`CREATE TABLE IF NOT EXISTS projects (
			id         TEXT PRIMARY KEY,
			created_at TIMESTAMPTZ DEFAULT NOW(),
			name       TEXT,
			repo_url   TEXT,
			user_id    TEXT REFERENCES "user"(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS jobs (
			id          TEXT PRIMARY KEY,
			created_at  TIMESTAMPTZ DEFAULT NOW(),
			finished_at TIMESTAMPTZ,
			status      Status DEFAULT 'pending',
			repo_url    TEXT,
			commit_sha  TEXT,
			project_id  TEXT REFERENCES projects(id) ON DELETE SET NULL
		)`,
		`CREATE TABLE IF NOT EXISTS job_logs (
			id         TEXT PRIMARY KEY,
			created_at TIMESTAMPTZ DEFAULT NOW(),
			log_data   TEXT,
			job_id     TEXT REFERENCES jobs(id) ON DELETE CASCADE
		)`,
	}

	for _, stmt := range statements {
		if _, err := db.Conn.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func (db *DBInstance) FetchRecords(query string, args ...any) (pgx.Rows, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)

	rows, err := db.Conn.Query(ctx, query, args...)
	if err != nil {
		cancel()
		fmt.Errorf("[Database Query Error] An error occurred while querying the DB : %v\n", err)
		return rows, err
	}
	return &rowsWithCancel{Rows: rows, cancel: cancel}, nil

}

func (db *DBInstance) ExecuteQuery(query string, args ...any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := db.Conn.Exec(ctx, query, args...)
	if err != nil {
		fmt.Errorf("[Database Query Error] An error occurred while executing the query : %v\n", err)
		return err
	}

	return nil
}
