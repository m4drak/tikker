// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package routeros

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/m4drak/tikker/internal/connector"
	"github.com/m4drak/tikker/internal/domain"
)

// Serial modem ports (ADR 0005): USB modems driven over serial channels,
// listed in /port and optionally used by an /interface ppp-client.
//
// ASSUMPTION(T68): none of the paths, field names or values below has been
// verified on a router yet; they follow the RouterOS console.
const (
	pathPort       = "/port"
	pathPPPClient  = "/interface/ppp-client"
	pathPPPInfo    = "/interface/ppp-client/info"
	pathSMSSetting = "/tool/sms"

	// /port record.
	portName     = "name"
	portChannels = "channels"
	portUsedBy   = "used-by"
	portInactive = "inactive"

	// /interface/ppp-client record.
	pppName        = "name"
	pppPort        = "port"
	pppDataChannel = "data-channel"
	pppInfoChannel = "info-channel"
	pppDisabled    = "disabled"
	pppRunning     = "running"

	// /interface/ppp-client/info record.
	infoOperator   = "current-operator"
	infoTechnology = "access-technology"
	infoSignal     = "signal-strength" // RSSI, e.g. "-73dBm"

	// /tool sms settings and the /tool/sms/send argument.
	smsPort    = "port"
	smsChannel = "channel"
)

// pppInfoOnce is the "once" argument of ppp-client info.
// ASSUMPTION(T68): like lte monitor, REST accepts a JSON true and info
// without it streams until the 60 s session limit.
const pppInfoOnce = true

// serialPort is one entry of GET /port.
type serialPort struct {
	name     string
	channels *int // nil when unknown
	usedBy   string
	inactive bool
}

// pppClient is one entry of GET /interface/ppp-client.
type pppClient struct {
	name        string
	port        string
	dataChannel *int
	infoChannel *int
	disabled    bool
	running     bool
}

// smsSettings is the part of GET /tool/sms the serial logic needs.
type smsSettings struct {
	port    string
	channel *int // nil when not reported
}

// parseCount reads a non-negative integer that RouterOS renders as a string
// (tolerating JSON numbers); nil when absent or unparsable.
func parseCount(r record, key string) *int {
	s := strings.TrimSpace(r.str(key))
	if s == "" {
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return nil
	}
	return &n
}

func (c *Conn) serialPorts(ctx context.Context, op string) ([]serialPort, error) {
	resp, err := c.do(ctx, call{op: op, method: http.MethodGet, path: pathPort})
	if err != nil {
		return nil, err
	}
	var items []record
	if err := decode(op, pathPort, resp, &items); err != nil {
		return nil, err
	}
	out := make([]serialPort, 0, len(items))
	for _, it := range items {
		name := it.str(portName)
		if name == "" {
			continue
		}
		out = append(out, serialPort{
			name: name, channels: parseCount(it, portChannels),
			usedBy: it.str(portUsedBy), inactive: it.boolean(portInactive),
		})
	}
	return out, nil
}

func (c *Conn) pppClients(ctx context.Context, op string) ([]pppClient, error) {
	resp, err := c.do(ctx, call{op: op, method: http.MethodGet, path: pathPPPClient})
	if err != nil {
		return nil, err
	}
	var items []record
	if err := decode(op, pathPPPClient, resp, &items); err != nil {
		return nil, err
	}
	out := make([]pppClient, 0, len(items))
	for _, it := range items {
		out = append(out, pppClient{
			name: it.str(pppName), port: it.str(pppPort),
			dataChannel: parseCount(it, pppDataChannel), infoChannel: parseCount(it, pppInfoChannel),
			disabled: it.boolean(pppDisabled), running: it.boolean(pppRunning),
		})
	}
	return out, nil
}

func (c *Conn) smsSettings(ctx context.Context, op string) (smsSettings, error) {
	resp, err := c.do(ctx, call{op: op, method: http.MethodGet, path: pathSMSSetting})
	if err != nil {
		return smsSettings{}, err
	}
	var r record
	if err := decode(op, pathSMSSetting, resp, &r); err != nil {
		return smsSettings{}, err
	}
	return parseSMSSettings(r), nil
}

