// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package routeros

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/m4drak/tikker/internal/connector"
	"github.com/m4drak/tikker/internal/connector/fake"
	"github.com/m4drak/tikker/internal/domain"
)

// serialSetup has two LTE ports plus usb2 (3 channels, ppp-client ppp-out1
// with data-channel 0 and info-channel 1) and usb3 (2 channels, no PPP).
func serialSetup(opts func(*Options)) setup {
	return setup{
		fake: fake.Options{Serial: []fake.SerialState{
			fake.SerialState{Name: "usb2", Channels: 3}.WithPPP(0, 1),
			{Name: "usb3", Channels: 2},
		}},
		opts: opts,
	}
}

func serialRef(port string, ch *int) connector.ChannelRef {
	return connector.ChannelRef{ChannelID: "01SERIAL", Port: port, ModemChannel: ch}
}

func withSerialInfo(o *Options) { o.SerialInfo = true }

func eqIntPtr(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func TestHealthSerial(t *testing.T) {
	tests := []struct {
		name    string
		info    bool
		prepare func(*env)
		ch      connector.ChannelRef
		want    connector.ChannelHealth
		// settings is the expected number of GET /tool/sms calls, infos of
		// ppp-client info calls.
		settings, infos int
		warn            string // expected in the logs
	}{
		{name: "explicit free channel", ch: serialRef("usb2", intp(2)),
			want: connector.ChannelHealth{Running: true, RegistrationUnknown: true}},
		{name: "router default channel 2", ch: serialRef("usb2", nil),
			prepare: func(e *env) { e.srv.SetSettings(func(s *fake.Settings) { s.Channel = 2 }) },
			want:    connector.ChannelHealth{Running: true, RegistrationUnknown: true}, settings: 1},
		{name: "data channel of disabled ppp-client", ch: serialRef("usb2", intp(0)),
			prepare: func(e *env) { e.srv.SetPPPDisabled("usb2", true) },
			want:    connector.ChannelHealth{Running: true, RegistrationUnknown: true}},
		{name: "ppp-client not running does not matter", ch: serialRef("usb2", intp(2)),
			prepare: func(e *env) { e.srv.SetPPPRunning("usb2", false) },
			want:    connector.ChannelHealth{Running: true, RegistrationUnknown: true}},
		{name: "port inactive", ch: serialRef("usb2", intp(2)),
			prepare: func(e *env) { e.srv.SetSerialInactive("usb2", true) },
			want:    connector.ChannelHealth{Running: false, RegistrationUnknown: true}},
		{name: "port without ppp-client, router default", ch: serialRef("usb3", nil),
			want: connector.ChannelHealth{Running: true, RegistrationUnknown: true}, settings: 1},
		{name: "router settings unreadable", ch: serialRef("usb3", nil),
			prepare: func(e *env) { e.srv.FailNext(fake.EndpointSettings, fake.HTTPError(500, ""), 1) },
			want:    connector.ChannelHealth{Running: true, RegistrationUnknown: true}, settings: 1,
			warn: "/tool sms settings unreadable"},
		{name: "info disabled by default", ch: serialRef("usb2", intp(2)),
			want: connector.ChannelHealth{Running: true, RegistrationUnknown: true}},
		{name: "info fills operator and signal", info: true, ch: serialRef("usb2", intp(2)),
			want: connector.ChannelHealth{Running: true, Registered: true, Operator: "Fake Mobile PL", Technology: "LTE",
				Signal: &domain.Signal{RSSI: intp(-73)}}, infos: 1},
		{name: "info without operator", info: true, ch: serialRef("usb2", intp(2)),
			prepare: func(e *env) { e.srv.SetSerial("usb2", func(s *fake.SerialState) { s.Info.Operator = "" }) },
			want:    connector.ChannelHealth{Running: true, Technology: "LTE", Signal: &domain.Signal{RSSI: intp(-73)}}, infos: 1},
		{name: "info skipped on the SMS channel", info: true, ch: serialRef("usb2", intp(1)),
			want: connector.ChannelHealth{Running: true, RegistrationUnknown: true}},
		{name: "info skipped without ppp-client", info: true, ch: serialRef("usb3", intp(1)),
			want: connector.ChannelHealth{Running: true, RegistrationUnknown: true}},
		{name: "info skipped for disabled ppp-client", info: true, ch: serialRef("usb2", intp(2)),
			prepare: func(e *env) { e.srv.SetPPPDisabled("usb2", true) },
			want:    connector.ChannelHealth{Running: true, RegistrationUnknown: true}},
		{name: "info skipped on inactive port", info: true, ch: serialRef("usb2", intp(2)),
			prepare: func(e *env) { e.srv.SetSerialInactive("usb2", true) },
			want:    connector.ChannelHealth{RegistrationUnknown: true}},
		{name: "info failure falls back", info: true, ch: serialRef("usb2", intp(2)),
			prepare: func(e *env) { e.srv.SetSerialInfoError("usb2", "failure: no response") },
			want:    connector.ChannelHealth{Running: true, RegistrationUnknown: true}, infos: 1,
			warn: "ppp-client info failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts func(*Options)
			if tt.info {
				opts = withSerialInfo
			}
			e := newEnv(t, serialSetup(opts))
			if tt.prepare != nil {
				tt.prepare(e)
			}
			got, err := e.conn.Health(t.Context(), tt.ch)
			if err != nil {
				t.Fatalf("Health: %v", err)
			}
			tt.want.CheckedAt = tNow
			if !healthEqual(got, tt.want) || got.RegistrationUnknown != tt.want.RegistrationUnknown {
				t.Errorf("Health = %+v (signal %+v), want %+v", got, got.Signal, tt.want)
			}
			if n := e.srv.Requests(fake.EndpointSettings); n != tt.settings {
				t.Errorf("/tool/sms calls = %d, want %d", n, tt.settings)
			}
			if n := e.srv.Requests(fake.EndpointPPPInfo); n != tt.infos {
				t.Errorf("ppp-client info calls = %d, want %d", n, tt.infos)
			}
			if n := e.srv.Requests(fake.EndpointLTEMonitor); n != 0 {
				t.Errorf("lte monitor calls = %d, want 0", n)
			}
			if tt.warn != "" && !strings.Contains(e.logs.String(), tt.warn) {
				t.Errorf("logs lack %q:\n%s", tt.warn, e.logs.String())
			}
		})
	}
}

