package telemetry

import (
	"context"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"sync"
	"time"

	"dualsense-battery-widget/internal/dualsense"
)

const DefaultAddr = "127.0.0.1:47391"

// StatusPayload is the JSON schema exposed to the Xbox Game Bar widget over localhost.
type StatusPayload struct {
	Connected       bool             `json:"connected"`
	ProductName     string           `json:"product_name"`
	BoardRevision   string           `json:"board_revision"`
	FirmwareVersion string           `json:"firmware_version"`
	Transport       string           `json:"transport"`
	BatteryPercent  int              `json:"battery_percent"`
	ChargeState     string           `json:"charge_state"`
	ChargeError     bool             `json:"charge_error"`
	Charging        ChargingPayload  `json:"charging"`
	UpdatedAtUnixMs int64            `json:"updated_at_unix_ms"`
}

// ChargingPayload holds charging wattage, speed, and ETA telemetry for JSON consumers.
type ChargingPayload struct {
	Active            bool    `json:"active"`
	Measured          bool    `json:"measured"`
	RatePctPerHour    float64 `json:"rate_pct_per_hour"`
	Watts             float64 `json:"watts"`
	TimeToFullMinutes int     `json:"time_to_full_minutes"`
	BatteryWh         float64 `json:"battery_wh"`
	WattsText         string  `json:"watts_text"`
	RateText          string  `json:"rate_text"`
	ETAText           string  `json:"eta_text"`
}

// PayloadFromState converts a ControllerState into a wire-friendly StatusPayload.
func PayloadFromState(st dualsense.ControllerState, now time.Time) StatusPayload {
	name := st.ProductName
	if name == "" {
		name = "DualSense"
	}
	transport := string(st.Transport)
	if st.Transport == dualsense.TransportUSB {
		transport = "USB-C"
	}

	var ch ChargingPayload
	if st.Connected && st.Charging.Active && st.ChargeState == dualsense.ChargeCharging {
		ch = ChargingPayload{
			Active:            true,
			Measured:          st.Charging.Measured,
			RatePctPerHour:    math.Round(st.Charging.RatePctPerHour*10) / 10,
			Watts:             math.Round(st.Charging.Watts*10) / 10,
			TimeToFullMinutes: int(math.Round(st.Charging.TimeToFull.Minutes())),
			BatteryWh:         math.Round(st.Charging.BatteryWh*100) / 100,
			WattsText:         st.Charging.FormatWatts(),
			RateText:          st.Charging.FormatRate(),
			ETAText:           st.Charging.FormatETA(),
		}
	}

	return StatusPayload{
		Connected:       st.Connected,
		ProductName:     name,
		BoardRevision:   st.BoardRevision,
		FirmwareVersion: st.FirmwareVersion,
		Transport:       transport,
		BatteryPercent:  st.BatteryPercent,
		ChargeState:     st.ChargeState.String(),
		ChargeError:     st.ChargeState.IsError(),
		Charging:        ch,
		UpdatedAtUnixMs: now.UnixMilli(),
	}
}

// Server exposes the latest DualSense telemetry on loopback HTTP for Xbox Game Bar widgets.
type Server struct {
	mu      sync.RWMutex
	payload StatusPayload
	srv     *http.Server
	ln      net.Listener
}

// Start binds a loopback-only HTTP server on addr (e.g. "127.0.0.1:47391").
func Start(addr string) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}

	s := &Server{
		payload: PayloadFromState(dualsense.ControllerState{ProductName: "DualSense"}, time.Now()),
		ln:      ln,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/status", s.handleStatus)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	s.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
	}

	go func() {
		_ = s.srv.Serve(ln)
	}()
	return s, nil
}

// Addr returns the bound TCP address (useful in tests using ":0").
func (s *Server) Addr() string {
	if s == nil || s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// Update stores the latest controller telemetry snapshot.
func (s *Server) Update(st dualsense.ControllerState) {
	if s == nil {
		return
	}
	p := PayloadFromState(st, time.Now())
	s.mu.Lock()
	s.payload = p
	s.mu.Unlock()
}

// Close shuts down the loopback telemetry server gracefully.
func (s *Server) Close() {
	if s == nil || s.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	s.mu.RLock()
	p := s.payload
	s.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(p)
}
