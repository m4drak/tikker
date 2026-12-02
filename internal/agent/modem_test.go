// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/m4drak/tikker/internal/agent/fakeagent"
	"github.com/m4drak/tikker/internal/domain"
)

// The agent connector has no serial modem channels: every operation rejects
// a ChannelRef with ModemChannel set, before touching the agent.
func TestModemChannelRejected(t *testing.T) {
	two := 2
	ch := lte1
	ch.ModemChannel = &two

	tests := []struct {
		name string
		call func(e *env) error
	}{
		{"send", func(e *env) error {
			_, err := e.conn.Send(context.Background(), ch, msgOf(id1, "x"))
			return err
		}},
		{"fetch inbox", func(e *env) error {
			_, err := e.conn.FetchInbox(context.Background(), ch)
			return err
		}},
		{"delete inbox", func(e *env) error {
			return e.conn.DeleteInbox(context.Background(), ch, []string{"r1"})
		}},
		{"health", func(e *env) error {
			_, err := e.conn.Health(context.Background(), ch)
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, Options{}, fakeagent.Options{})
			err := tt.call(e)
			wantKind(t, err, domain.KindPermanent, false, ErrModemChannelUnsupported)
			if !errors.Is(err, ErrModemChannelUnsupported) {
				t.Fatalf("err = %v, want ErrModemChannelUnsupported", err)
			}
			if n := e.conn.s.snapshot().pendingCommands; n != 0 {
				t.Fatalf("pending commands = %d, want 0", n)
			}
		})
	}
}
