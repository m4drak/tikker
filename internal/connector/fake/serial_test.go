// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package fake

import (
	"encoding/json"
	"testing"
	"time"
)

func serialRig(t *testing.T) *rig {
	t.Helper()
	return newControlRig(t, Options{Serial: []SerialState{
		SerialState{Name: "usb2", Channels: 3}.WithPPP(0, 1),
		{Name: "usb3", Channels: 2},
	}})
}

func decodeList(t *testing.T, got resp) []map[string]string {
	t.Helper()
	wantStatus(t, got, 200, "")
	var out []map[string]string
	if err := json.Unmarshal([]byte(got.body), &out); err != nil {
		t.Fatalf("body %q: %v", got.body, err)
	}
	return out
}

func sendOn(r *rig, port string, channel any) resp {
	body := map[string]any{"port": port, "phone-number": "+48511222333", "message": "hi"}
	if channel != nil {
		body["channel"] = channel
	}
	return r.do("POST", "/rest/tool/sms/send", body)
}

func TestPortList(t *testing.T) {
	r := serialRig(t)
	list := decodeList(t, r.do("GET", "/rest/port", nil))
	if len(list) != 2 {
		t.Fatalf("ports = %v", list)
	}
	tests := []struct {
		idx    int
		name   string
		chans  string
		usedBy string
		inact  string
	}{
		{0, "usb2", "3", "PPP <ppp-out1>", "false"},
		{1, "usb3", "2", "", "false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := list[tt.idx]
			if p[fieldPortName] != tt.name || p[fieldPortChannels] != tt.chans ||
				p[fieldPortUsedBy] != tt.usedBy || p[fieldPortInactive] != tt.inact || p[".id"] == "" {
				t.Errorf("port = %v", p)
			}
		})
	}

	r.s.SetPPPDisabled("usb2", true)
	r.s.SetSerialInactive("usb3", true)
	list = decodeList(t, r.do("GET", "/rest/port", nil))
	if list[0][fieldPortUsedBy] != "" || list[1][fieldPortInactive] != "true" {
		t.Errorf("after toggles: %v", list)
	}
	wantStatus(t, r.do("POST", "/rest/port", map[string]string{}), 405, "")
}

func TestPPPClientList(t *testing.T) {
	r := serialRig(t)
	list := decodeList(t, r.do("GET", "/rest/interface/ppp-client", nil))
	if len(list) != 1 {
		t.Fatalf("clients = %v", list)
	}
	c := list[0]
	want := map[string]string{
		fieldPPPName: "ppp-out1", fieldPPPPort: "usb2", fieldPPPDataChannel: "0",
		fieldPPPInfoChannel: "1", fieldPPPDisabled: "false", fieldPPPRunning: "true", fieldPPPAPN: "internet",
	}
	for k, v := range want {
		if c[k] != v {
			t.Errorf("%s = %q, want %q", k, c[k], v)
		}
	}
	tests := []struct {
		name         string
		edit         func()
		disabled, rn string
	}{
		{"not running", func() { r.s.SetPPPRunning("usb2", false) }, "false", "false"},
		{"running again", func() { r.s.SetPPPRunning("usb2", true) }, "false", "true"},
		{"disabled", func() { r.s.SetPPPDisabled("usb2", true) }, "true", "false"},
		{"enabled", func() { r.s.SetPPPDisabled("usb2", false) }, "false", "true"},
		{"port inactive", func() { r.s.SetSerialInactive("usb2", true) }, "false", "false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.edit()
			c := decodeList(t, r.do("GET", "/rest/interface/ppp-client", nil))[0]
			if c[fieldPPPDisabled] != tt.disabled || c[fieldPPPRunning] != tt.rn {
				t.Errorf("client = %v", c)
			}
		})
	}
	if r.s.SetPPPRunning("usb3", true) || r.s.SetPPPDisabled("nope", true) {
		t.Error("toggle without ppp-client reported success")
	}
}

