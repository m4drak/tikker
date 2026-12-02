// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/m4drak/tikker/internal/config"
	"github.com/m4drak/tikker/internal/store"
)

func TestOpenStoreRejectsUnknownDriver(t *testing.T) {
	st, err := openStore(t.Context(), config.Config{DBDriver: "unknown"}, nil, false)
	if st != nil || err == nil || !strings.Contains(err.Error(), "unsupported database driver") {
		t.Fatalf("openStore: got %v, %v", st, err)
	}
}

type retentionStore struct {
	store.Store
	messages *retentionRecorder
}

func (s retentionStore) Messages() store.MessageRepo { return s.messages }

type retentionRecorder struct {
	store.MessageRepo
	bodyCutoff, keyCutoff time.Time
	bodyErr, keyErr       error
}

func (r *retentionRecorder) PurgeBodies(_ context.Context, cutoff time.Time) (int, error) {
	r.bodyCutoff = cutoff
	return 2, r.bodyErr
}

func (r *retentionRecorder) PurgeIdempotency(_ context.Context, cutoff time.Time) (int, error) {
	r.keyCutoff = cutoff
	return 3, r.keyErr
}

func TestRetainMessages(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	const bodyTTL = 48 * time.Hour
	failure := errors.New("purge failed")
	tests := []struct {
		name                 string
		retention            time.Duration
		bodyErr, keyErr      error
		wantBodies, wantKeys int
		wantErr              error
	}{
		{"both", bodyTTL, nil, nil, 2, 3, nil},
		{"bodies disabled", 0, nil, nil, 0, 3, nil},
		{"body failure", bodyTTL, failure, nil, 2, 0, failure},
		{"idempotency failure", bodyTTL, nil, failure, 2, 3, failure},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &retentionRecorder{bodyErr: tt.bodyErr, keyErr: tt.keyErr}
			a := App{cfg: config.Config{Retention: tt.retention}, store: retentionStore{messages: rec}}
			bodies, keys, err := a.retainMessages(t.Context(), now)
			if bodies != tt.wantBodies || keys != tt.wantKeys || !errors.Is(err, tt.wantErr) {
				t.Fatalf("retainMessages = %d, %d, %v, want %d, %d, %v", bodies, keys, err, tt.wantBodies, tt.wantKeys, tt.wantErr)
			}
			var wantBody, wantKey time.Time
			if tt.retention > 0 {
				wantBody = now.Add(-tt.retention)
			}
			if tt.bodyErr == nil {
				wantKey = now.Add(-24 * time.Hour)
			}
			if !rec.bodyCutoff.Equal(wantBody) || !rec.keyCutoff.Equal(wantKey) {
				t.Fatalf("cutoffs = %v, %v, want %v, %v", rec.bodyCutoff, rec.keyCutoff, wantBody, wantKey)
			}
		})
	}
}
