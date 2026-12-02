// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package pg

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/m4drak/tikker/internal/clock"
	"github.com/m4drak/tikker/internal/domain"
	"github.com/m4drak/tikker/internal/store"
	"github.com/m4drak/tikker/internal/store/storetest"
)

func TestContract(t *testing.T) {
	dsn := os.Getenv("TIKKER_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set TIKKER_TEST_PG_DSN to run the PostgreSQL contract suite")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid PostgreSQL test DSN")
	}
	admin := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = admin.Close() })

	newStore := func(t *testing.T) store.Store {
		t.Helper()
		schema := "tikker_test_" + strings.ToLower(rand.Text())
		identifier := pgx.Identifier{schema}.Sanitize()
		if _, err := admin.ExecContext(t.Context(), "CREATE SCHEMA "+identifier); err != nil {
			t.Fatalf("create test schema: %v", err)
		}
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
				t.Errorf("drop test schema: %v", err)
			}
		})

		testCfg := cfg.Copy()
		testCfg.RuntimeParams["search_path"] = schema
		s, err := open(t.Context(), testCfg, Options{Clock: clock.NewFake(storetest.T0)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	}
	storetest.Run(t, newStore)
	t.Run("ExpiredReplayDoesNotDelete", func(t *testing.T) {
		s := newStore(t)
		ctx := t.Context()
		msg := domain.Message{
			ID: "01JZZZZZZZZZZZZZZZZZZZZZZZ", Body: "a\x00b", Peer: "+48600000001",
			Encoding: domain.EncodingUCS2, Segments: 1, CreatedBy: domain.SystemActor,
			CreatedAt: storetest.T0,
		}
		key := store.Idempotency{Key: "test", RequestHash: "hash", Since: storetest.T0}
		if _, err := s.Messages().Enqueue(ctx, []domain.Message{msg}, key); err != nil {
			t.Fatal(err)
		}
		stale := key
		stale.Since = stale.Since.Add(time.Hour)
		if _, ok, err := s.Messages().Replay(ctx, msg.CreatedBy, stale); ok || err != nil {
			t.Fatalf("replay outside the window = %v, %v", ok, err)
		}
		replay, ok, err := s.Messages().Replay(ctx, msg.CreatedBy, key)
		if err != nil || !ok || len(replay.Messages) != 1 || replay.Messages[0].Body != msg.Body {
			t.Fatalf("expected the original message after an expired lookup, found %v, error %v", ok, err)
		}
	})
}
