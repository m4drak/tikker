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
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/m4drak/tikker/internal/clock"
	"github.com/m4drak/tikker/internal/store"
)

const (
	// DefaultHealthRefresh bounds how often unchanged channel health is written.
	DefaultHealthRefresh = 5 * time.Minute
	// DefaultTouchInterval bounds how often a token last-used time is written.
	DefaultTouchInterval = time.Minute
)

// Options configures Open. DSN is a PostgreSQL connection string.
type Options struct {
	DSN string
	// VerifySchemaOnly requires an up-to-date schema without applying migrations.
	VerifySchemaOnly bool
	Clock            clock.Clock
	HealthRefresh    time.Duration
	TouchInterval    time.Duration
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
		return nil, connectionError("invalid DSN", err)
	}
	return open(ctx, cfg, opts)
}

func open(ctx context.Context, cfg *pgx.ConnConfig, opts Options) (*Store, error) {
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(8)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, connectionError("connect", err)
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
	if err := migrate(ctx, db, opts.Clock, opts.VerifySchemaOnly); err != nil {
		_ = db.Close()
		return nil, err
	}
	opts.DSN = ""
	s := &Store{db: db, clk: opts.Clock, opts: opts}
	s.handle = &handle{s: s, r: queryHandle{db}}
	return s, nil
}

// Ping checks whether the database is reachable.
func (s *Store) Ping(ctx context.Context) error {
	if err := s.db.PingContext(ctx); err != nil {
		return connectionError("ping", err)
	}
	return nil
}

// Close releases the database connection pool.
func (s *Store) Close() error { return s.db.Close() }

// WithTx implements [store.Store].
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

func runWriteTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("postgres: commit: %w", err)
	}
	return nil
}

// safeConnectionCause preserves the driver error chain without rendering
// connection strings, user-controlled settings or server-provided messages.
type safeConnectionCause struct {
	err error
}

func (e safeConnectionCause) Error() string {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(e.err, context.Canceled):
		return context.Canceled.Error()
	case errors.Is(e.err, context.DeadlineExceeded):
		return context.DeadlineExceeded.Error()
	case errors.Is(e.err, syscall.ECONNREFUSED):
		return syscall.ECONNREFUSED.Error()
	case errors.As(e.err, &pgErr) && len(pgErr.Code) == 5 && strings.Trim(pgErr.Code, "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ") == "":
		return "SQLSTATE " + pgErr.Code
	default:
		return "check database connection settings and server availability"
	}
}

func (e safeConnectionCause) Unwrap() error { return e.err }

func connectionError(op string, err error) error {
	return fmt.Errorf("postgres: %s: %w", op, safeConnectionCause{err: err})
}
