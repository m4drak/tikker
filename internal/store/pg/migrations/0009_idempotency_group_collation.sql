-- SPDX-FileCopyrightText: 2026 The tikker Authors
-- SPDX-License-Identifier: GPL-3.0-or-later

-- Keep the checksum of migration 0004 valid for existing databases.
ALTER TABLE idempotency_keys ALTER COLUMN group_sizes TYPE TEXT COLLATE "C";
