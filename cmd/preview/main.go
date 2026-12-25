package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"dualsense-battery-widget/internal/dualsense"
	"dualsense-battery-widget/internal/ui"
)

func main() {
	outDir := "preview_out"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		panic(err)
	}

	// Render a composite showcase sheet on a simulated Windows 11 dark-blue wallpaper
	// showing Standard & Compact states including live charging wattage, rate, and ETA.
	sheet := image.NewRGBA(image.Rect(0, 0, 1080, 680))
	for y := 0; y < 680; y++ {
		for x := 0; x < 1080; x++ {
			t := float64(x+y) / 1760.0
			r := uint8(18 + t*22)
			g := uint8(26 + t*34)
			b := uint8(46 + t*52)
			sheet.SetRGBA(x, y, color.RGBA{r, g, b, 255})
		}
	}

	samples := []struct {
		x, y    int
		compact bool
		state   dualsense.ControllerState
	}{
		{
			x: 40, y: 36, compact: false,
			state: dualsense.ControllerState{
				Connected: true, ProductName: "DualSense", BoardRevision: "BDM-010",
				Transport: dualsense.TransportUSB, BatteryPercent: 65, ChargeState: dualsense.ChargeCharging,
				Charging: dualsense.ChargingMetrics{
					Active: true, Measured: true, RatePctPerHour: 48.0, Watts: 3.2, TimeToFull: 52 * time.Minute, BatteryWh: 5.7,
				},
			},
		},
		{
			x: 540, y: 36, compact: false,
			state: dualsense.ControllerState{
				Connected: true, ProductName: "DualSense", BoardRevision: "BDM-010",
				Transport: dualsense.TransportUSB, BatteryPercent: 35, ChargeState: dualsense.ChargeCharging,
				Charging: dualsense.ChargingMetrics{
					Active: true, Measured: false, RatePctPerHour: 38.0, Watts: 2.6, TimeToFull: 115 * time.Minute, BatteryWh: 5.7,
				},
			},
		},
		{
			x: 40, y: 310, compact: false,
			state: dualsense.ControllerState{
				Connected: true, ProductName: "DualSense", BoardRevision: "BDM-010",
				Transport: dualsense.TransportBluetooth, BatteryPercent: 85, ChargeState: dualsense.ChargeDischarging,
			},
		},
		{
			x: 540, y: 310, compact: false,
			state: dualsense.ControllerState{
				Connected: true, ProductName: "DualSense", BoardRevision: "BDM-010",
				Transport: dualsense.TransportBluetooth, BatteryPercent: 15, ChargeState: dualsense.ChargeDischarging,
			},
		},
		{
			x: 40, y: 530, compact: true,
			state: dualsense.ControllerState{
				Connected: true, ProductName: "DualSense", BoardRevision: "BDM-010",
				Transport: dualsense.TransportUSB, BatteryPercent: 65, ChargeState: dualsense.ChargeCharging,
				Charging: dualsense.ChargingMetrics{
					Active: true, Measured: true, RatePctPerHour: 48.0, Watts: 3.2, TimeToFull: 52 * time.Minute, BatteryWh: 5.7,
				},
			},
		},
		{
			x: 430, y: 530, compact: true,
			state: dualsense.ControllerState{
				Connected: true, ProductName: "DualSense", BoardRevision: "BDM-010",
				Transport: dualsense.TransportBluetooth, BatteryPercent: 85, ChargeState: dualsense.ChargeDischarging,
			},
		},
		{
			x: 730, y: 530, compact: true,
			state: dualsense.ControllerState{
				Connected: true, ProductName: "DualSense", BoardRevision: "BDM-010",
				Transport: dualsense.TransportBluetooth, BatteryPercent: 15, ChargeState: dualsense.ChargeDischarging,
			},
		},
	}

	for _, smp := range samples {
		wImg := ui.RenderWidget(smp.state, smp.compact, 1.5, 95, nil)
		dstRect := image.Rect(smp.x, smp.y, smp.x+wImg.Bounds().Dx(), smp.y+wImg.Bounds().Dy())
		draw.Draw(sheet, dstRect, wImg, image.Point{}, draw.Over)
	}

	outPath := filepath.Join(outDir, "widget_preview.png")
	f, err := os.Create(outPath)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, sheet); err != nil {
		panic(err)
	}
	fmt.Println("Saved preview to", outPath)
}
