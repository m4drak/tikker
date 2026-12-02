// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package pg

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// execer is the subset of *sql.DB and *sql.Tx the repositories use.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type queryHandle struct{ q execer }

func (h queryHandle) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return h.q.ExecContext(ctx, bind(query), args...)
}

func (h queryHandle) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return h.q.QueryContext(ctx, bind(query), args...)
}

func (h queryHandle) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return h.q.QueryRowContext(ctx, bind(query), args...)
}

// bind numbers the ? placeholders in composed statements. Static statements
// with reused arguments use $n directly. These forms are never mixed in one
// statement, and SQL fragments are internal constants (no literal ?).
func bind(query string) string {
	if !strings.Contains(query, "?") {
		return query
	}
	var sql strings.Builder
	sql.Grow(len(query))
	arg := 1
	for {
		before, after, ok := strings.Cut(query, "?")
		sql.WriteString(before)
		if !ok {
			return sql.String()
		}
		sql.WriteByte('$')
		sql.WriteString(strconv.Itoa(arg))
		arg++
		query = after
	}
}
