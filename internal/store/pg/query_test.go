// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package pg

import "testing"

func TestBind(t *testing.T) {
	tests := []struct{ name, input, want string }{
		{"unparameterized", "SELECT 1", "SELECT 1"},
		{"numbered", "SELECT $2, $1, $2", "SELECT $2, $1, $2"},
		{"composed", "WHERE id IN (?,?,?) AND at < ?", "WHERE id IN ($1,$2,$3) AND at < $4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := bind(tt.input); got != tt.want {
				t.Errorf("bind(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
