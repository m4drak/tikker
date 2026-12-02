// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"log/slog"
	"time"
)

const idempotencyRetention = 24 * time.Hour

func (a *App) runRetention(ctx context.Context) {
	for {
		now := a.clk.Now()
		bodies, keys, err := a.retainMessages(ctx, now)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			a.log.Error("retention failed", slog.Any("error", err))
		case bodies > 0 || keys > 0:
			a.log.Info("retention", "bodies_purged", bodies, "idempotency_purged", keys)
		}
		select {
		case <-ctx.Done():
			return
		case <-a.clk.After(RetentionInterval):
		}
	}
}

func (a *App) retainMessages(ctx context.Context, now time.Time) (bodies, keys int, err error) {
	messages := a.store.Messages()
	if a.cfg.Retention > 0 {
		bodies, err = messages.PurgeBodies(ctx, now.Add(-a.cfg.Retention))
		if err != nil {
			return bodies, 0, err
		}
	}
	keys, err = messages.PurgeIdempotency(ctx, now.Add(-idempotencyRetention))
	return bodies, keys, err
}
