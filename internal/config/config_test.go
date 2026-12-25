package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "DualSenseBatteryWidget", "config.json")
	want := Settings{
		PosX:               1420,
		PosY:               880,
		HasPosition:        true,
		AlwaysOnTop:        false,
		CompactMode:        true,
		OpacityPercent:     80,
		LowBatteryAlert:    true,
		AutoShowHide:         true,
		ExitOnDisconnect:     true,
		PSButtonOpensGameBar: false,
		BatteryCapacityMah:   1560,
	}

	if err := SaveTo(path, want); err != nil {
		t.Fatalf("SaveTo failed: %v", err)
	}
	got := LoadFrom(path)
	if got != want {
		t.Fatalf("LoadFrom = %+v, want %+v", got, want)
	}
}

func TestConfigLegacyDefaultsAutoShowHideTrue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"opacity_percent":90}`), 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	got := LoadFrom(path)
	if !got.AutoShowHide {
		t.Fatalf("expected legacy config to default AutoShowHide=true")
	}
	if !got.PSButtonOpensGameBar {
		t.Fatalf("expected legacy config to default PSButtonOpensGameBar=true")
	}
	if got.OpacityPercent != 90 {
		t.Fatalf("expected OpacityPercent=90, got %d", got.OpacityPercent)
	}
}
