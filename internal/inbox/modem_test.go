// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package inbox

import (
	"context"
	"sync"
	"testing"

	"github.com/m4drak/tikker/internal/connector"
)

// refRecorder wraps a connector and records the ChannelRef of every
// FetchInbox call.
type refRecorder struct {
	connector.Connector
	mu   sync.Mutex
	refs []connector.ChannelRef
}

func (r *refRecorder) FetchInbox(ctx context.Context, ch connector.ChannelRef) ([]connector.InboundSMS, error) {
	r.mu.Lock()
	r.refs = append(r.refs, ch)
	r.mu.Unlock()
	return r.Connector.FetchInbox(ctx, ch)
}

func (r *refRecorder) got() []connector.ChannelRef {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]connector.ChannelRef(nil), r.refs...)
}

func TestPollPassesModemChannel(t *testing.T) {
	two := 2
	tests := []struct {
		name  string
		modem *int
		want  *int
	}{
		{name: "device default", modem: nil, want: nil},
		{name: "serial channel 2", modem: &two, want: &two},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var rec *refRecorder
			e := newEnv(t, func(cfg *Config) {
				cfg.Channel.ModemChannel = tt.modem
				rec = &refRecorder{Connector: cfg.Conn}
				cfg.Conn = rec
			})
			e.poll()

			refs := rec.got()
			if len(refs) == 0 {
				t.Fatal("FetchInbox was not called")
			}
			got := refs[0]
			if got.Port != "lte1" || got.ChannelID != e.ch.ID {
				t.Fatalf("ref = %+v, want port lte1 and channel %s", got, e.ch.ID)
			}
			switch {
			case tt.want == nil && got.ModemChannel != nil:
				t.Fatalf("ModemChannel = %d, want nil", *got.ModemChannel)
			case tt.want != nil && (got.ModemChannel == nil || *got.ModemChannel != *tt.want):
				t.Fatalf("ModemChannel = %v, want %d", got.ModemChannel, *tt.want)
			}
		})
	}
}
