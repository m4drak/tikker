// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import "testing"

func TestParseSerial(t *testing.T) {
	tests := []struct {
		spec    string
		want    int
		ppp     bool
		wantErr bool
	}{
		{"", 0, false, false},
		{"usb2:3", 1, false, false},
		{"usb2:3:0:1, usb3:2", 2, true, false},
		{"usb2", 0, false, true},
		{"usb2:x", 0, false, true},
		{"usb2:3:0", 0, false, true},
		{":3", 0, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			got, err := parseSerial(tt.spec)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
			if len(got) != tt.want {
				t.Fatalf("len = %d, want %d", len(got), tt.want)
			}
			if tt.ppp && (got[0].PPP == nil || got[0].PPP.DataChannel != 0 || got[0].PPP.InfoChannel != 1) {
				t.Errorf("ppp = %+v", got[0].PPP)
			}
		})
	}
}
