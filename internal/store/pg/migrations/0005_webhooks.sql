-- SPDX-FileCopyrightText: 2026 The tikker Authors
-- SPDX-License-Identifier: GPL-3.0-or-later

-- Webhooks (PLAN §5 #2): subscriptions and a durable delivery queue.
-- Conventions as in 0001_init.sql.

CREATE TABLE webhooks (
    id         TEXT COLLATE "C"    NOT NULL PRIMARY KEY,
    name       TEXT COLLATE "C"    NOT NULL,
    url        TEXT COLLATE "C"    NOT NULL,
    secret_enc BYTEA    NOT NULL,
    events     TEXT COLLATE "C"    NOT NULL DEFAULT '[]', -- JSON array of event names
    enabled    BIGINT NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    -- Bumped when the destination changes or the webhook is disabled: queued
    -- deliveries of an older version are cancelled, never sent elsewhere.
    version    BIGINT NOT NULL DEFAULT 1,
    created_at BIGINT NOT NULL
);

CREATE UNIQUE INDEX idx_webhooks_name ON webhooks (lower(name));

CREATE TABLE webhook_deliveries (
    id              TEXT COLLATE "C"    NOT NULL PRIMARY KEY,
    webhook_id      TEXT COLLATE "C"    NOT NULL REFERENCES webhooks (id) ON DELETE CASCADE,
    event           TEXT COLLATE "C"    NOT NULL,
    payload         BYTEA    NOT NULL, -- emptied once the delivery is terminal
    webhook_version BIGINT NOT NULL DEFAULT 1,
    status          TEXT COLLATE "C"    NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'failed')),
    attempts        BIGINT NOT NULL DEFAULT 0,
    next_attempt_at BIGINT NOT NULL,
    lease_until     BIGINT NOT NULL DEFAULT 0,
    last_error      TEXT COLLATE "C"    NOT NULL DEFAULT '',
    last_http_code  BIGINT NOT NULL DEFAULT 0,
    created_at      BIGINT NOT NULL,
    updated_at      BIGINT NOT NULL,
    delivered_at    BIGINT NOT NULL DEFAULT 0
);

-- Acquire and NextDeliveryDue scan pending rows only.
CREATE INDEX idx_webhook_deliveries_due ON webhook_deliveries (next_attempt_at, id) WHERE status = 'pending';
CREATE INDEX idx_webhook_deliveries_hook ON webhook_deliveries (webhook_id, id);