func TestHealthSerialErrors(t *testing.T) {
	tests := []struct {
		name     string
		info     bool
		prepare  func(*env)
		ch       connector.ChannelRef
		kind     domain.ErrorKind
		code     domain.ErrorCode
		sentinel error
	}{
		{name: "explicit data channel", ch: serialRef("usb2", intp(0)),
			kind: domain.KindPermanent, code: domain.CodeModemChannelConflict, sentinel: ErrModemChannelConflict},
		{name: "router default is the data channel", ch: serialRef("usb2", nil),
			kind: domain.KindPermanent, code: domain.CodeModemChannelConflict, sentinel: ErrModemChannelConflict},
		{name: "conflict reported on inactive port", ch: serialRef("usb2", intp(0)),
			prepare: func(e *env) { e.srv.SetSerialInactive("usb2", true) },
			kind:    domain.KindPermanent, code: domain.CodeModemChannelConflict, sentinel: ErrModemChannelConflict},
		{name: "channel out of range", ch: serialRef("usb2", intp(3)),
			kind: domain.KindPermanent, code: domain.CodeModemChannelRange, sentinel: ErrModemChannelRange},
		{name: "negative channel", ch: serialRef("usb3", intp(-1)),
			kind: domain.KindPermanent, code: domain.CodeModemChannelRange, sentinel: ErrModemChannelRange},
		{name: "router default out of range", ch: serialRef("usb3", nil),
			prepare: func(e *env) { e.srv.SetSettings(func(s *fake.Settings) { s.Channel = 2 }) },
			kind:    domain.KindPermanent, code: domain.CodeModemChannelRange, sentinel: ErrModemChannelRange},
		{name: "modem channel on LTE port", ch: serialRef("lte1", intp(0)),
			kind: domain.KindPermanent, code: domain.CodeModemChannelOnLTE, sentinel: ErrModemChannelOnLTE},
		{name: "unknown port", ch: serialRef("usb9", nil),
			kind: domain.KindPermanent, code: domain.CodeUnknownPort, sentinel: ErrUnknownPort},
		{name: "no /port menu", ch: serialRef("usb2", intp(2)),
			prepare: func(e *env) {
				e.srv.FailNext(fake.EndpointPort, fake.HTTPError(400, "no such command or directory (port)"), 1)
			},
			kind: domain.KindPermanent, code: domain.CodeUnknownPort, sentinel: ErrUnknownPort},
		{name: "/port fails", ch: serialRef("usb2", intp(2)),
			prepare: func(e *env) { e.srv.FailNext(fake.EndpointPort, fake.HTTPError(500, ""), 1) },
			kind:    domain.KindTransient},
		{name: "ppp-client list fails", ch: serialRef("usb2", intp(2)),
			prepare: func(e *env) { e.srv.FailNext(fake.EndpointPPPClient, fake.HTTPError(500, ""), 1) },
			kind:    domain.KindTransient},
		{name: "router settings unauthorized", ch: serialRef("usb2", nil),
			prepare: func(e *env) { e.srv.FailNext(fake.EndpointSettings, fake.NotAllowed(), 1) },
			kind:    domain.KindAuth, code: domain.CodeInsufficientPolicy},
		{name: "info unauthorized", info: true, ch: serialRef("usb2", intp(2)),
			prepare: func(e *env) { e.srv.FailNext(fake.EndpointPPPInfo, fake.Unauthorized(), 1) },
			kind:    domain.KindAuth, code: domain.CodeAuthFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts func(*Options)
			if tt.info {
				opts = withSerialInfo
			}
			e := newEnv(t, serialSetup(opts))
			if tt.prepare != nil {
				tt.prepare(e)
			}
			_, err := e.conn.Health(t.Context(), tt.ch)
			code := tt.code
			if code == "" {
				code = "*"
			}
			wantErr(t, err, tt.kind, false, code)
			if tt.sentinel != nil && !errors.Is(err, tt.sentinel) {
				t.Errorf("err = %v, want %v", err, tt.sentinel)
			}
			if n := e.srv.Requests(fake.EndpointLTEMonitor); n != 0 {
				t.Errorf("lte monitor calls = %d, want 0", n)
			}
		})
	}
}

