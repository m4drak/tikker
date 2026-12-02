// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package storetest

import (
	"fmt"
	"testing"

	"github.com/m4drak/tikker/internal/domain"
)

func testChannelModemChannel(t *testing.T, f Factory) {
	e := newEnv(t, f)
	d := e.device("d")
	zero, fifteen := 0, 15
	tests := []struct {
		name string
		mc   *int
	}{{"nil", nil}, {"zero", &zero}, {"fifteen", &fifteen}}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := domain.Channel{
				ID: e.id(), DeviceID: d.ID, Port: fmt.Sprintf("usb%d", i), ModemChannel: tc.mc, Name: "n",
				RatePerMin: 6, MaxSegments: 3, Enabled: true, State: domain.ChannelOK,
			}
			e.ok(e.s.Channels().Create(e.ctx, c))
			got, err := e.s.Channels().Get(e.ctx, c.ID)
			e.ok(err)
			if (got.ModemChannel == nil) != (tc.mc == nil) || (tc.mc != nil && *got.ModemChannel != *tc.mc) {
				t.Fatalf("created ModemChannel = %v, want %v", got.ModemChannel, tc.mc)
			}
			seven := 7
			got.ModemChannel = &seven
			e.ok(e.s.Channels().Update(e.ctx, got))
			got, err = e.s.Channels().Get(e.ctx, c.ID)
			e.ok(err)
			if got.ModemChannel == nil || *got.ModemChannel != 7 {
				t.Fatalf("updated ModemChannel = %v, want 7", got.ModemChannel)
			}
			got.ModemChannel = nil
			e.ok(e.s.Channels().Update(e.ctx, got))
			got, err = e.s.Channels().Get(e.ctx, c.ID)
			e.ok(err)
			if got.ModemChannel != nil {
				t.Fatalf("cleared ModemChannel = %v, want nil", *got.ModemChannel)
			}
		})
	}
	// The database rejects values outside 0..15.
	for _, v := range []int{-1, 16} {
		bad := v
		err := e.s.Channels().Create(e.ctx, domain.Channel{
			ID: e.id(), DeviceID: d.ID, Port: fmt.Sprintf("bad%d", v), ModemChannel: &bad, Name: "n",
			RatePerMin: 6, MaxSegments: 3, Enabled: true, State: domain.ChannelOK,
		})
		if err == nil {
			t.Errorf("ModemChannel %d accepted", v)
		}
	}
}
