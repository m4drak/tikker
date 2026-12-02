// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package pg

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/m4drak/tikker/internal/domain"
	"github.com/m4drak/tikker/internal/store"
)

// A handle routes operations to the pool or to the caller's transaction.
type handle struct {
	s  *Store
	r  execer
	tx *sql.Tx
}

var _ store.Repos = (*handle)(nil)

// Messages implements [store.Repos].
func (h *handle) Messages() store.MessageRepo { return &messageRepo{h} }

// Devices implements [store.Repos].
func (h *handle) Devices() store.DeviceRepo { return &deviceRepo{h} }

// Channels implements [store.Repos].
func (h *handle) Channels() store.ChannelRepo { return &channelRepo{h} }

// Users implements [store.Repos].
func (h *handle) Users() store.UserRepo { return &userRepo{h} }

// Tokens implements [store.Repos].
func (h *handle) Tokens() store.TokenRepo { return &tokenRepo{h} }

// Audit implements [store.Repos].
func (h *handle) Audit() store.AuditRepo { return &auditRepo{h} }

// write runs a repository operation atomically. A savepoint preserves the
// outer transaction if the caller handles an error and continues.
func (h *handle) write(ctx context.Context, fn func(q execer) error) error {
	if h.tx == nil {
		return h.s.writeTx(ctx, fn)
	}
	if _, err := h.tx.ExecContext(ctx, "SAVEPOINT tikker_repo"); err != nil {
		return fmt.Errorf("postgres: savepoint: %w", err)
	}
	if err := fn(h.r); err != nil {
		if _, rollbackErr := h.tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT tikker_repo"); rollbackErr != nil {
			return errors.Join(err, rollbackErr)
		}
		_, releaseErr := h.tx.ExecContext(ctx, "RELEASE SAVEPOINT tikker_repo")
		return errors.Join(err, releaseErr)
	}
	if _, err := h.tx.ExecContext(ctx, "RELEASE SAVEPOINT tikker_repo"); err != nil {
		return fmt.Errorf("postgres: release savepoint: %w", err)
	}
	return nil
}

// readSnapshot keeps a replay's key and message lookups on one snapshot.
func (h *handle) readSnapshot(ctx context.Context, fn func(q execer) error) error {
	if h.tx != nil {
		return fn(h.r)
	}
	tx, err := h.s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fmt.Errorf("postgres: begin snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	return fn(queryHandle{tx})
}

// ---------------------------------------------------------------------------
// Value conversion

// toMS converts t to unix milliseconds; the zero time is 0.
func toMS(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// fromMS is the inverse of toMS.
func fromMS(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

// trunc rounds t to what the database stores.
func trunc(t time.Time) time.Time { return fromMS(toMS(t)) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func marshalJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil { // only strings and string maps are marshalled
		panic(fmt.Sprintf("postgres: marshal: %v", err))
	}
	return string(b)
}

// tagsJSON encodes a tag list; nil becomes "[]".
func tagsJSON(tags []string) string {
	if len(tags) == 0 {
		return "[]"
	}
	return marshalJSON(tags)
}

func parseTags(s string) ([]string, error) {
	var tags []string
	if err := json.Unmarshal([]byte(s), &tags); err != nil {
		return nil, fmt.Errorf("postgres: corrupt tags %q: %w", s, err)
	}
	if len(tags) == 0 {
		return nil, nil
	}
	return tags, nil
}

func parseActor(s string) (domain.Actor, error) {
	a, err := domain.ParseActor(s)
	if err != nil {
		return domain.Actor{}, fmt.Errorf("postgres: corrupt actor %q: %w", s, err)
	}
	return a, nil
}

// nullInt maps a nullable signal column to *int.
func nullInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func intArg(p *int) any {
	if p == nil {
		return nil
	}
	return int64(*p)
}

// nonNullBytes encodes an absent slice as an empty BYTEA value.
func nonNullBytes(b []byte) []byte {
	if b == nil {
		return []byte{}
	}
	return b
}

// mapErr translates PostgreSQL constraint violations to domain errors.
func mapErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return fmt.Errorf("%w: %w", domain.ErrConflict, err)
		case "23503":
			return fmt.Errorf("%w: %w", domain.ErrNotFound, err)
		}
	}
	return err
}

// notFound wraps domain.ErrNotFound for entity kind and id.
func notFound(kind string, id any) error {
	return fmt.Errorf("%w: %s %v", domain.ErrNotFound, kind, id)
}

// rowsAffected returns the number of rows a statement changed.
func rowsAffected(res sql.Result) (int64, error) {
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("postgres: rows affected: %w", err)
	}
	return n, nil
}

// placeholders returns "?,?,?" for n values.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// pageCursor validates a page cursor, which is the ID of the last item of the
// previous page.
func pageCursor(c string) (string, error) {
	if c == "" {
		return "", nil
	}
	if _, err := domain.ParseID(c); err != nil {
		return "", fmt.Errorf("invalid page cursor: %w", err)
	}
	return c, nil
}

// paginate trims rows (fetched with limit+1) into a page and sets NextCursor
// to the ID of the last returned item when more rows exist.
func paginate[T any](items []T, limit int, id func(T) domain.ID) store.Page[T] {
	if len(items) > limit {
		items = items[:limit]
		return store.Page[T]{Items: items, NextCursor: string(id(items[limit-1]))}
	}
	return store.Page[T]{Items: items}
}