// LTE channels keep the request pattern from before ADR 0005: no /port,
// ppp-client or /tool sms requests.
func TestHealthLTEDoesNotQuerySerial(t *testing.T) {
	e := newEnv(t, serialSetup(withSerialInfo))
	if _, err := e.conn.Health(t.Context(), lte1); err != nil {
		t.Fatalf("Health: %v", err)
	}
	if n := e.srv.Requests(fake.EndpointAny); n != 2 {
		t.Errorf("requests = %d, want 2 (lte + monitor)", n)
	}
}

func TestProbeSerial(t *testing.T) {
	tests := []struct {
		name    string
		info    bool
		prepare func(*env)
		want    map[string]connector.SerialPortInfo
		health  map[string]connector.ChannelHealth
	}{
		{
			name: "two modems",
			want: map[string]connector.SerialPortInfo{
				"usb2": {Channels: intp(3), UsedBy: "PPP <ppp-out1>", PPPClient: "ppp-out1",
					DataChannel: intp(0), InfoChannel: intp(1), SuggestedChannel: intp(2)},
				"usb3": {Channels: intp(2), SuggestedChannel: intp(0)},
			},
			health: map[string]connector.ChannelHealth{
				"usb2": {Running: true, RegistrationUnknown: true},
				"usb3": {Running: true, RegistrationUnknown: true},
			},
		},
		{
			name: "receive port, disabled ppp and inactive port",
			prepare: func(e *env) {
				e.srv.SetReceivePort("usb2", 2)
				e.srv.SetPPPDisabled("usb2", true)
				e.srv.SetSerialInactive("usb3", true)
			},
			want: map[string]connector.SerialPortInfo{
				"usb2": {Channels: intp(3), PPPClient: "ppp-out1", PPPDisabled: true,
					DataChannel: intp(0), InfoChannel: intp(1), SMSChannel: intp(2), SuggestedChannel: intp(0)},
				"usb3": {Channels: intp(2), SuggestedChannel: intp(0)},
			},
			health: map[string]connector.ChannelHealth{
				"usb2": {Running: true, RegistrationUnknown: true},
				"usb3": {RegistrationUnknown: true},
			},
		},
		{
			name: "no free channel",
			prepare: func(e *env) {
				e.srv.SetSerial("usb2", func(s *fake.SerialState) { s.Channels = 2 })
			},
			want: map[string]connector.SerialPortInfo{
				"usb2": {Channels: intp(2), UsedBy: "PPP <ppp-out1>", PPPClient: "ppp-out1",
					DataChannel: intp(0), InfoChannel: intp(1)},
				"usb3": {Channels: intp(2), SuggestedChannel: intp(0)},
			},
		},
		{
			name: "with info",
			info: true,
			want: map[string]connector.SerialPortInfo{
				"usb2": {Channels: intp(3), UsedBy: "PPP <ppp-out1>", PPPClient: "ppp-out1",
					DataChannel: intp(0), InfoChannel: intp(1), SuggestedChannel: intp(2)},
				"usb3": {Channels: intp(2), SuggestedChannel: intp(0)},
			},
			health: map[string]connector.ChannelHealth{
				"usb2": {Running: true, Registered: true, Operator: "Fake Mobile PL", Technology: "LTE",
					Signal: &domain.Signal{RSSI: intp(-73)}},
				"usb3": {Running: true, RegistrationUnknown: true},
			},
		},
		{
			name: "ppp-client list unreadable",
			prepare: func(e *env) {
				e.srv.FailNext(fake.EndpointPPPClient, fake.HTTPError(500, ""), 1)
			},
			want: map[string]connector.SerialPortInfo{
				"usb2": {Channels: intp(3), UsedBy: "PPP <ppp-out1>", SuggestedChannel: intp(0)},
				"usb3": {Channels: intp(2), SuggestedChannel: intp(0)},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts func(*Options)
			if tt.info {
				opts = withSerialInfo
			}
			e := newEnv(t, serialSetup(opts))
			if tt.prepare != nil {
				tt.prepare(e)
			}
			p, err := e.conn.Probe(t.Context())
			if err != nil {
				t.Fatalf("Probe: %v", err)
			}
			if len(p.Ports) != 4 || p.Ports[0].Kind != connector.PortLTE || p.Ports[1].Kind != connector.PortLTE {
				t.Fatalf("ports = %+v", p.Ports)
			}
			for _, port := range p.Ports[2:] {
				want, ok := tt.want[port.Port]
				if !ok || port.Kind != connector.PortSerial || port.Serial == nil {
					t.Errorf("unexpected port %+v", port)
					continue
				}
				if !serialInfoEqual(*port.Serial, want) {
					t.Errorf("%s serial = %s, want %s", port.Port, fmtSerial(*port.Serial), fmtSerial(want))
				}
				if h, ok := tt.health[port.Port]; ok {
					h.CheckedAt = tNow
					if !healthEqual(port.Health, h) || port.Health.RegistrationUnknown != h.RegistrationUnknown {
						t.Errorf("%s health = %+v, want %+v", port.Port, port.Health, h)
					}
				}
			}
		})
	}
}