func TestPPPClientInfo(t *testing.T) {
	r := serialRig(t)
	r.s.SetSessionTimeout(300 * time.Millisecond)
	info := func(numbers any, once bool) resp {
		return r.do("POST", "/rest/interface/ppp-client/info", map[string]any{"numbers": numbers, "once": once})
	}

	got := info("ppp-out1", true)
	wantStatus(t, got, 200, "")
	var recs []map[string]string
	if err := json.Unmarshal([]byte(got.body), &recs); err != nil || len(recs) != 1 {
		t.Fatalf("body %q: %v", got.body, err)
	}
	rec := recs[0]
	if rec[fieldInfoStatus] != "connected" || rec[fieldInfoOperator] != "Fake Mobile PL" ||
		rec[fieldInfoSignal] != "-73dBm" || rec[fieldInfoManufacturer] == "" || rec[fieldInfoModel] == "" ||
		rec[fieldInfoTechnology] != "LTE" {
		t.Errorf("record = %v", rec)
	}
	wantStatus(t, info("*1", true), 200, "")
	wantStatus(t, info("nope", true), 400, "no such item (4)")
	wantStatus(t, r.do("POST", "/rest/interface/ppp-client/info", map[string]any{"once": true}), 400, "missing value(s) of argument(s) numbers")
	wantStatus(t, info("ppp-out1", false), 400, "Session closed") // streams until the session limit

	tests := []struct {
		name   string
		setup  func()
		status int
		detail string
	}{
		{"error", func() { r.s.SetSerialInfoError("usb2", "failure: no response") }, 500, "failure: no response"},
		{"error cleared", func() { r.s.SetSerialInfoError("usb2", "") }, 200, ""},
		{"slow ok", func() { r.s.SetSerialInfoDelay("usb2", 50*time.Millisecond) }, 200, ""},
		{"slower than session", func() { r.s.SetSerialInfoDelay("usb2", time.Hour) }, 400, "Session closed"},
		{"fast again", func() { r.s.SetSerialInfoDelay("usb2", 0) }, 200, ""},
		{"inactive", func() { r.s.SetSerialInactive("usb2", true) }, 500, errPortInactive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup()
			start := time.Now()
			wantStatus(t, info("ppp-out1", true), tt.status, tt.detail)
			if tt.name == "slow ok" && time.Since(start) < 50*time.Millisecond {
				t.Error("info was not delayed")
			}
		})
	}
	if got := r.s.Requests(EndpointPPPInfo); got == 0 {
		t.Error("info requests not counted")
	}
}