func parseSMSSettings(r record) smsSettings {
	return smsSettings{port: r.str(smsPort), channel: parseCount(r, smsChannel)}
}

// clientFor returns the ppp-client bound to port, preferring an enabled one;
// nil if none.
func clientFor(clients []pppClient, port string) *pppClient {
	var found *pppClient
	for i := range clients {
		cl := &clients[i]
		if cl.port != port {
			continue
		}
		if !cl.disabled {
			return cl
		}
		if found == nil {
			found = cl
		}
	}
	return found
}

// dataConflict reports whether channel ch is the data channel of an enabled
// ppp-client on port (ADR 0005: that channel is held by the PPP session).
func dataConflict(clients []pppClient, port string, ch int) (*pppClient, bool) {
	for i := range clients {
		cl := &clients[i]
		if cl.port == port && !cl.disabled && cl.dataChannel != nil && *cl.dataChannel == ch {
			return cl, true
		}
	}
	return nil, false
}

// suggestChannel returns the lowest channel of port that is neither the data
// nor the info channel of an enabled ppp-client; nil if there is none or the
// channel count is unknown.
func suggestChannel(channels *int, clients []pppClient, port string) *int {
	if channels == nil {
		return nil
	}
	taken := map[int]bool{}
	for _, cl := range clients {
		if cl.port != port || cl.disabled {
			continue
		}
		if cl.dataChannel != nil {
			taken[*cl.dataChannel] = true
		}
		if cl.infoChannel != nil {
			taken[*cl.infoChannel] = true
		}
	}
	for ch := 0; ch < *channels; ch++ {
		if !taken[ch] {
			v := ch
			return &v
		}
	}
	return nil
}

// isMissingCommand reports a RouterOS without the requested menu (or a user
// that cannot see it): "no such command" is classified as unsupported_version.
func isMissingCommand(err error) bool {
	return domain.KindOf(err) != domain.KindAuth && domain.CodeOf(err) == domain.CodeUnsupportedVersion
}

// serialHealth checks a serial port that exists in /port (ADR 0005 §3). It
// returns a Permanent error for a channel configuration that cannot work.
func (c *Conn) serialHealth(ctx context.Context, ch connector.ChannelRef, sp serialPort) (connector.ChannelHealth, error) {
	clients, err := c.pppClients(ctx, opHealth)
	switch {
	case err == nil:
	case isMissingCommand(err):
		clients = nil
	default:
		return connector.ChannelHealth{}, err
	}

	// Effective SMS channel: the tikker channel's own, or the router default.
	eff := ch.ModemChannel
	if eff == nil {
		st, err := c.smsSettings(ctx, opHealth)
		switch {
		case err == nil:
			eff = st.channel
		case domain.KindOf(err) == domain.KindAuth || ctx.Err() != nil:
			return connector.ChannelHealth{}, err
		default:
			// Without the default channel the conflict check is skipped;
			// a real conflict still shows up as send errors.
			c.log.Warn("health: /tool sms settings unreadable", slog.String("port", ch.Port), slog.Any("error", err))
		}
	}

	if eff != nil {
		if *eff < 0 || (sp.channels != nil && *eff >= *sp.channels) {
			return connector.ChannelHealth{}, configError(opHealth, domain.CodeModemChannelRange,
				fmt.Errorf("%w: channel %d, port %q has %s", ErrModemChannelRange, *eff, ch.Port, countText(sp.channels)))
		}
		if cl, busy := dataConflict(clients, sp.name, *eff); busy {
			return connector.ChannelHealth{}, configError(opHealth, domain.CodeModemChannelConflict,
				fmt.Errorf("%w: channel %d of port %q is the data channel of ppp-client %q", ErrModemChannelConflict, *eff, ch.Port, cl.name))
		}
	}

	h := connector.ChannelHealth{CheckedAt: c.clk.Now(), Running: !sp.inactive, RegistrationUnknown: true}
	if h.Running && c.serialInfo {
		if err := c.fillSerialInfo(ctx, opHealth, &h, clientFor(clients, sp.name), eff); err != nil {
			return h, err
		}
	}
	return h, nil
}