func TestProbeSerialPortErrors(t *testing.T) {
	tests := []struct {
		name  string
		fault fake.Fault
		ok    bool
	}{
		{"no /port menu", fake.HTTPError(400, "no such command or directory (port)"), true},
		{"/port fails", fake.HTTPError(500, "failure"), true},
		{"/port not allowed", fake.NotAllowed(), false},
		{"/port unauthorized", fake.Unauthorized(), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, serialSetup(nil))
			e.srv.FailNext(fake.EndpointPort, tt.fault, 1)
			p, err := e.conn.Probe(t.Context())
			if !tt.ok {
				wantErr(t, err, domain.KindAuth, false, "*")
				return
			}
			if err != nil {
				t.Fatalf("Probe: %v", err)
			}
			if len(p.Ports) != 2 || p.Ports[0].Port != "lte1" || p.Ports[1].Port != "lte2" {
				t.Errorf("ports = %+v", p.Ports)
			}
			if !strings.Contains(e.logs.String(), "serial ports unreadable") {
				t.Errorf("no warning logged:\n%s", e.logs.String())
			}
		})
	}
}

// Without serial ports Probe asks /port once and skips ppp-client.
func TestProbeWithoutSerialPorts(t *testing.T) {
	e := newEnv(t, setup{})
	p, err := e.conn.Probe(t.Context())
	if err != nil || len(p.Ports) != 2 {
		t.Fatalf("Probe = %+v, %v", p, err)
	}
	if n := e.srv.Requests(fake.EndpointPort); n != 1 {
		t.Errorf("/port calls = %d, want 1", n)
	}
	if n := e.srv.Requests(fake.EndpointPPPClient); n != 0 {
		t.Errorf("ppp-client calls = %d, want 0", n)
	}
}

func serialInfoEqual(a, b connector.SerialPortInfo) bool {
	return eqIntPtr(a.Channels, b.Channels) && a.UsedBy == b.UsedBy && a.PPPClient == b.PPPClient &&
		a.PPPDisabled == b.PPPDisabled && eqIntPtr(a.DataChannel, b.DataChannel) &&
		eqIntPtr(a.InfoChannel, b.InfoChannel) && eqIntPtr(a.SMSChannel, b.SMSChannel) &&
		eqIntPtr(a.SuggestedChannel, b.SuggestedChannel)
}

