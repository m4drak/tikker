// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package pg implements the tikker store on PostgreSQL using pgx.
package pg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/m4drak/tikker/internal/clock"
	"github.com/m4drak/tikker/internal/store"
)

const (
	DefaultHealthRefresh = 5 * time.Minute
	DefaultTouchInterval = time.Minute
)

// Options configures Open. DSN is a PostgreSQL connection string.
type Options struct {
	DSN           string
	Clock         clock.Clock
	HealthRefresh time.Duration
	TouchInterval time.Duration
}

// Store implements the persistence contract on PostgreSQL.
type Store struct {
	*handle
	db   *sql.DB
	clk  clock.Clock
	opts Options
}

var _ store.Store = (*Store)(nil)

// Open connects to PostgreSQL and applies the embedded migrations.
func Open(ctx context.Context, opts Options) (*Store, error) {
	if strings.TrimSpace(opts.DSN) == "" {
		return nil, errors.New("postgres: DSN is required")
	}
	cfg, err := pgx.ParseConfig(opts.DSN)
	if err != nil {
		return nil, errors.New("postgres: invalid DSN")
	}
	return open(ctx, cfg, opts)
}

func open(ctx context.Context, cfg *pgx.ConnConfig, opts Options) (*Store, error) {
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(8)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, errors.New("postgres: cannot connect; check the DSN and server availability")
	}
	if opts.Clock == nil {
		opts.Clock = clock.System()
	}
	if opts.HealthRefresh <= 0 {
		opts.HealthRefresh = DefaultHealthRefresh
	}
	if opts.TouchInterval <= 0 {
		opts.TouchInterval = DefaultTouchInterval
	}
	if err := migrate(ctx, db, opts.Clock); err != nil {
		_ = db.Close()
		return nil, err
	}
	opts.DSN = ""
	s := &Store{db: db, clk: opts.Clock, opts: opts}
	s.handle = &handle{s: s, r: queryHandle{db}}
	return s, nil
}

func (s *Store) Ping(ctx context.Context) error {
	if err := s.db.PingContext(ctx); err != nil {
		return errors.New("postgres: database ping failed")
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) WithTx(ctx context.Context, fn func(store.Repos) error) error {
	return runWriteTx(ctx, s.db, func(tx *sql.Tx) error {
		return fn(&handle{s: s, r: queryHandle{tx}, tx: tx})
	})
}

func (s *Store) writeTx(ctx context.Context, fn func(execer) error) error {
	return runWriteTx(ctx, s.db, func(tx *sql.Tx) error {
		return fn(queryHandle{tx})
	})
}

// Serialize tikker writers across connections and processes. Several
// invariants span rows or tables (for example deleting a channel with no
// active messages and keeping at least one enabled admin). Read Committed
// gives the statements after the lock a fresh snapshot of the prior writer.
func runWriteTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1953065835, hashtext(current_schema()::text))`); err != nil {
		return fmt.Errorf("postgres: lock writer: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("postgres: commit: %w", err)
	}
	return nil
}