func countText(n *int) string {
	if n == nil {
		return "an unknown number of channels"
	}
	return fmt.Sprintf("%d channels", *n)
}

// fillSerialInfo asks "ppp-client info" for the operator and signal when the
// client has an info channel other than the SMS channel (Options.SerialInfo).
// Only Auth errors and a cancelled ctx are returned; other failures are
// logged and leave h with RegistrationUnknown.
func (c *Conn) fillSerialInfo(ctx context.Context, op string, h *connector.ChannelHealth, cl *pppClient, smsCh *int) error {
	if cl == nil || cl.disabled || cl.name == "" || cl.infoChannel == nil {
		return nil
	}
	if smsCh != nil && *smsCh == *cl.infoChannel {
		// Info would send AT commands on the SMS channel.
		return nil
	}
	resp, err := c.do(ctx, call{
		op: op, method: http.MethodPost, path: pathPPPInfo,
		body: map[string]any{"numbers": cl.name, "once": pppInfoOnce},
	})
	var items []record
	if err == nil {
		err = decode(op, pathPPPInfo, resp, &items)
	}
	if err == nil && len(items) == 0 {
		err = fmt.Errorf("%s: %w: empty result", pathPPPInfo, ErrUnexpectedResponse)
	}
	if err != nil {
		if domain.KindOf(err) == domain.KindAuth || ctx.Err() != nil {
			return err
		}
		c.log.Warn("ppp-client info failed, registration unknown", slog.String("port", cl.port), slog.Any("error", err))
		return nil
	}
	m := items[0]
	h.Operator = m.str(infoOperator)
	h.Technology = m.str(infoTechnology)
	if rssi := parseLevel(m.str(infoSignal)); rssi != nil {
		h.Signal = &domain.Signal{RSSI: rssi}
	}
	h.Registered = h.Operator != ""
	h.RegistrationUnknown = false
	return nil
}

// probeSerial lists the serial ports for Probe. Failures other than Auth (no
// /port menu on this RouterOS, no permission) only skip the serial ports.
func (c *Conn) probeSerial(ctx context.Context, sms smsSettings) ([]connector.PortInfo, error) {
	ports, err := c.serialPorts(ctx, opProbe)
	if err != nil {
		if domain.KindOf(err) == domain.KindAuth || ctx.Err() != nil {
			return nil, err
		}
		c.log.Warn("probe: serial ports unreadable, skipped", slog.Any("error", err))
		return nil, nil
	}
	if len(ports) == 0 {
		return nil, nil
	}
	clients, err := c.pppClients(ctx, opProbe)
	if err != nil {
		if domain.KindOf(err) == domain.KindAuth || ctx.Err() != nil {
			return nil, err
		}
		c.log.Warn("probe: ppp-client list unreadable", slog.Any("error", err))
		clients = nil
	}
	out := make([]connector.PortInfo, 0, len(ports))
	for _, sp := range ports {
		info := &connector.SerialPortInfo{
			Channels:         sp.channels,
			UsedBy:           sp.usedBy,
			SuggestedChannel: suggestChannel(sp.channels, clients, sp.name),
		}
		cl := clientFor(clients, sp.name)
		if cl != nil {
			info.PPPClient = cl.name
			info.PPPDisabled = cl.disabled
			info.DataChannel = cl.dataChannel
			info.InfoChannel = cl.infoChannel
		}
		if sms.port == sp.name {
			info.SMSChannel = sms.channel
		}
		h := connector.ChannelHealth{CheckedAt: c.clk.Now(), Running: !sp.inactive, RegistrationUnknown: true}
		if h.Running && c.serialInfo {
			if err := c.fillSerialInfo(ctx, opProbe, &h, cl, sms.channel); err != nil {
				return nil, err
			}
		}
		out = append(out, connector.PortInfo{Port: sp.name, Kind: connector.PortSerial, Health: h, Serial: info})
	}
	return out, nil
}