func fmtSerial(s connector.SerialPortInfo) string {
	p := func(v *int) string {
		if v == nil {
			return "nil"
		}
		return strconv.Itoa(*v)
	}
	return fmt.Sprintf("{channels=%s used-by=%q ppp=%q disabled=%v data=%s info=%s sms=%s suggested=%s}",
		p(s.Channels), s.UsedBy, s.PPPClient, s.PPPDisabled, p(s.DataChannel), p(s.InfoChannel),
		p(s.SMSChannel), p(s.SuggestedChannel))
}

func TestSendSerialChannel(t *testing.T) {
	tests := []struct {
		name    string
		ch      connector.ChannelRef
		prepare func(*env)
		want    *int // SentMessage.Channel
		kind    domain.ErrorKind
		code    domain.ErrorCode
		failed  bool
	}{
		{name: "explicit channel", ch: serialRef("usb2", intp(2)), want: intp(2)},
		{name: "router default", ch: serialRef("usb3", nil),
			prepare: func(e *env) { e.srv.SetSettings(func(s *fake.Settings) { s.Channel = 1 }) }},
		{name: "channel 0 is sent", ch: serialRef("usb3", intp(0)), want: intp(0)},
		{name: "LTE without channel", ch: lte1},
		{name: "data channel busy", ch: serialRef("usb2", intp(0)), failed: true, kind: domain.KindTransient, code: ""},
		{name: "router default is the data channel", ch: serialRef("usb2", nil), failed: true, kind: domain.KindTransient, code: ""},
		{name: "channel out of range", ch: serialRef("usb2", intp(7)), failed: true,
			kind: domain.KindTransient, code: domain.CodeUnexpectedResponse},
		{name: "port inactive", ch: serialRef("usb2", intp(2)), failed: true, kind: domain.KindTransient, code: "",
			prepare: func(e *env) { e.srv.SetSerialInactive("usb2", true) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, serialSetup(nil))
			if tt.prepare != nil {
				tt.prepare(e)
			}
			_, err := e.conn.Send(t.Context(), tt.ch, sms("+48601234567", "Hello"))
			if n := e.srv.Requests(fake.EndpointAny); n != 1 {
				t.Errorf("requests = %d, want 1 (no extra requests before sending)", n)
			}
			if tt.failed {
				wantErr(t, err, tt.kind, false, tt.code)
				if n := len(e.srv.Sent()); n != 0 {
					t.Errorf("sent = %d, want 0", n)
				}
				return
			}
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			sent := e.srv.Sent()
			if len(sent) != 1 || sent[0].Port != tt.ch.Port || !eqIntPtr(sent[0].Channel, tt.want) {
				t.Fatalf("sent = %+v, want port %s channel %v", sent, tt.ch.Port, tt.want)
			}
		})
	}
}

func TestFetchInboxSerialChannel(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*env)
		ch      connector.ChannelRef
		want    int
	}{
		{name: "receive channel", ch: serialRef("usb2", intp(2)), want: 1},
		{name: "default channel of the receive port", ch: serialRef("usb2", nil), want: 1},
		{name: "other channel of the receive port", ch: serialRef("usb2", intp(1)), want: 0},
		{name: "other port", ch: serialRef("usb3", intp(2)), want: 0},
		{name: "LTE port", ch: lte1, want: 0},
		{name: "receive port not set", ch: serialRef("usb3", intp(2)), want: 1,
			prepare: func(e *env) { e.srv.SetSettings(func(s *fake.Settings) { s.Port = "" }) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, serialSetup(nil))
			if !e.srv.SetReceivePort("usb2", 2) {
				t.Fatal("SetReceivePort failed")
			}
			if tt.prepare != nil {
				tt.prepare(e)
			}
			if _, err := e.srv.InjectSMS(fake.IncomingSMS{Port: "usb2", From: "+48511222333", Text: "Hi", Time: tNow.Add(-time.Minute)}); err != nil {
				t.Fatal(err)
			}
			got, err := e.conn.FetchInbox(t.Context(), tt.ch)
			if err != nil {
				t.Fatalf("FetchInbox: %v", err)
			}
			if len(got) != tt.want {
				t.Errorf("entries = %d, want %d", len(got), tt.want)
			}
			if n := e.srv.Requests(fake.EndpointAny); n != 2 {
				t.Errorf("requests = %d, want 2 (inbox + settings)", n)
			}
		})
	}
}
