-- SPDX-FileCopyrightText: 2026 The tikker Authors
-- SPDX-License-Identifier: GPL-3.0-or-later

-- E-mail notifications of inbound SMS (PLAN §5 #5, ADR 0004): a durable
-- queue like webhook_deliveries. A row references the message and holds no
-- copy of its text. Conventions as in 0001_init.sql.

CREATE TABLE mail_outbox (
    id              TEXT COLLATE "C"    NOT NULL PRIMARY KEY,
    message_id      TEXT COLLATE "C"    NOT NULL,
    status          TEXT COLLATE "C"    NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'failed')),
    attempts        BIGINT NOT NULL DEFAULT 0,
    next_attempt_at BIGINT NOT NULL,
    lease_until     BIGINT NOT NULL DEFAULT 0,
    last_error      TEXT COLLATE "C"    NOT NULL DEFAULT '',
    created_at      BIGINT NOT NULL,
    updated_at      BIGINT NOT NULL,
    sent_at         BIGINT NOT NULL DEFAULT 0
);

-- Acquire and NextDue scan pending rows only.
CREATE INDEX idx_mail_outbox_due ON mail_outbox (next_attempt_at, id) WHERE status = 'pending';
