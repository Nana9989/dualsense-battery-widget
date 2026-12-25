package telemetry

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"dualsense-battery-widget/internal/dualsense"
)

func TestTelemetryServerStatus(t *testing.T) {
	srv, err := Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	srv.Update(dualsense.ControllerState{
		Connected:      true,
		ProductName:    "DualSense",
		BoardRevision:  "BDM-010",
		Transport:      dualsense.TransportUSB,
		BatteryPercent: 65,
		ChargeState:    dualsense.ChargeCharging,
		Charging: dualsense.ChargingMetrics{
			Active:         true,
			Measured:       true,
			RatePctPerHour: 48.0,
			Watts:          3.2,
			TimeToFull:     52 * time.Minute,
			BatteryWh:      5.7,
		},
	})

	resp, err := http.Get("http://" + srv.Addr() + "/status")
	if err != nil {
		t.Fatalf("GET /status failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var got StatusPayload
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if !got.Connected || got.BoardRevision != "BDM-010" || got.BatteryPercent != 65 {
		t.Fatalf("unexpected payload: %+v", got)
	}
	if !got.Charging.Active || got.Charging.WattsText != "3.2W" || got.Charging.ETAText != "52m" {
		t.Fatalf("unexpected charging payload: %+v", got.Charging)
	}
}
