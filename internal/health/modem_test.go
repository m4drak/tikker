// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package health

import (
	"testing"

	"github.com/m4drak/tikker/internal/connector"
	"github.com/m4drak/tikker/internal/domain"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		name   string
		h      connector.ChannelHealth
		kind   obsKind
		reason string
	}{
		{
			name: "registered",
			h:    goodHealth(),
			kind: obsGood,
		},
		{
			name: "running with unknown registration is good (serial modem)",
			h:    connector.ChannelHealth{Running: true, RegistrationUnknown: true},
			kind: obsGood,
		},
		{
			name:   "not running with unknown registration",
			h:      connector.ChannelHealth{Running: false, RegistrationUnknown: true},
			kind:   obsBad,
			reason: reasonNotRunning,
		},
		{
			name:   "no sim wins over unknown registration",
			h:      connector.ChannelHealth{Running: true, RegistrationUnknown: true, Registration: "no-sim"},
			kind:   obsBad,
			reason: reasonNoSIM,
		},
		{
			name:   "running but not registered",
			h:      badHealth("searching"),
			kind:   obsBad,
			reason: reasonNotRegistered + " (searching)",
		},
		{
			name:   "not running",
			h:      connector.ChannelHealth{Running: false, Registered: true, Registration: "home"},
			kind:   obsBad,
			reason: reasonNotRunning,
		},
		{
			name:   "no sim",
			h:      connector.ChannelHealth{Running: true, Registration: "no-sim"},
			kind:   obsBad,
			reason: reasonNoSIM,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := classify(tt.h)
			if o.kind != tt.kind {
				t.Fatalf("kind = %v, want %v", o.kind, tt.kind)
			}
			if o.reason != tt.reason {
				t.Fatalf("reason = %q, want %q", o.reason, tt.reason)
			}
		})
	}
}

func TestCheckPassesModemChannel(t *testing.T) {
	tests := []struct {
		name  string
		modem *int
		want  *int
	}{
		{name: "device default", modem: nil, want: nil},
		{name: "serial channel", modem: ip(2), want: ip(2)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, envConfig{})
			conn := newStub(nil)
			c := e.channel("dev", "usb2", domain.ChannelOK, func(c *domain.Channel) { c.ModemChannel = tt.modem })
			e.hc.SetChannels([]ChannelSpec{spec(c, conn)})
			e.check(c.ID)

			refs := conn.gotRefs()
			if len(refs) != 1 {
				t.Fatalf("Health calls = %d, want 1", len(refs))
			}
			got := refs[0]
			if got.Port != "usb2" || got.ChannelID != c.ID {
				t.Fatalf("ref = %+v, want port usb2 and channel %s", got, c.ID)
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
