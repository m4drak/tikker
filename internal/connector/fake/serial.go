// SPDX-FileCopyrightText: 2026 The tikker Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package fake

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Field names and values of the serial-modem emulation (/port,
// /interface/ppp-client and its info command), kept in one place so they can
// be corrected after the hardware measurements.
//
// ASSUMPTION(T68): none of these names has been verified on a router yet.
const (
	// /port record.
	fieldPortName     = "name"
	fieldPortChannels = "channels"
	fieldPortUsedBy   = "used-by"
	fieldPortInactive = "inactive"
	fieldPortDevice   = "device"

	// /interface/ppp-client record.
	fieldPPPName        = "name"
	fieldPPPPort        = "port"
	fieldPPPDataChannel = "data-channel"
	fieldPPPInfoChannel = "info-channel"
	fieldPPPDisabled    = "disabled"
	fieldPPPRunning     = "running"
	fieldPPPAPN         = "apn"

	// /interface/ppp-client/info record.
	fieldInfoStatus       = "status"
	fieldInfoManufacturer = "manufacturer"
	fieldInfoModel        = "model"
	fieldInfoOperator     = "current-operator"
	fieldInfoTechnology   = "access-technology"
	fieldInfoSignal       = "signal-strength"

	// /tool/sms setting and /tool/sms/send argument.
	fieldSMSChannel = "channel"

	// usedByPPPFormat renders "used-by" of a port owned by a ppp-client.
	usedByPPPFormat = "PPP <%s>"
	// errChannelBusy is the send error for the data channel of an enabled
	// ppp-client.
	errChannelBusy = "failure: channel is busy"
	// errPortInactive is the error for a serial port without a device.
	errPortInactive = "failure: modem is not responding"
	// errBadChannel is the send error for a channel outside the port.
	errBadChannel = "input does not match any value of channel"
)

const defaultSerialChannels = 3

// PPPClient is one /interface ppp-client bound to a serial port.
type PPPClient struct {
	// Name defaults to "ppp-out<N>" when the modem is added.
	Name                     string
	DataChannel, InfoChannel int
	Disabled                 bool
	// Running is the "running" flag; it is reported false while Disabled or
	// while the port is Inactive.
	Running bool
	APN     string
}

// SerialInfo is the output of "ppp-client info".
type SerialInfo struct {
	Status           string
	Manufacturer     string
	Model            string
	Operator         string
	AccessTechnology string
	// Signal is the signal strength in dBm, rendered as "-73dBm".
	Signal int
}

// SerialState is one USB serial modem port (/port).
type SerialState struct {
	Name     string
	Channels int
	// Inactive is the /port "inactive" flag: the USB device is gone. Sends
	// and info on it fail.
	Inactive bool
	Device   string
	// PPP is the ppp-client bound to the port, nil if none.
	PPP  *PPPClient
	Info SerialInfo
	// InfoError, when not empty, makes "ppp-client info" fail with a 500
	// carrying this detail.
	InfoError string
	// InfoDelay makes "ppp-client info" slow; a delay of at least the
	// session timeout ends with 400 "Session closed".
	InfoDelay time.Duration
}

// WithPPP returns a copy of st with an enabled, running ppp-client using the
// given data and info channels.
func (st SerialState) WithPPP(dataChannel, infoChannel int) SerialState {
	st.PPP = &PPPClient{DataChannel: dataChannel, InfoChannel: infoChannel, Running: true}
	return st
}

func (st SerialState) clone() SerialState {
	if st.PPP != nil {
		p := *st.PPP
		st.PPP = &p
	}
	return st
}

func (st *SerialState) applyDefaults(index int) {
	if st.Channels <= 0 {
		st.Channels = defaultSerialChannels
	}
	if st.Device == "" {
		st.Device = "FakeModem USB"
	}
	if st.Info == (SerialInfo{}) {
		st.Info = SerialInfo{
			Status: "connected", Manufacturer: "Fake Wireless", Model: "FM3372",
			Operator: "Fake Mobile PL", AccessTechnology: "LTE", Signal: -73,
		}
	}
	if p := st.PPP; p != nil {
		if p.Name == "" {
			p.Name = fmt.Sprintf("ppp-out%d", index+1)
		}
		if p.APN == "" {
			p.APN = "internet"
		}
	}
}

// busyByPPP reports whether channel ch is the data channel of an enabled
// ppp-client.
func (st *SerialState) busyByPPP(ch int) bool {
	return st.PPP != nil && !st.PPP.Disabled && st.PPP.DataChannel == ch
}

// AddSerial adds a USB serial modem port. Zero fields get defaults (3
// channels, canned device and info). It fails for a duplicate name or one
// that is already an LTE port.
func (s *Server) AddSerial(st SerialState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addSerialLocked(st)
}

func (s *Server) addSerialLocked(st SerialState) error {
	if st.Name == "" {
		return fmt.Errorf("fake: serial port needs a name")
	}
	for _, p := range s.opts.Ports {
		if p == st.Name {
			return fmt.Errorf("fake: %q is already an LTE port", st.Name)
		}
	}
	if s.serialLocked(st.Name) != nil {
		return fmt.Errorf("fake: serial port %q already exists", st.Name)
	}
	st = st.clone()
	pppCount := 0
	for _, o := range s.serial {
		if o.PPP != nil {
			pppCount++
		}
	}
	st.applyDefaults(pppCount)
	s.serial = append(s.serial, &st)
	if _, ok := s.portSem[st.Name]; !ok {
		s.portSem[st.Name] = make(chan struct{}, 1)
	}
	return nil
}

func (s *Server) serialLocked(name string) *SerialState {
	for _, st := range s.serial {
		if st.Name == name {
			return st
		}
	}
	return nil
}

// SetSerial edits the serial port name under the server lock. It returns
// false for an unknown port.
func (s *Server) SetSerial(name string, edit func(*SerialState)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.serialLocked(name)
	if st == nil {
		return false
	}
	edit(st)
	return true
}

// Serial returns a copy of the serial port name.
func (s *Server) Serial(name string) (SerialState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.serialLocked(name)
	if st == nil {
		return SerialState{}, false
	}
	return st.clone(), true
}

// SetPPPRunning toggles the "running" flag of the ppp-client on port. It
// returns false if the port or its ppp-client does not exist.
func (s *Server) SetPPPRunning(port string, running bool) bool {
	return s.editPPP(port, func(p *PPPClient) { p.Running = running })
}

// SetPPPDisabled toggles the "disabled" flag of the ppp-client on port. It
// returns false if the port or its ppp-client does not exist.
func (s *Server) SetPPPDisabled(port string, disabled bool) bool {
	return s.editPPP(port, func(p *PPPClient) { p.Disabled = disabled })
}

func (s *Server) editPPP(port string, edit func(*PPPClient)) bool {
	found := false
	s.SetSerial(port, func(st *SerialState) {
		if st.PPP != nil {
			edit(st.PPP)
			found = true
		}
	})
	return found
}

// SetSerialInactive toggles the "inactive" flag of the serial port.
func (s *Server) SetSerialInactive(port string, inactive bool) bool {
	return s.SetSerial(port, func(st *SerialState) { st.Inactive = inactive })
}

// SetSerialInfoError makes "ppp-client info" of the ppp-client on port fail
// with a 500 carrying detail; an empty detail restores success.
func (s *Server) SetSerialInfoError(port, detail string) bool {
	return s.SetSerial(port, func(st *SerialState) { st.InfoError = detail })
}

// SetSerialInfoDelay makes "ppp-client info" on port slow.
func (s *Server) SetSerialInfoDelay(port string, d time.Duration) bool {
	return s.SetSerial(port, func(st *SerialState) { st.InfoDelay = d })
}

// SetReceivePort points /tool sms at port (an LTE or serial port) and
// channel (the receive channel of a serial port). It returns false for an
// unknown port.
func (s *Server) SetReceivePort(port string, channel int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.isPortLocked(port) {
		return false
	}
	s.settings.Port = port
	s.settings.Channel = channel
	return true
}

// isPortLocked reports whether name is an LTE or serial port.
func (s *Server) isPortLocked(name string) bool {
	if _, ok := s.lte[name]; ok {
		return true
	}
	return s.serialLocked(name) != nil
}

// portSemFor returns the modem-port semaphore of an LTE or serial port.
func (s *Server) portSemFor(name string) (chan struct{}, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.isPortLocked(name) {
		return nil, false
	}
	return s.portSem[name], true
}

// parseChannel reads the optional "channel" argument (a string, as RouterOS
// REST sends it, or a JSON number). ok is false for an unusable value.
func parseChannel(body map[string]any) (ch *int, ok bool) {
	v, present := body[fieldSMSChannel]
	if !present {
		return nil, true
	}
	var n int
	switch x := v.(type) {
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(x))
		if err != nil {
			return nil, false
		}
		n = i
	case float64:
		if x != float64(int(x)) {
			return nil, false
		}
		n = int(x)
	default:
		return nil, false
	}
	return &n, true
}

