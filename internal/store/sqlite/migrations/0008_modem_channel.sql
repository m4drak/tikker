-- SPDX-FileCopyrightText: 2026 The tikker Authors
-- SPDX-License-Identifier: GPL-3.0-or-later

-- Serial channel (tty) of a USB modem used for SMS (ADR 0005). NULL means
-- the device default (/tool sms channel); always NULL for LTE interfaces.
-- Conventions as in 0001_init.sql.

ALTER TABLE channels ADD COLUMN modem_channel INTEGER CHECK (modem_channel IS NULL OR (modem_channel BETWEEN 0 AND 15));