func TestSendSerial(t *testing.T) {
	two, one := 2, 1
	tests := []struct {
		name    string
		setup   func(*Server)
		port    string
		channel any
		status  int
		detail  string
		want    *int // recorded channel
	}{
		{"free channel as string", nil, "usb2", "2", 200, "", &two},
		{"free channel as number", nil, "usb2", float64(1), 200, "", &one},
		{"info channel is allowed", nil, "usb2", "1", 200, "", &one},
		{"data channel busy", nil, "usb2", "0", 400, errChannelBusy, nil},
		{"data channel busy as number", nil, "usb2", float64(0), 400, errChannelBusy, nil},
		{"default channel is the data channel", nil, "usb2", nil, 400, errChannelBusy, nil},
		{"default channel on a modem without ppp", nil, "usb3", nil, 200, "", nil},
		{"data channel free when ppp disabled", func(s *Server) { s.SetPPPDisabled("usb2", true) }, "usb2", "0", 200, "", new(int)},
		{"channel beyond port", nil, "usb2", "3", 400, errBadChannel, nil},
		{"channel beyond small port", nil, "usb3", "2", 400, errBadChannel, nil},
		{"negative channel", nil, "usb3", "-1", 400, errBadChannel, nil},
		{"not a number", nil, "usb3", "abc", 400, "invalid value of argument channel", nil},
		{"fraction", nil, "usb3", 1.5, 400, "invalid value of argument channel", nil},
		{"boolean", nil, "usb3", true, 400, "invalid value of argument channel", nil},
		{"inactive port", func(s *Server) { s.SetSerialInactive("usb3", true) }, "usb3", "0", 500, errPortInactive, nil},
		{"unknown serial port", nil, "usb9", "0", 400, "input does not match any value of port", nil},
		{"default follows /tool sms channel", func(s *Server) { s.SetReceivePort("usb2", 2) }, "usb2", nil, 200, "", nil},
		{"channel on LTE port", nil, "lte1", "0", 200, "", new(int)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, Options{Serial: []SerialState{
				SerialState{Name: "usb2", Channels: 3}.WithPPP(0, 1),
				{Name: "usb3", Channels: 2},
			}})
			if tt.setup != nil {
				tt.setup(r.s)
			}
			wantStatus(t, sendOn(r, tt.port, tt.channel), tt.status, tt.detail)
			sent := r.s.Sent()
			if tt.status != 200 {
				if len(sent) != 0 {
					t.Fatalf("failed send was recorded: %+v", sent)
				}
				return
			}
			if len(sent) != 1 || sent[0].Port != tt.port {
				t.Fatalf("sent = %+v", sent)
			}
			switch got := sent[0].Channel; {
			case tt.want == nil && got != nil, tt.want != nil && (got == nil || *got != *tt.want):
				t.Errorf("recorded channel = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSendSerialSerializedPerPort(t *testing.T) {
	r := newRig(t, Options{Serial: []SerialState{{Name: "usb3", Channels: 2}}, SendDelay: 30 * time.Millisecond})
	done := make(chan resp, 2)
	for range 2 {
		go func() { done <- sendOn(r, "usb3", "0") }()
	}
	for range 2 {
		wantStatus(t, <-done, 200, "")
	}
	s := r.s.Sent()
	if len(s) != 2 || s[1].StartedAt.Before(s[0].CompletedAt) {
		t.Errorf("sends overlapped: %+v", s)
	}
}

func TestSettingsReceivePort(t *testing.T) {
	r := serialRig(t)
	get := func() map[string]string {
		got := r.do("GET", "/rest/tool/sms", nil)
		wantStatus(t, got, 200, "")
		var m map[string]string
		_ = json.Unmarshal([]byte(got.body), &m)
		return m
	}
	if m := get(); m["port"] != "lte1" || m["channel"] != "0" {
		t.Errorf("default settings = %v", m)
	}
	if !r.s.SetReceivePort("usb3", 1) {
		t.Fatal("SetReceivePort failed")
	}
	if m := get(); m["port"] != "usb3" || m["channel"] != "1" {
		t.Errorf("settings = %v", m)
	}
	if r.s.SetReceivePort("usb9", 0) {
		t.Error("unknown port accepted")
	}
	if _, err := r.s.InjectSMS(IncomingSMS{Port: "usb3", From: "+48511222333", Text: "x"}); err != nil {
		t.Errorf("inject on serial port: %v", err)
	}
	r.s.Reset()
	if m := get(); m["port"] != "lte1" || m["channel"] != "0" {
		t.Errorf("settings after reset = %v", m)
	}
}

func TestAddSerial(t *testing.T) {
	r := serialRig(t)
	tests := []struct {
		name    string
		st      SerialState
		wantErr bool
	}{
		{"new with defaults", SerialState{Name: "usb4"}, false},
		{"new with ppp", SerialState{Name: "usb5", Channels: 4}.WithPPP(2, 3), false},
		{"duplicate", SerialState{Name: "usb2"}, true},
		{"lte name", SerialState{Name: "lte1"}, true},
		{"no name", SerialState{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := r.s.AddSerial(tt.st); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
		})
	}
	st, ok := r.s.Serial("usb4")
	if !ok || st.Channels != 3 || st.Device == "" {
		t.Errorf("defaults = %+v", st)
	}
	st, _ = r.s.Serial("usb5")
	if st.PPP == nil || st.PPP.Name != "ppp-out2" {
		t.Errorf("ppp = %+v", st.PPP)
	}
	wantStatus(t, sendOn(r, "usb4", "2"), 200, "")

	r.s.Reset() // runtime-added modems go, option ones stay
	if _, ok := r.s.Serial("usb4"); ok {
		t.Error("usb4 survived Reset")
	}
	if _, ok := r.s.Serial("usb2"); !ok {
		t.Error("usb2 lost on Reset")
	}
	if _, ok := r.s.Serial("zz"); ok || r.s.SetSerial("zz", func(*SerialState) {}) {
		t.Error("unknown serial port found")
	}
}

func TestControlSerial(t *testing.T) {
	r := newControlRig(t, Options{})
	post := func(body any) resp { return ctl(t, r, "POST", "serial", body) }

	wantStatus(t, post(map[string]any{"port": "usb2"}), 400, "")                // unknown, no channels
	wantStatus(t, post(map[string]any{}), 400, "")                              // no port
	wantStatus(t, post(`{`), 400, "")                                           // bad json
	wantStatus(t, post(map[string]any{"port": "lte1", "channels": 3}), 400, "") // LTE name
	wantStatus(t, post(map[string]any{"port": "usb2", "channels": 3, "ppp": map[string]any{"data_channel": 0, "info_channel": 1}}), 204, "")
	wantStatus(t, sendOn(r, "usb2", "0"), 400, errChannelBusy)

	wantStatus(t, post(map[string]any{"port": "usb2", "ppp": map[string]any{"disabled": true}}), 204, "")
	wantStatus(t, sendOn(r, "usb2", "0"), 200, "")
	wantStatus(t, post(map[string]any{"port": "usb2", "ppp": map[string]any{"disabled": false, "running": false, "apn": "x", "name": "pppX"}}), 204, "")
	wantStatus(t, post(map[string]any{"port": "usb2", "inactive": true, "device": "d", "channels": 5, "info_error": "boom", "info_delay_ms": 1,
		"info": map[string]any{"operator": "Op", "signal": -80, "status": "s", "manufacturer": "m", "model": "mo", "access_technology": "3G"}}), 204, "")
	st, _ := r.s.Serial("usb2")
	if !st.Inactive || st.Device != "d" || st.Channels != 5 || st.InfoError != "boom" || st.InfoDelay != time.Millisecond ||
		st.PPP.Name != "pppX" || st.PPP.APN != "x" || st.PPP.Running || st.Info.Operator != "Op" || st.Info.Signal != -80 ||
		st.Info.AccessTechnology != "3G" {
		t.Errorf("state = %+v ppp=%+v", st, st.PPP)
	}
	wantStatus(t, post(map[string]any{"port": "usb2", "remove_ppp": true, "inactive": false}), 204, "")
	if st, _ = r.s.Serial("usb2"); st.PPP != nil {
		t.Error("ppp not removed")
	}

	// receive port and channel through /config
	wantStatus(t, ctl(t, r, "POST", "config", map[string]any{"sms_port": "usb2", "sms_channel": 2}), 204, "")
	if s := r.s.Settings(); s.Port != "usb2" || s.Channel != 2 {
		t.Errorf("settings = %+v", s)
	}
	wantStatus(t, ctl(t, r, "POST", "config", map[string]any{"sms_port": "zz"}), 400, "")

	// sent registry shows the channel
	wantStatus(t, sendOn(r, "usb2", "4"), 200, "")
	var sent []map[string]any
	_ = json.Unmarshal([]byte(ctl(t, r, "GET", "sent", nil).body), &sent)
	if len(sent) == 0 || sent[len(sent)-1]["channel"] != float64(4) {
		t.Errorf("sent = %v", sent)
	}
}
