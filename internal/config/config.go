package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings stores persistent user preferences for the desktop widget.
type Settings struct {
	PosX               int  `json:"pos_x"`
	PosY               int  `json:"pos_y"`
	HasPosition        bool `json:"has_position"`
	AlwaysOnTop        bool `json:"always_on_top"`
	CompactMode        bool `json:"compact_mode"`
	OpacityPercent     int  `json:"opacity_percent"`      // 50..100
	LowBatteryAlert    bool `json:"low_battery_alert"`
	AutoShowHide         bool `json:"auto_show_hide"`          // Auto-show widget on connect, hide on disconnect
	ExitOnDisconnect     bool `json:"exit_on_disconnect"`      // Exit process completely when controller disconnects
	PSButtonOpensGameBar bool `json:"ps_button_opens_gamebar"` // Open Xbox Game Bar via ms-gamingoverlay: on short PS tap
	BatteryCapacityMah   int  `json:"battery_capacity_mah"`    // 0 = auto (1560 mAh LIP1708 for DualSense, 1050 mAh for Edge)
}

// Default returns sensible out-of-the-box widget settings.
func Default() Settings {
	return Settings{
		AlwaysOnTop:          true,
		CompactMode:          false,
		OpacityPercent:       95,
		LowBatteryAlert:      true,
		AutoShowHide:         true,
		PSButtonOpensGameBar: true,
	}
}

// ConfigPath returns the path to the persistent config JSON file.
func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "DualSenseBatteryWidget", "config.json"), nil
}

// Load reads saved settings from disk, returning Default() if the file does not exist.
func Load() Settings {
	path, err := ConfigPath()
	if err != nil {
		return Default()
	}
	return LoadFrom(path)
}

// LoadFrom reads settings from an explicit path, falling back to Default() on error.
func LoadFrom(path string) Settings {
	def := Default()
	raw, err := os.ReadFile(path)
	if err != nil {
		return def
	}
	// Seed with defaults so newly added boolean fields (like AutoShowHide) keep their
	// default value when upgrading an older config.json that didn't contain them.
	s := def
	if err := json.Unmarshal(raw, &s); err != nil {
		return def
	}
	if s.OpacityPercent < 50 || s.OpacityPercent > 100 {
		s.OpacityPercent = def.OpacityPercent
	}
	return s
}

// Save persists settings to the default user config directory.
func Save(s Settings) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	return SaveTo(path, s)
}

// SaveTo persists settings atomically to path.
func SaveTo(path string, s Settings) error {
	if s.OpacityPercent < 50 {
		s.OpacityPercent = 50
	}
	if s.OpacityPercent > 100 {
		s.OpacityPercent = 100
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
