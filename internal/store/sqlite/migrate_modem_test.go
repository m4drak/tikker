// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/m4drak/tikker/internal/clock"
)

func TestMigrationModemChannelColumn(t *testing.T) {
	s, err := Open(context.Background(), Options{Path: filepath.Join(t.TempDir(), "tikker.db"),
		Clock: clock.NewFake(time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC))})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	var typ string
	var notNull int
	if err := s.writeDB.QueryRow(`SELECT type, "notnull" FROM pragma_table_info('channels') WHERE name = 'modem_channel'`).
		Scan(&typ, &notNull); err != nil {
		t.Fatalf("modem_channel column: %v", err)
	}
	if typ != "INTEGER" || notNull != 0 {
		t.Fatalf("modem_channel = %s notnull=%d, want nullable INTEGER", typ, notNull)
	}
}