func (s *Server) handlePortList(w http.ResponseWriter, r *http.Request) {
	if !methodOK(w, r, http.MethodGet) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]map[string]string, 0, len(s.serial))
	for i, st := range s.serial {
		usedBy := ""
		if st.PPP != nil && !st.PPP.Disabled {
			usedBy = fmt.Sprintf(usedByPPPFormat, st.PPP.Name)
		}
		out = append(out, map[string]string{
			".id":             fmt.Sprintf("*%d", i+1),
			fieldPortName:     st.Name,
			fieldPortChannels: strconv.Itoa(st.Channels),
			fieldPortUsedBy:   usedBy,
			fieldPortInactive: yesNo(st.Inactive),
			fieldPortDevice:   st.Device,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePPPClientList(w http.ResponseWriter, r *http.Request) {
	if !methodOK(w, r, http.MethodGet) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []map[string]string{}
	for _, st := range s.serial {
		p := st.PPP
		if p == nil {
			continue
		}
		out = append(out, map[string]string{
			".id":               fmt.Sprintf("*%d", len(out)+1),
			fieldPPPName:        p.Name,
			fieldPPPPort:        st.Name,
			fieldPPPDataChannel: strconv.Itoa(p.DataChannel),
			fieldPPPInfoChannel: strconv.Itoa(p.InfoChannel),
			fieldPPPDisabled:    yesNo(p.Disabled),
			fieldPPPRunning:     yesNo(p.Running && !p.Disabled && !st.Inactive),
			fieldPPPAPN:         p.APN,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePPPClientInfo(w http.ResponseWriter, r *http.Request) {
	if !methodOK(w, r, http.MethodPost) {
		return
	}
	body, ok := readJSON(w, r)
	if !ok {
		return
	}
	num, ok := strField(body, "numbers")
	if !ok || num == "" {
		writeErr(w, http.StatusBadRequest, "missing value(s) of argument(s) numbers")
		return
	}
	port, ok := s.findPPP(num)
	if !ok {
		writeErr(w, http.StatusBadRequest, "no such item (4)")
		return
	}
	once, _ := strField(body, "once")
	if once != "true" && once != "yes" {
		// ASSUMPTION(T68): like lte monitor, info without "once" streams.
		s.act(w, r, &Fault{Kind: FaultHang})
		return
	}
	s.mu.Lock()
	st := s.serialLocked(port).clone()
	timeout := s.sessionTimeout
	s.mu.Unlock()

	if st.InfoDelay > 0 {
		if st.InfoDelay >= timeout {
			s.act(w, r, &Fault{Kind: FaultHang})
			return
		}
		if !s.sleep(st.InfoDelay) {
			return
		}
	}
	if st.InfoError != "" {
		writeErr(w, http.StatusInternalServerError, st.InfoError)
		return
	}
	if st.Inactive {
		writeErr(w, http.StatusInternalServerError, errPortInactive)
		return
	}
	writeJSON(w, http.StatusOK, []map[string]string{{
		fieldInfoStatus:       st.Info.Status,
		fieldInfoManufacturer: st.Info.Manufacturer,
		fieldInfoModel:        st.Info.Model,
		fieldInfoOperator:     st.Info.Operator,
		fieldInfoTechnology:   st.Info.AccessTechnology,
		fieldInfoSignal:       fmt.Sprintf("%ddBm", st.Info.Signal),
	}})
}

// findPPP resolves a ppp-client name or "*N" id to the serial port it is
// bound to.
func (s *Server) findPPP(num string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, st := range s.serial {
		if st.PPP == nil {
			continue
		}
		n++
		if num == st.PPP.Name || num == fmt.Sprintf("*%d", n) {
			return st.Name, true
		}
	}
	return "", false
}

// checkSerialSendLocked validates a send on serial port (not an LTE port)
// and returns the HTTP status and detail of the error, or 0.
// ASSUMPTION(T68): RouterOS rejects a send on the data channel of an active
// ppp-client and on a channel the port does not have; status and wording are
// guesses.
func (s *Server) checkSerialSendLocked(port string, channel *int) (int, string) {
	st := s.serialLocked(port)
	ch := s.settings.Channel // device default
	if channel != nil {
		ch = *channel
	}
	switch {
	case ch < 0 || ch >= st.Channels:
		return http.StatusBadRequest, errBadChannel
	case st.Inactive:
		return http.StatusInternalServerError, errPortInactive
	case st.busyByPPP(ch):
		return http.StatusBadRequest, errChannelBusy
	}
	return 0, ""
}
