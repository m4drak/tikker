// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package pg

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/m4drak/tikker/internal/domain"
)

func TestOpenRejectsInvalidDSN(t *testing.T) {
	tests := []struct{ name, dsn, want string }{
		{"empty", "", "DSN is required"},
		{"blank", "  ", "DSN is required"},
		{"invalid", "host=127.0.0.1 password=secret-marker sslmode=invalid", "invalid DSN"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Open(t.Context(), Options{DSN: tt.dsn})
			if s != nil || err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "secret-marker") {
				t.Fatal("expected a redacted DSN validation error")
			}
		})
	}
}

func TestConnectionError(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"cancelled", context.Canceled},
		{"deadline", context.DeadlineExceeded},
		{"authentication", &pgconn.PgError{Code: "28P01", Message: "secret-marker"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := connectionError("connect", tt.err)
			if !errors.Is(err, tt.err) || strings.Contains(err.Error(), "secret-marker") {
				t.Fatal("expected a redacted error preserving its cause")
			}
		})
	}
}

func TestLoadMigrations(t *testing.T) {
	const sqlWithQuestionMarks = "-- comment?\nSELECT '{}'::jsonb ? 'key', '?';"
	tests := []struct {
		name    string
		files   fstest.MapFS
		wantErr string
	}{
		{"valid", fstest.MapFS{
			"m/0002_second.sql": {Data: []byte("SELECT 2;")},
			"m/0001_first.sql":  {Data: []byte(sqlWithQuestionMarks)},
		}, ""},
		{"missing directory", nil, "read migrations"},
		{"bad name", fstest.MapFS{"m/1_first.sql": {}}, "does not match"},
		{"gap", fstest.MapFS{"m/0002_second.sql": {}}, "without gaps"},
		{"duplicate", fstest.MapFS{"m/0001_first.sql": {}, "m/0001_second.sql": {}}, "without gaps"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ms, err := loadMigrations(tt.files, "m")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("loadMigrations: got %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || len(ms) != 2 || ms[0].version != 1 || ms[1].version != 2 ||
				ms[0].sql != sqlWithQuestionMarks || len(ms[0].checksum) != 64 {
				t.Fatalf("loadMigrations: got %+v, %v", ms, err)
			}
		})
	}
}

func TestMapErr(t *testing.T) {
	tests := []struct {
		code string
		want error
	}{
		{"23505", domain.ErrConflict},
		{"23503", domain.ErrNotFound},
		{"23502", nil},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			cause := &pgconn.PgError{Code: tt.code}
			err := mapErr(cause)
			if !errors.Is(err, cause) || (tt.want != nil && !errors.Is(err, tt.want)) ||
				(tt.want == nil && err != cause) {
				t.Fatalf("mapErr(%s) = %v, want original cause and %v", tt.code, err, tt.want)
			}
		})
	}
}
