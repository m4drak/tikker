// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package web

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/m4drak/tikker/internal/admin"
	"github.com/m4drak/tikker/internal/auth"
	"github.com/m4drak/tikker/internal/connector"
	"github.com/m4drak/tikker/internal/domain"
	"github.com/m4drak/tikker/internal/secrets"
	"github.com/m4drak/tikker/internal/store"
)

// probeConn is a connector whose Probe returns canned ports.
type probeConn struct {
	connector.Connector
	probe connector.DeviceProbe
}

func (p probeConn) Probe(context.Context) (connector.DeviceProbe, error) { return p.probe, nil }
func (p probeConn) Close() error                                         { return nil }
func (p probeConn) Capabilities() connector.Capabilities {
	return connector.Capabilities{Encodings: []domain.Encoding{domain.EncodingGSM7}, MaxSegments: 1}
}

// withProbe replaces the admin service of the panel by one whose connector
// reports the given probe result.
func withProbe(t *testing.T, probe connector.DeviceProbe) func(*Options, *auth.Config) {
	return func(o *Options, _ *auth.Config) {
		reg := connector.NewRegistry()
		err := reg.Register(domain.ConnectorRouterOSREST, func(context.Context, connector.DeviceConfig) (connector.Connector, error) {
			return probeConn{probe: probe}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		ring, err := secrets.NewKeyring(bytes.Repeat([]byte{7}, 32))
		if err != nil {
			t.Fatal(err)
		}
		o.Admin, err = admin.New(admin.Deps{
			Store: o.Store, Credentials: secrets.NewDeviceCredentials(ring), Connectors: reg, Reloader: &countReloader{},
			Checker: &fakeChecker{}, Clock: o.Clock, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
			Options: admin.Options{AllowedHTTPHosts: []string{"127.0.0.1"}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestDeviceTestSerialPorts(t *testing.T) {
	probe := connector.DeviceProbe{RouterOSVersion: "7.16", Ports: []connector.PortInfo{
		{Port: "usb2", Kind: connector.PortSerial, Health: connector.ChannelHealth{Running: true}, Serial: &connector.SerialPortInfo{
			Channels: ptr(4), UsedBy: "PPP <ppp-out1>", PPPClient: "ppp-out1", PPPDisabled: true,
			DataChannel: ptr(0), InfoChannel: ptr(1), SMSChannel: ptr(0), SuggestedChannel: ptr(2),
		}},
		{Port: "usb3", Kind: connector.PortSerial, Serial: &connector.SerialPortInfo{}},
	}}
	e := newEnv(t, allRoles, withProbe(t, probe))
	c := e.login("admin1")
	d := e.addDevice("rt")
	id := string(d.ID)

	frag := e.post("/devices/"+id+"/test", nil, c, "en").Body.String()
	mustContain(t, "serial ports", frag, "Serial ports (USB modem)", `id="test-serial-ports"`, "usb2", "ppp-out1", "disabled",
		"PPP &lt;ppp-out1&gt;", "not that the modem is registered", `name="modem_channel" value="2"`, `name="data_channel" value="0"`,
		"This is the data channel of the PPP client.", "usb3")
	mustNotContain(t, "serial ports", frag, `id="test-ports"`)
	frag = e.post("/devices/"+id+"/test", nil, c, "pl").Body.String()
	mustContain(t, "pl", frag, "Porty szeregowe (modem USB)", "Sugerowany kanał SMS")

	// The button creates the channel with the suggested number; the data
	// channel is refused.
	w := e.post("/devices/"+id+"/channels", url.Values{"port": {"usb2"}, "modem_channel": {"0"}, "data_channel": {"0"}}, c, "en")
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("data channel: %d", w.Code)
	}
	mustContain(t, "data channel", w.Body.String(), "data channel of the PPP client")
	w = e.post("/devices/"+id+"/channels", url.Values{"port": {"usb2"}, "modem_channel": {"2"}, "data_channel": {"0"}}, c, "en")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	frag = e.post("/devices/"+id+"/test", nil, c, "en").Body.String()
	mustContain(t, "configured", frag, "channel added")
}

func TestDeviceTestWithoutSerialPorts(t *testing.T) {
	e := newEnv(t, allRoles, withProbe(t, connector.DeviceProbe{Ports: []connector.PortInfo{{Port: "lte1"}}}))
	c := e.login("admin1")
	frag := e.post("/devices/"+string(e.addDevice("rt").ID)+"/test", nil, c, "en").Body.String()
	mustContain(t, "lte", frag, "lte1")
	mustNotContain(t, "no serial", frag, "Serial ports", "test-serial-ports")
}

func TestChannelModemChannel(t *testing.T) {
	e := newEnv(t, allRoles)
	c := e.login("admin1")
	d := e.addDevice("rt")
	id := string(d.ID)

	if w := e.post("/devices/"+id+"/channels", url.Values{"port": {"usb2"}, "modem_channel": {"16"}}, c, "en"); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("out of range: %d", w.Code)
	} else {
		mustContain(t, "out of range", w.Body.String(), "from 0 to 15")
	}
	if w := e.post("/devices/"+id+"/channels", url.Values{"port": {"usb2"}, "modem_channel": {"x"}}, c, "en"); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("not a number: %d", w.Code)
	}
	w := e.post("/devices/"+id+"/channels", url.Values{"port": {"usb2"}, "modem_channel": {"2"}}, c, "en")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	chs, _ := e.st.Channels().List(context.Background(), store.ChannelFilter{DeviceID: d.ID})
	if len(chs) != 1 || chs[0].ModemChannel == nil || *chs[0].ModemChannel != 2 {
		t.Fatalf("channels: %+v", chs)
	}
	cid := string(chs[0].ID)
	mustContain(t, "device list", e.get("/devices/"+id, c, "en").Body.String(), "usb2 / channel 2")
	page := e.get("/channels/"+cid, c, "en").Body.String()
	mustContain(t, "channel page", page, "usb2 / channel 2", `name="modem_channel"`, `value="2"`)

	base := url.Values{"name": {"x"}, "rate_per_min": {"5"}, "max_segments": {"2"}, "enabled": {"1"}}
	bad := url.Values{"name": {"x"}, "rate_per_min": {"5"}, "max_segments": {"2"}, "enabled": {"1"}, "modem_channel": {"99"}}
	w = e.post("/channels/"+cid, bad, c, "en")
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("edit out of range: %d", w.Code)
	}
	mustContain(t, "edit error", w.Body.String(), `aria-invalid="true"`, `id="ch-modem-error"`, "from 0 to 15")

	base.Set("modem_channel", "5")
	if w := e.post("/channels/"+cid, base, c, "en"); w.Code != http.StatusSeeOther {
		t.Fatalf("edit: %d %s", w.Code, w.Body)
	}
	if got, _ := e.st.Channels().Get(context.Background(), chs[0].ID); got.ModemChannel == nil || *got.ModemChannel != 5 {
		t.Errorf("modem channel: %v", got.ModemChannel)
	}
	// Empty clears it.
	base.Set("modem_channel", "")
	if w := e.post("/channels/"+cid, base, c, "en"); w.Code != http.StatusSeeOther {
		t.Fatalf("clear: %d %s", w.Code, w.Body)
	}
	if got, _ := e.st.Channels().Get(context.Background(), chs[0].ID); got.ModemChannel != nil {
		t.Errorf("modem channel not cleared: %v", *got.ModemChannel)
	}
	if strings.Contains(e.get("/channels/"+cid, c, "en").Body.String(), "usb2 / channel") {
		t.Error("cleared channel still shows the modem channel")
	}
}
