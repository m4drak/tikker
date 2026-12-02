-- SPDX-FileCopyrightText: 2026 The tikker Authors
-- SPDX-License-Identifier: GPL-3.0-or-later

-- Initial schema. Conventions:
--   * all times are BIGINT unix milliseconds (UTC); 0 means "not set";
--   * IDs are 26-character ULIDs stored as TEXT; '' means "no reference";
--   * SMS bodies are BYTEA to preserve text containing a zero byte;
--   * booleans are BIGINT 0/1;
--   * tag lists are JSON arrays of strings (matched with jsonb_array_elements_text).

CREATE TABLE users (
    id            TEXT COLLATE "C"    NOT NULL PRIMARY KEY,
    username      TEXT COLLATE "C"    NOT NULL,
    password_hash TEXT COLLATE "C"    NOT NULL,
    role          TEXT COLLATE "C"    NOT NULL CHECK (role IN ('admin', 'operator', 'viewer')),
    disabled      BIGINT NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
    created_at    BIGINT NOT NULL
);

CREATE UNIQUE INDEX idx_users_username ON users (lower(username));

CREATE TABLE api_tokens (
    id           TEXT COLLATE "C"    NOT NULL PRIMARY KEY,
    user_id      TEXT COLLATE "C"    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         TEXT COLLATE "C"    NOT NULL,
    prefix       TEXT COLLATE "C"    NOT NULL UNIQUE,
    hash         BYTEA    NOT NULL,
    scopes       TEXT COLLATE "C"    NOT NULL DEFAULT '[]',
    expires_at   BIGINT NOT NULL DEFAULT 0,
    last_used_at BIGINT NOT NULL DEFAULT 0,
    created_at   BIGINT NOT NULL
);

CREATE INDEX idx_api_tokens_user ON api_tokens (user_id);

CREATE TABLE devices (
    id           TEXT COLLATE "C"    NOT NULL PRIMARY KEY,
    name         TEXT COLLATE "C"    NOT NULL UNIQUE,
    connector    TEXT COLLATE "C"    NOT NULL,
    base_url     TEXT COLLATE "C"    NOT NULL,
    username     TEXT COLLATE "C"    NOT NULL,
    password_enc BYTEA    NOT NULL,
    tls_mode     TEXT COLLATE "C"    NOT NULL,
    ca_pem       TEXT COLLATE "C"    NOT NULL DEFAULT '',
    fingerprint  TEXT COLLATE "C"    NOT NULL DEFAULT '',
    enabled      BIGINT NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    created_at   BIGINT NOT NULL
);

CREATE TABLE channels (
    id             TEXT COLLATE "C"    NOT NULL PRIMARY KEY,
    device_id      TEXT COLLATE "C"    NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    port           TEXT COLLATE "C"    NOT NULL,
    name           TEXT COLLATE "C"    NOT NULL,
    tags           TEXT COLLATE "C"    NOT NULL DEFAULT '[]',
    rate_per_min   BIGINT NOT NULL,
    max_segments   BIGINT NOT NULL,
    transliterate  BIGINT NOT NULL DEFAULT 0 CHECK (transliterate IN (0, 1)),
    enabled        BIGINT NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    state          TEXT COLLATE "C"    NOT NULL,
    state_reason   TEXT COLLATE "C"    NOT NULL DEFAULT '',
    last_health_at BIGINT NOT NULL DEFAULT 0,
    signal_rssi    BIGINT,
    signal_rsrp    BIGINT,
    signal_rsrq    BIGINT,
    signal_sinr    BIGINT,
    operator       TEXT COLLATE "C"    NOT NULL DEFAULT '',
    UNIQUE (device_id, port)
);

-- Outbound and inbound messages. channel_id and route_channel_id carry no
-- foreign key on purpose: messages keep the channel ID for history after the
-- channel is deleted.
CREATE TABLE messages (
    id                 TEXT COLLATE "C"    NOT NULL PRIMARY KEY,
    direction          TEXT COLLATE "C"    NOT NULL CHECK (direction IN ('out', 'in')),
    channel_id         TEXT COLLATE "C"    NOT NULL DEFAULT '',
    route_channel_id   TEXT COLLATE "C"    NOT NULL DEFAULT '',
    route_tags         TEXT COLLATE "C"    NOT NULL DEFAULT '[]',
    peer               TEXT COLLATE "C"    NOT NULL,
    body               BYTEA   NOT NULL DEFAULT '',
    encoding           TEXT COLLATE "C"    NOT NULL,
    segments           BIGINT NOT NULL DEFAULT 1,
    status             TEXT COLLATE "C"    NOT NULL
        CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'cancelled', 'received')),
    attempts           BIGINT NOT NULL DEFAULT 0,
    next_attempt_at    BIGINT NOT NULL DEFAULT 0,
    lease_until        BIGINT NOT NULL DEFAULT 0,
    last_error         TEXT COLLATE "C"    NOT NULL DEFAULT '',
    expires_at         BIGINT NOT NULL DEFAULT 0,
    possible_duplicate BIGINT NOT NULL DEFAULT 0 CHECK (possible_duplicate IN (0, 1)),
    idempotency_key    TEXT COLLATE "C"    NOT NULL DEFAULT '',
    client_ref         TEXT COLLATE "C"    NOT NULL DEFAULT '',
    created_by         TEXT COLLATE "C"    NOT NULL DEFAULT '',
    created_at         BIGINT NOT NULL,
    sent_at            BIGINT NOT NULL DEFAULT 0,
    received_at        BIGINT NOT NULL DEFAULT 0,
    -- NULL for outbound messages; UNIQUE ignores NULLs.
    dedup_hash         TEXT COLLATE "C"    UNIQUE
);

-- Queue: AcquireNext, NextDue, ExpireQueued and RecoverExpiredLeases.
CREATE INDEX idx_messages_queue   ON messages (status, next_attempt_at);
CREATE INDEX idx_messages_channel ON messages (channel_id);
CREATE INDEX idx_messages_peer    ON messages (peer, id);
CREATE INDEX idx_messages_created ON messages (created_at);

-- One record per Idempotency-Key request (SPEC §4.2); purged after 24 h.
CREATE TABLE idempotency_keys (
    created_by   TEXT COLLATE "C"    NOT NULL,
    key          TEXT COLLATE "C"    NOT NULL,
    request_hash TEXT COLLATE "C"    NOT NULL,
    message_ids  TEXT COLLATE "C"    NOT NULL,
    created_at   BIGINT NOT NULL,
    PRIMARY KEY (created_by, key)
);

CREATE INDEX idx_idempotency_created ON idempotency_keys (created_at);

CREATE TABLE audit_log (
    id     TEXT COLLATE "C"    NOT NULL PRIMARY KEY,
    actor  TEXT COLLATE "C"    NOT NULL,
    action TEXT COLLATE "C"    NOT NULL,
    target TEXT COLLATE "C"    NOT NULL DEFAULT '',
    meta   TEXT COLLATE "C"    NOT NULL DEFAULT '{}',
    at     BIGINT NOT NULL
);

CREATE INDEX idx_audit_at ON audit_log (at);
