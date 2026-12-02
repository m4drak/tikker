// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package api

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/m4drak/tikker/internal/connector"
)

func TestChannelModemChannel(t *testing.T) {
	e := newEnv(t)
	dev := e.addDevice("hex")

	tests := []struct {
		name  string
		extra map[string]any
		want  any
		code  int
	}{
		{"omitted", nil, nil, http.StatusCreated},
		{"null", map[string]any{"modem_channel": nil}, nil, http.StatusCreated},
		{"zero", map[string]any{"modem_channel": 0}, float64(0), http.StatusCreated},
		{"fifteen", map[string]any{"modem_channel": 15}, float64(15), http.StatusCreated},
		{"sixteen", map[string]any{"modem_channel": 16}, nil, http.StatusUnprocessableEntity},
		{"negative", map[string]any{"modem_channel": -1}, nil, http.StatusUnprocessableEntity},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"device_id": dev, "port": "usb" + string(rune('0'+i))}
			for k, v := range tc.extra {
				body[k] = v
			}
			res := e.req(http.MethodPost, channelsPath, e.adminTok, body)
			if res.Status != tc.code {
				t.Fatal(res)
			}
			if tc.code != http.StatusCreated {
				if codes := problemCodes(res.problem(422, problemValidation)); !reflect.DeepEqual(codes, []string{"/modem_channel:out_of_range"}) {
					t.Errorf("codes = %v", codes)
				}
				return
			}
			c := res.obj()
			if c["modem_channel"] != tc.want {
				t.Errorf("created modem_channel = %#v, want %#v", c["modem_channel"], tc.want)
			}
			if got := e.get(channelsPath+"/"+c["id"].(string), e.readTok).obj(); got["modem_channel"] != tc.want {
				t.Errorf("get modem_channel = %#v, want %#v", got["modem_channel"], tc.want)
			}
		})
	}
}

func TestChannelModemChannelPatch(t *testing.T) {
	e := newEnv(t)
	dev := e.addDevice("hex")
	id := e.addChannel(dev, "usb2", map[string]any{"modem_channel": 3})
	path := channelsPath + "/" + id

	patch := func(v any) *result {
		return e.req(http.MethodPatch, path, e.adminTok, map[string]any{"modem_channel": v})
	}
	if res := patch(7); res.Status != 200 || res.obj()["modem_channel"] != float64(7) {
		t.Fatal(res)
	}
	if got := e.get(path, e.readTok).obj(); got["modem_channel"] != float64(7) {
		t.Errorf("after set = %v", got["modem_channel"])
	}
	// Other members leave it alone.
	if res := e.req(http.MethodPatch, path, e.adminTok, map[string]any{"name": "x"}); res.Status != 200 || res.obj()["modem_channel"] != float64(7) {
		t.Fatal(res)
	}
	// null clears it.
	if res := patch(nil); res.Status != 200 || res.obj()["modem_channel"] != nil {
		t.Fatal(res)
	}
	if got := e.get(path, e.readTok).obj(); got["modem_channel"] != nil {
		t.Errorf("after clear = %v", got["modem_channel"])
	}
	// Clearing again is not an error.
	if res := patch(nil); res.Status != 200 {
		t.Fatal(res)
	}
	for _, v := range []int{16, -1} {
		res := patch(v)
		if codes := problemCodes(res.problem(422, problemValidation)); !reflect.DeepEqual(codes, []string{"/modem_channel:out_of_range"}) {
			t.Errorf("%d: codes = %v", v, codes)
		}
	}
	// null stays forbidden for the other members.
	e.req(http.MethodPatch, path, e.adminTok, map[string]any{"name": nil}).problem(422, problemValidation)
}

// serialProbe is a connector whose probe finds a USB modem.
type serialProbe struct {
	connector.Connector
}

func (serialProbe) Close() error { return nil }

func (serialProbe) Capabilities() connector.Capabilities { return connector.Capabilities{} }

func (serialProbe) Probe(context.Context) (connector.DeviceProbe, error) {
	one, two, zero := 1, 2, 0
	four := 4
	return connector.DeviceProbe{
		RouterOSVersion: "7.16", BoardName: "hEX",
		Ports: []connector.PortInfo{
			{Port: "lte1", Health: connector.ChannelHealth{Running: true}},
			{Port: "usb2", Kind: connector.PortSerial, Health: connector.ChannelHealth{Running: true}, Serial: &connector.SerialPortInfo{
				Channels: &four, UsedBy: "PPP <ppp-out1>", PPPClient: "ppp-out1", DataChannel: &zero, InfoChannel: &one,
				SMSChannel: &two, SuggestedChannel: &two,
			}},
			{Port: "usb3", Kind: connector.PortSerial},
		},
	}, nil
}

func TestDeviceTestSerialPorts(t *testing.T) {
	e := newEnv(t)
	dev := e.addDevice("hex")
	ch := e.addChannel(dev, "usb2", map[string]any{"modem_channel": 2})
	e.api.conns = factoryFunc(func(context.Context, connector.DeviceConfig) (connector.Connector, error) {
		return serialProbe{}, nil
	})
	e.rebuildAdmin(nil)

	res := e.req(http.MethodPost, devicesPath+"/"+dev+"/test", e.adminTok, nil)
	if res.Status != 200 {
		t.Fatal(res)
	}
	m := res.obj()
	if lte := m["lte_ports"].([]any); len(lte) != 1 || lte[0].(map[string]any)["port"] != "lte1" {
		t.Errorf("lte_ports = %v", lte)
	}
	sp := m["serial_ports"].([]any)
	if len(sp) != 2 {
		t.Fatalf("serial_ports = %v", sp)
	}
	want := map[string]any{
		"port": "usb2", "running": true, "channels": float64(4), "used_by": "PPP <ppp-out1>",
		"ppp_client":   map[string]any{"name": "ppp-out1", "disabled": false},
		"data_channel": float64(0), "info_channel": float64(1), "sms_channel": float64(2),
		"suggested_channel": float64(2), "channel_id": ch,
	}
	if !reflect.DeepEqual(sp[0], want) {
		t.Errorf("serial_ports[0] = %#v, want %#v", sp[0], want)
	}
	bare := map[string]any{
		"port": "usb3", "running": false, "channels": nil, "used_by": nil, "ppp_client": nil,
		"data_channel": nil, "info_channel": nil, "sms_channel": nil, "suggested_channel": nil, "channel_id": nil,
	}
	if !reflect.DeepEqual(sp[1], bare) {
		t.Errorf("serial_ports[1] = %#v, want %#v", sp[1], bare)
	}
}
