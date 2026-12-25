package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"dualsense-battery-widget/internal/dualsense"
)

// TextAlign controls horizontal text alignment inside a bounding box.
type TextAlign int

const (
	AlignLeft TextAlign = iota
	AlignCenter
	AlignRight
)

// TextStyle describes font rendering attributes.
type TextStyle struct {
	SizePx float64
	Bold   bool
	Color  color.NRGBA
	Align  TextAlign
}

// TextPainter draws anti-aliased text onto a premultiplied RGBA canvas.
// On Windows, this uses native Segoe UI via GDI; on Linux/tests, it uses a clean fallback font.
type TextPainter interface {
	DrawText(dst *image.RGBA, x, y, w, h int, text string, style TextStyle)
}

// Logical widget dimensions (at 96 DPI / scale 1.0).
const (
	ShadowPadLogical = 8

	StandardCardW         = 284
	StandardCardH         = 100
	StandardChargingCardH = 142
	StandardWinW          = StandardCardW + ShadowPadLogical*2
	StandardWinH          = StandardCardH + ShadowPadLogical*2
	StandardChargingWinH  = StandardChargingCardH + ShadowPadLogical*2

	CompactCardW         = 168
	CompactChargingCardW = 228
	CompactCardH         = 44
	CompactWinW          = CompactCardW + ShadowPadLogical*2
	CompactChargingWinW  = CompactChargingCardW + ShadowPadLogical*2
	CompactWinH          = CompactCardH + ShadowPadLogical*2
)

// LogicalSize returns the total window width & height in logical pixels (including shadow margin).
func LogicalSize(compact bool, charging bool) (int, int) {
	if compact {
		if charging {
			return CompactChargingWinW, CompactWinH
		}
		return CompactWinW, CompactWinH
	}
	if charging {
		return StandardWinW, StandardChargingWinH
	}
	return StandardWinW, StandardWinH
}

// ScaledSize returns the physical pixel dimensions for a given DPI scale factor.
func ScaledSize(compact bool, charging bool, scale float64) (int, int) {
	if scale < 0.5 {
		scale = 1.0
	}
	lw, lh := LogicalSize(compact, charging)
	return int(math.Round(float64(lw) * scale)), int(math.Round(float64(lh) * scale))
}

type palette struct {
	accent      color.NRGBA
	barStart    color.NRGBA
	barEnd      color.NRGBA
	lightbar    color.NRGBA
	percentText color.NRGBA
	dotColor    color.NRGBA
}

func paletteForState(st dualsense.ControllerState) palette {
	if !st.Connected {
		return palette{
			accent:      color.NRGBA{100, 116, 139, 255},
			barStart:    color.NRGBA{71, 85, 105, 255},
			barEnd:      color.NRGBA{100, 116, 139, 255},
			lightbar:    color.NRGBA{100, 116, 139, 180},
			percentText: color.NRGBA{148, 163, 184, 255},
			dotColor:    color.NRGBA{100, 116, 139, 255},
		}
	}
	if st.ChargeState.IsError() {
		return palette{
			accent:      color.NRGBA{239, 68, 68, 255},
			barStart:    color.NRGBA{220, 38, 38, 255},
			barEnd:      color.NRGBA{248, 113, 113, 255},
			lightbar:    color.NRGBA{248, 113, 113, 255},
			percentText: color.NRGBA{252, 165, 165, 255},
			dotColor:    color.NRGBA{239, 68, 68, 255},
		}
	}
	if st.ChargeState == dualsense.ChargeCharging {
		return palette{
			accent:      color.NRGBA{56, 189, 248, 255},
			barStart:    color.NRGBA{14, 165, 233, 255},
			barEnd:      color.NRGBA{56, 224, 255, 255},
			lightbar:    color.NRGBA{56, 189, 248, 255},
			percentText: color.NRGBA{240, 249, 255, 255},
			dotColor:    color.NRGBA{56, 189, 248, 255},
		}
	}
	if st.ChargeState == dualsense.ChargeFull || st.BatteryPercent >= 55 {
		return palette{
			accent:      color.NRGBA{0, 112, 209, 255}, // Classic PlayStation Blue
			barStart:    color.NRGBA{16, 185, 129, 255},
			barEnd:      color.NRGBA{52, 211, 153, 255},
			lightbar:    color.NRGBA{56, 152, 255, 255},
			percentText: color.NRGBA{248, 250, 252, 255},
			dotColor:    color.NRGBA{52, 211, 153, 255},
		}
	}
	if st.BatteryPercent > 20 {
		return palette{
			accent:      color.NRGBA{245, 158, 11, 255},
			barStart:    color.NRGBA{217, 119, 6, 255},
			barEnd:      color.NRGBA{251, 191, 36, 255},
			lightbar:    color.NRGBA{251, 191, 36, 255},
			percentText: color.NRGBA{254, 243, 199, 255},
			dotColor:    color.NRGBA{251, 191, 36, 255},
		}
	}
	// Low battery (<= 20%)
	return palette{
		accent:      color.NRGBA{239, 68, 68, 255},
		barStart:    color.NRGBA{220, 38, 38, 255},
		barEnd:      color.NRGBA{248, 113, 113, 255},
		lightbar:    color.NRGBA{248, 113, 113, 255},
		percentText: color.NRGBA{254, 202, 202, 255},
		dotColor:    color.NRGBA{239, 68, 68, 255},
	}
}

// HasChargingStrip reports whether the widget should display the expanded charging telemetry strip.
func HasChargingStrip(st dualsense.ControllerState) bool {
	return st.Connected && st.Charging.Active && st.ChargeState == dualsense.ChargeCharging
}

// RenderWidget renders the desktop widget into a premultiplied RGBA image.
// opacityPercent should be 50..100.
func RenderWidget(st dualsense.ControllerState, compact bool, scale float64, opacityPercent int, painter TextPainter) *image.RGBA {
	if scale < 0.5 {
		scale = 1.0
	}
	if opacityPercent < 50 {
		opacityPercent = 50
	}
	if opacityPercent > 100 {
		opacityPercent = 100
	}
	if painter == nil {
		painter = FallbackTextPainter{}
	}

	charging := HasChargingStrip(st)
	w, h := ScaledSize(compact, charging, scale)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	pal := paletteForState(st)
	alphaMul := float64(opacityPercent) / 100.0

	if compact {
		renderCompact(img, st, pal, scale, alphaMul, painter)
	} else {
		renderStandard(img, st, pal, scale, alphaMul, painter)
	}
	return img
}

func renderStandard(img *image.RGBA, st dualsense.ControllerState, pal palette, s, alphaMul float64, painter TextPainter) {
	showCharging := HasChargingStrip(st)
	pad := float64(ShadowPadLogical) * s
	cardX := pad
	cardY := pad
	cardW := float64(StandardCardW) * s
	cardH := float64(StandardCardH) * s
	if showCharging {
		cardH = float64(StandardChargingCardH) * s
	}
	radius := 16.0 * s

	// 1. Soft drop shadow + dark frosted glass card + luminous top accent rim.
	drawCardSurface(img, cardX, cardY, cardW, cardH, radius, pal.accent, s, alphaMul)

	// 2. Left controller badge (44x44 rounded squircle).
	badgeX := cardX + 14*s
	badgeY := cardY + 14*s
	badgeSize := 44 * s
	drawRoundedRect(img, badgeX, badgeY, badgeSize, badgeSize, 12*s,
		color.NRGBA{24, 30, 44, uint8(230 * alphaMul)},
		color.NRGBA{255, 255, 255, uint8(22 * alphaMul)}, 1.0*s)

	// Subtle glow behind DualSense icon matching lightbar color.
	drawRadialGlow(img, badgeX+badgeSize*0.5, badgeY+badgeSize*0.46, badgeSize*0.48,
		color.NRGBA{pal.lightbar.R, pal.lightbar.G, pal.lightbar.B, uint8(42 * alphaMul)})

	// DualSense controller silhouette inside badge.
	drawDualSenseIcon(img, badgeX+badgeSize*0.5, badgeY+badgeSize*0.52, 1.0*s, pal.lightbar, st.Connected, alphaMul)

	// 3. Title ("DualSense") + BDM-010 / model tag.
	contentX := badgeX + badgeSize + 12*s
	rightEdge := cardX + cardW - 14*s

	title := st.ProductName
	if title == "" {
		title = "DualSense"
	}
	painter.DrawText(img,
		int(math.Round(contentX)), int(math.Round(cardY+13*s)),
		int(math.Round(135*s)), int(math.Round(22*s)),
		title,
		TextStyle{
			SizePx: 14.5 * s,
			Bold:   true,
			Color:  scaleAlpha(color.NRGBA{241, 245, 249, 255}, alphaMul),
			Align:  AlignLeft,
		},
	)

	// Sub-badge: BDM-010 (or PS5 / Standby).
	subTag := "PS5 Controller"
	if !st.Connected {
		subTag = "Not Connected"
	} else if st.BoardRevision != "" {
		subTag = st.BoardRevision
	}
	painter.DrawText(img,
		int(math.Round(contentX)), int(math.Round(cardY+33*s)),
		int(math.Round(135*s)), int(math.Round(18*s)),
		subTag,
		TextStyle{
			SizePx: 11.0 * s,
			Bold:   false,
			Color:  scaleAlpha(color.NRGBA{148, 163, 184, 255}, alphaMul),
			Align:  AlignLeft,
		},
	)

	// 4. Right side: Big battery percentage + optional charging lightning bolt.
	pctText := "--"
	if st.Connected && !st.ChargeState.IsError() {
		pctText = fmt.Sprintf("%d%%", st.BatteryPercent)
	} else if st.Connected && st.ChargeState.IsError() {
		pctText = "ERR"
	}

	pctW := 78 * s
	pctX := rightEdge - pctW
	if st.Connected && st.ChargeState == dualsense.ChargeCharging {
		// Hug the percentage tightly whether displaying 2-digit ("65%") or 3-digit ("100%").
		boltOffset := 52.0 * s
		if len(pctText) >= 4 {
			boltOffset = 68.0 * s
		} else if len(pctText) <= 2 {
			boltOffset = 38.0 * s
		}
		drawLightningBolt(img, rightEdge-boltOffset-8*s, cardY+29*s, 1.0*s, scaleAlpha(pal.accent, alphaMul))
	}

	painter.DrawText(img,
		int(math.Round(pctX)), int(math.Round(cardY+12*s)),
		int(math.Round(pctW)), int(math.Round(36*s)),
		pctText,
		TextStyle{
			SizePx: 25.0 * s,
			Bold:   true,
			Color:  scaleAlpha(pal.percentText, alphaMul),
			Align:  AlignRight,
		},
	)

	// 5. Battery progress bar track (full width of card content).
	barX := cardX + 14*s
	barY := cardY + 67*s
	barW := cardW - 28*s
	barH := 8.0 * s
	drawBatteryBar(img, barX, barY, barW, barH, st, pal, s, alphaMul)

	// 6. Footer status row (left: status dot + connection/charging state, right: transport pill).
	dotX := barX + 4*s
	dotY := cardY + 86.5*s
	drawCircle(img, dotX, dotY, 3.0*s, scaleAlpha(pal.dotColor, alphaMul))

	footerLeft := "Waiting for DualSense..."
	if st.Connected {
		footerLeft = st.ChargeState.String()
		if showCharging {
			if st.Charging.Measured {
				footerLeft = "Charging - Live"
			} else {
				footerLeft = "Charging - Est."
			}
		}
		if st.ErrorMessage != "" && st.BatteryPercent == 0 {
			footerLeft = "Reading telemetry..."
		}
	}
	painter.DrawText(img,
		int(math.Round(barX+12*s)), int(math.Round(cardY+79*s)),
		int(math.Round(165*s)), int(math.Round(16*s)),
		footerLeft,
		TextStyle{
			SizePx: 10.5 * s,
			Bold:   false,
			Color:  scaleAlpha(color.NRGBA{186, 198, 214, 255}, alphaMul),
			Align:  AlignLeft,
		},
	)

	if st.Connected {
		connLabel := string(st.Transport)
		if st.Transport == dualsense.TransportUSB {
			connLabel = "USB-C"
		}
		pillW := 70 * s
		pillH := 16 * s
		pillX := rightEdge - pillW
		pillY := cardY + 78.5*s
		drawRoundedRect(img, pillX, pillY, pillW, pillH, pillH*0.5,
			color.NRGBA{30, 41, 59, uint8(205 * alphaMul)},
			color.NRGBA{pal.accent.R, pal.accent.G, pal.accent.B, uint8(95 * alphaMul)}, 0.9*s)
		painter.DrawText(img,
			int(math.Round(pillX)), int(math.Round(pillY+0.5*s)),
			int(math.Round(pillW)), int(math.Round(pillH)),
			connLabel,
			TextStyle{
				SizePx: 9.5 * s,
				Bold:   true,
				Color:  scaleAlpha(color.NRGBA{203, 213, 225, 255}, alphaMul),
				Align:  AlignCenter,
			},
		)
	}

	// 7. Charging Telemetry Strip (Wattage | Charging Rate | Time to Full).
	if showCharging {
		stripY := cardY + 101*s
		tileH := 31 * s
		gap := 6.0 * s
		tileW := (barW - gap*2) / 3.0

		tiles := [3]struct {
			label string
			value string
		}{
			{"POWER", st.Charging.FormatWatts()},
			{"RATE", st.Charging.FormatRate()},
			{"FULL IN", st.Charging.FormatETA()},
		}

		tileBg := color.NRGBA{17, 27, 42, uint8(225 * alphaMul)}
		tileBorder := color.NRGBA{pal.accent.R, pal.accent.G, pal.accent.B, uint8(62 * alphaMul)}
		labelCol := scaleAlpha(color.NRGBA{125, 165, 200, 255}, alphaMul)
		valCol := scaleAlpha(color.NRGBA{236, 248, 255, 255}, alphaMul)

		for i, t := range tiles {
			tx := barX + float64(i)*(tileW+gap)
			drawRoundedRect(img, tx, stripY, tileW, tileH, 8*s, tileBg, tileBorder, 0.85*s)
			painter.DrawText(img,
				int(math.Round(tx+2*s)), int(math.Round(stripY+2.5*s)),
				int(math.Round(tileW-4*s)), int(math.Round(11*s)),
				t.label,
				TextStyle{
					SizePx: 7.5 * s,
					Bold:   true,
					Color:  labelCol,
					Align:  AlignCenter,
				},
			)
			painter.DrawText(img,
				int(math.Round(tx+2*s)), int(math.Round(stripY+13.5*s)),
				int(math.Round(tileW-4*s)), int(math.Round(15*s)),
				t.value,
				TextStyle{
					SizePx: 11.5 * s,
					Bold:   true,
					Color:  valCol,
					Align:  AlignCenter,
				},
			)
		}
	}
}

func renderCompact(img *image.RGBA, st dualsense.ControllerState, pal palette, s, alphaMul float64, painter TextPainter) {
	showCharging := HasChargingStrip(st)
	pad := float64(ShadowPadLogical) * s
	cardX := pad
	cardY := pad
	cardW := float64(CompactCardW) * s
	if showCharging {
		cardW = float64(CompactChargingCardW) * s
	}
	cardH := float64(CompactCardH) * s
	radius := cardH * 0.5 // True pill shape

	drawCardSurface(img, cardX, cardY, cardW, cardH, radius, pal.accent, s, alphaMul)

	// Mini DualSense icon on the left.
	iconCX := cardX + 24*s
	iconCY := cardY + cardH*0.51
	drawDualSenseIcon(img, iconCX, iconCY, 0.72*s, pal.lightbar, st.Connected, alphaMul)

	// Compact battery bar in the middle.
	barX := cardX + 46*s
	barY := cardY + (cardH-7*s)*0.5
	barW := 56 * s
	if showCharging {
		barW = 46 * s
	}
	barH := 7.0 * s
	drawBatteryBar(img, barX, barY, barW, barH, st, pal, s, alphaMul)

	// Percentage label.
	pctText := "--"
	if st.Connected && !st.ChargeState.IsError() {
		pctText = fmt.Sprintf("%d%%", st.BatteryPercent)
	} else if st.Connected && st.ChargeState.IsError() {
		pctText = "ERR"
	}

	if showCharging {
		drawLightningBolt(img, barX+barW+9*s, cardY+cardH*0.5, 0.78*s, scaleAlpha(pal.accent, alphaMul))

		painter.DrawText(img,
			int(math.Round(barX+barW+13*s)), int(math.Round(cardY+11*s)),
			int(math.Round(42*s)), int(math.Round(22*s)),
			pctText,
			TextStyle{
				SizePx: 14.0 * s,
				Bold:   true,
				Color:  scaleAlpha(pal.percentText, alphaMul),
				Align:  AlignRight,
			},
		)

		// Subtle vertical divider + stacked wattage & time-to-full on right of pill.
		divX := barX + barW + 61*s
		drawFilledRect(img, divX, cardY+10*s, 1.0*s, cardH-20*s,
			color.NRGBA{pal.accent.R, pal.accent.G, pal.accent.B, uint8(65 * alphaMul)})

		infoX := divX + 5*s
		infoW := (cardX + cardW - 12*s) - infoX
		painter.DrawText(img,
			int(math.Round(infoX)), int(math.Round(cardY+7*s)),
			int(math.Round(infoW)), int(math.Round(14*s)),
			st.Charging.FormatWatts(),
			TextStyle{
				SizePx: 10.0 * s,
				Bold:   true,
				Color:  scaleAlpha(color.NRGBA{125, 211, 252, 255}, alphaMul),
				Align:  AlignCenter,
			},
		)
		painter.DrawText(img,
			int(math.Round(infoX)), int(math.Round(cardY+22*s)),
			int(math.Round(infoW)), int(math.Round(14*s)),
			st.Charging.FormatETA(),
			TextStyle{
				SizePx: 9.5 * s,
				Bold:   false,
				Color:  scaleAlpha(color.NRGBA{203, 213, 225, 255}, alphaMul),
				Align:  AlignCenter,
			},
		)
		return
	}

	painter.DrawText(img,
		int(math.Round(cardX+108*s)), int(math.Round(cardY+11*s)),
		int(math.Round(48*s)), int(math.Round(24*s)),
		pctText,
		TextStyle{
			SizePx: 14.5 * s,
			Bold:   true,
			Color:  scaleAlpha(pal.percentText, alphaMul),
			Align:  AlignRight,
		},
	)
}

func drawCardSurface(img *image.RGBA, x, y, w, h, r float64, accent color.NRGBA, s, alphaMul float64) {
	bounds := img.Bounds()
	cx := x + w*0.5
	cy := y + h*0.5
	hw := w * 0.5
	hh := h * 0.5

	shadowSpread := 7.5 * s
	shadowOffsetY := 2.2 * s
	borderWidth := 1.15 * s

	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		fy := float64(py) + 0.5
		for px := bounds.Min.X; px < bounds.Max.X; px++ {
			fx := float64(px) + 0.5

			// Signed distance to rounded card.
			d := sdRoundedBox(fx-cx, fy-cy, hw, hh, r)

			// Drop shadow outside card.
			if d > -0.5 {
				sdShadow := sdRoundedBox(fx-cx, fy-(cy+shadowOffsetY), hw, hh, r)
				if sdShadow > 0 && sdShadow < shadowSpread {
					t := 1.0 - (sdShadow / shadowSpread)
					shAlpha := uint8(math.Round(t * t * 92.0 * alphaMul))
					if shAlpha > 0 {
						blendPixel(img, px, py, color.NRGBA{0, 0, 0, shAlpha})
					}
				}
			}

			// Anti-aliased card fill coverage.
			cov := clamp01(0.5 - d)
			if cov <= 0 {
				continue
			}

			// Vertical dark obsidian glass gradient.
			vt := clamp01((fy - y) / h)
			bgR := lerp(19, 11, vt)
			bgG := lerp(24, 15, vt)
			bgB := lerp(36, 23, vt)

			// Subtle PlayStation accent wash near top-left edge.
			glowDist := math.Hypot((fx-(x+w*0.28))/(w*0.55), (fy-y)/(h*0.75))
			if glowDist < 1.0 {
				gt := (1.0 - glowDist) * (1.0 - glowDist) * 0.14
				bgR = lerp(bgR, float64(accent.R), gt)
				bgG = lerp(bgG, float64(accent.G), gt)
				bgB = lerp(bgB, float64(accent.B), gt)
			}

			baseA := 238.0 * alphaMul * cov
			blendPixel(img, px, py, color.NRGBA{
				R: uint8(clamp255(bgR)),
				G: uint8(clamp255(bgG)),
				B: uint8(clamp255(bgB)),
				A: uint8(clamp255(baseA)),
			})

			// Crisp luminous 1px inner border.
			if d > -borderWidth-0.8 && d < 0.8 {
				innerCov := clamp01(0.5 - d) * clamp01(d+borderWidth+0.5)
				if innerCov > 0 {
					// Brighter top rim with subtle accent tint.
					topBias := clamp01(1.0 - vt*1.6)
					br := lerp(148, lerp(255, float64(accent.R), 0.35), topBias)
					bg := lerp(163, lerp(255, float64(accent.G), 0.35), topBias)
					bb := lerp(184, lerp(255, float64(accent.B), 0.35), topBias)
					ba := lerp(34, 72, topBias) * alphaMul * innerCov
					blendPixel(img, px, py, color.NRGBA{
						R: uint8(clamp255(br)),
						G: uint8(clamp255(bg)),
						B: uint8(clamp255(bb)),
						A: uint8(clamp255(ba)),
					})
				}
			}
		}
	}
}

func drawBatteryBar(img *image.RGBA, x, y, w, h float64, st dualsense.ControllerState, pal palette, s, alphaMul float64) {
	r := h * 0.5
	// Track background.
	drawRoundedRect(img, x, y, w, h, r,
		color.NRGBA{30, 38, 54, uint8(230 * alphaMul)},
		color.NRGBA{255, 255, 255, uint8(16 * alphaMul)}, 0.8*s)

	pct := st.BatteryPercent
	if !st.Connected || st.ChargeState.IsError() {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	if pct > 0 {
		fillW := (w - 2*s) * (float64(pct) / 100.0)
		minW := h - 2*s
		if fillW < minW {
			fillW = minW
		}
		fx0 := x + 1*s
		fy0 := y + 1*s
		fh := h - 2*s
		fr := fh * 0.5

		// Smooth horizontal gradient fill.
		xMin := int(math.Floor(fx0 - 1))
		xMax := int(math.Ceil(fx0 + fillW + 1))
		yMin := int(math.Floor(fy0 - 1))
		yMax := int(math.Ceil(fy0 + fh + 1))
		cx := fx0 + fillW*0.5
		cy := fy0 + fh*0.5
		hw := fillW * 0.5
		hh := fh * 0.5

		for py := yMin; py <= yMax; py++ {
			fy := float64(py) + 0.5
			for px := xMin; px <= xMax; px++ {
				fx := float64(px) + 0.5
				d := sdRoundedBox(fx-cx, fy-cy, hw, hh, fr)
				cov := clamp01(0.5 - d)
				if cov <= 0 {
					continue
				}
				ht := clamp01((fx - fx0) / math.Max(w-2*s, 1))
				cr := lerp(float64(pal.barStart.R), float64(pal.barEnd.R), ht)
				cg := lerp(float64(pal.barStart.G), float64(pal.barEnd.G), ht)
				cb := lerp(float64(pal.barStart.B), float64(pal.barEnd.B), ht)

				// Subtle glossy highlight on upper half of bar.
				vt := clamp01((fy - fy0) / math.Max(fh, 1))
				if vt < 0.45 {
					hi := (0.45 - vt) * 0.35
					cr = lerp(cr, 255, hi)
					cg = lerp(cg, 255, hi)
					cb = lerp(cb, 255, hi)
				}

				blendPixel(img, px, py, color.NRGBA{
					R: uint8(clamp255(cr)),
					G: uint8(clamp255(cg)),
					B: uint8(clamp255(cb)),
					A: uint8(clamp255(250.0 * alphaMul * cov)),
				})
			}
		}
	}

	// Subtle 20% tick marks on standard bar so charge steps are easy to read at a glance.
	if w > 120*s {
		tickCol := color.NRGBA{11, 15, 23, uint8(95 * alphaMul)}
		for i := 1; i < 5; i++ {
			tx := x + w*(float64(i)/5.0)
			drawFilledRect(img, tx-0.5*s, y+1.2*s, 1.0*s, h-2.4*s, tickCol)
		}
	}
}

// drawDualSenseIcon draws a crisp, recognizable vector PlayStation 5 DualSense controller icon
// centered at (cx, cy) scaled by s.
func drawDualSenseIcon(img *image.RGBA, cx, cy, s float64, lightbar color.NRGBA, connected bool, alphaMul float64) {
	bodyColor := color.NRGBA{234, 240, 248, uint8(242 * alphaMul)}
	gripInner := color.NRGBA{24, 30, 44, uint8(245 * alphaMul)}
	touchpadCol := color.NRGBA{18, 24, 36, uint8(245 * alphaMul)}
	stickCol := color.NRGBA{46, 56, 76, uint8(255 * alphaMul)}
	stickRim := color.NRGBA{15, 20, 30, uint8(245 * alphaMul)}

	if !connected {
		bodyColor = color.NRGBA{120, 134, 154, uint8(200 * alphaMul)}
		stickCol = color.NRGBA{72, 84, 104, uint8(210 * alphaMul)}
	}

	// Draw DualSense body silhouette via smooth union of SDF primitives (body bridge + left/right swept handles).
	xMin := int(math.Floor(cx - 20*s))
	xMax := int(math.Ceil(cx + 20*s))
	yMin := int(math.Floor(cy - 14*s))
	yMax := int(math.Ceil(cy + 14*s))

	for py := yMin; py <= yMax; py++ {
		fy := (float64(py)+0.5 - cy) / s
		for px := xMin; px <= xMax; px++ {
			fx := (float64(px)+0.5 - cx) / s

			// Symmetric controller coordinates.
			ax := math.Abs(fx)

			// Upper horizontal shoulder bridge.
			dBridge := sdRoundedBox(ax, fy+2.4, 10.6, 4.6, 3.6)
			// Swept ergonomic DualSense grip legs.
			dGrip := sdCapsule(ax, fy, 8.8, -1.6, 12.6, 8.0, 3.35)
			// Smooth union for organic PS5 DualSense silhouette.
			dBody := smin(dBridge, dGrip, 2.2)

			cov := clamp01(0.5 - dBody*s)
			if cov <= 0 {
				continue
			}

			// Subtle vertical shading across the white DualSense shell.
			shade := clamp01((fy + 7.5) / 18.0)
			r := lerp(float64(bodyColor.R), float64(bodyColor.R)*0.82, shade)
			g := lerp(float64(bodyColor.G), float64(bodyColor.G)*0.84, shade)
			b := lerp(float64(bodyColor.B), float64(bodyColor.B)*0.88, shade)
			blendPixel(img, px, py, color.NRGBA{
				R: uint8(clamp255(r)),
				G: uint8(clamp255(g)),
				B: uint8(clamp255(b)),
				A: uint8(clamp255(float64(bodyColor.A) * cov)),
			})

			// Iconic black lower inner trim (two-tone DualSense front plate).
			dTrim := sdRoundedBox(ax, fy-2.2, 6.2, 2.7, 2.0)
			trimCov := clamp01(0.5-dTrim*s) * cov
			if trimCov > 0 {
				blendPixel(img, px, py, color.NRGBA{
					R: gripInner.R,
					G: gripInner.G,
					B: gripInner.B,
					A: uint8(clamp255(float64(gripInner.A) * trimCov)),
				})
			}

			// Central touchpad cutout.
			dTouch := sdRoundedBox(ax, fy+4.0, 4.3, 2.2, 0.9)
			touchCov := clamp01(0.5-dTouch*s) * cov
			if touchCov > 0 {
				blendPixel(img, px, py, color.NRGBA{
					R: touchpadCol.R,
					G: touchpadCol.G,
					B: touchpadCol.B,
					A: uint8(clamp255(float64(touchpadCol.A) * touchCov)),
				})
			}

			// Glowing DualSense lightbar accents flanking the touchpad!
			dLightbar := sdCapsule(ax, fy, 4.8, -5.8, 5.4, -2.0, 0.55)
			lbCov := clamp01(0.5-dLightbar*s) * cov
			if lbCov > 0 {
				blendPixel(img, px, py, color.NRGBA{
					R: lightbar.R,
					G: lightbar.G,
					B: lightbar.B,
					A: uint8(clamp255(float64(lightbar.A) * alphaMul * lbCov)),
				})
			}
		}
	}

	// Symmetric DualSense thumbsticks.
	for _, sign := range []float64{-1, 1} {
		sx := cx + sign*4.2*s
		sy := cy + 1.8*s
		drawCircle(img, sx, sy, 2.35*s, stickRim)
		drawCircle(img, sx, sy, 1.55*s, stickCol)
	}

	// Subtle face button & D-pad dots on left/right shoulders.
	dotCol := color.NRGBA{100, 116, 139, uint8(190 * alphaMul)}
	// Left D-pad cross dots.
	drawCircle(img, cx-9.0*s, cy-2.2*s, 0.85*s, dotCol)
	// Right face buttons cluster.
	drawCircle(img, cx+9.0*s, cy-3.5*s, 0.65*s, dotCol)
	drawCircle(img, cx+9.0*s, cy-0.9*s, 0.65*s, dotCol)
	drawCircle(img, cx+7.7*s, cy-2.2*s, 0.65*s, dotCol)
	drawCircle(img, cx+10.3*s, cy-2.2*s, 0.65*s, dotCol)
}

func drawLightningBolt(img *image.RGBA, cx, cy, s float64, c color.NRGBA) {
	// Two sharp triangles forming a clean charging bolt.
	pts1 := [3][2]float64{
		{cx + 1.4*s, cy - 6.5*s},
		{cx - 4.0*s, cy + 0.6*s},
		{cx + 0.5*s, cy + 0.6*s},
	}
	pts2 := [3][2]float64{
		{cx - 1.4*s, cy + 6.5*s},
		{cx + 4.0*s, cy - 0.6*s},
		{cx - 0.5*s, cy - 0.6*s},
	}
	drawTriangleAA(img, pts1, c)
	drawTriangleAA(img, pts2, c)
}

func drawTriangleAA(img *image.RGBA, p [3][2]float64, c color.NRGBA) {
	minX := int(math.Floor(math.Min(p[0][0], math.Min(p[1][0], p[2][0])))) - 1
	maxX := int(math.Ceil(math.Max(p[0][0], math.Max(p[1][0], p[2][0])))) + 1
	minY := int(math.Floor(math.Min(p[0][1], math.Min(p[1][1], p[2][1])))) - 1
	maxY := int(math.Ceil(math.Max(p[0][1], math.Max(p[1][1], p[2][1])))) + 1

	// 4x4 supersampling for crisp edges.
	const sub = 4
	const invSub = 1.0 / float64(sub)
	const invTotal = 1.0 / float64(sub*sub)

	for py := minY; py <= maxY; py++ {
		for px := minX; px <= maxX; px++ {
			hits := 0
			for sy := 0; sy < sub; sy++ {
				fy := float64(py) + (float64(sy)+0.5)*invSub
				for sx := 0; sx < sub; sx++ {
					fx := float64(px) + (float64(sx)+0.5)*invSub
					if pointInTriangle(fx, fy, p[0], p[1], p[2]) {
						hits++
					}
				}
			}
			if hits > 0 {
				a := uint8(math.Round(float64(c.A) * float64(hits) * invTotal))
				blendPixel(img, px, py, color.NRGBA{c.R, c.G, c.B, a})
			}
		}
	}
}

func pointInTriangle(px, py float64, a, b, c [2]float64) bool {
	d1 := (px-b[0])*(a[1]-b[1]) - (a[0]-b[0])*(py-b[1])
	d2 := (px-c[0])*(b[1]-c[1]) - (b[0]-c[0])*(py-c[1])
	d3 := (px-a[0])*(c[1]-a[1]) - (c[0]-a[0])*(py-a[1])
	hasNeg := (d1 < 0) || (d2 < 0) || (d3 < 0)
	hasPos := (d1 > 0) || (d2 > 0) || (d3 > 0)
	return !(hasNeg && hasPos)
}

func drawRoundedRect(img *image.RGBA, x, y, w, h, r float64, fill, border color.NRGBA, borderW float64) {
	cx := x + w*0.5
	cy := y + h*0.5
	hw := w * 0.5
	hh := h * 0.5
	xMin := int(math.Floor(x - 1))
	xMax := int(math.Ceil(x + w + 1))
	yMin := int(math.Floor(y - 1))
	yMax := int(math.Ceil(y + h + 1))

	for py := yMin; py <= yMax; py++ {
		fy := float64(py) + 0.5
		for px := xMin; px <= xMax; px++ {
			fx := float64(px) + 0.5
			d := sdRoundedBox(fx-cx, fy-cy, hw, hh, r)
			cov := clamp01(0.5 - d)
			if cov <= 0 {
				continue
			}
			if fill.A > 0 {
				blendPixel(img, px, py, color.NRGBA{fill.R, fill.G, fill.B, uint8(clamp255(float64(fill.A) * cov))})
			}
			if border.A > 0 && borderW > 0 {
				bCov := cov * clamp01(d+borderW+0.5)
				if bCov > 0 {
					blendPixel(img, px, py, color.NRGBA{border.R, border.G, border.B, uint8(clamp255(float64(border.A) * bCov))})
				}
			}
		}
	}
}

func drawFilledRect(img *image.RGBA, x, y, w, h float64, c color.NRGBA) {
	xMin := int(math.Floor(x))
	xMax := int(math.Ceil(x + w))
	yMin := int(math.Floor(y))
	yMax := int(math.Ceil(y + h))
	for py := yMin; py < yMax; py++ {
		for px := xMin; px < xMax; px++ {
			blendPixel(img, px, py, c)
		}
	}
}

func drawCircle(img *image.RGBA, cx, cy, r float64, c color.NRGBA) {
	xMin := int(math.Floor(cx - r - 1))
	xMax := int(math.Ceil(cx + r + 1))
	yMin := int(math.Floor(cy - r - 1))
	yMax := int(math.Ceil(cy + r + 1))
	for py := yMin; py <= yMax; py++ {
		fy := float64(py) + 0.5
		for px := xMin; px <= xMax; px++ {
			fx := float64(px) + 0.5
			d := math.Hypot(fx-cx, fy-cy) - r
			cov := clamp01(0.5 - d)
			if cov > 0 {
				blendPixel(img, px, py, color.NRGBA{c.R, c.G, c.B, uint8(clamp255(float64(c.A) * cov))})
			}
		}
	}
}

func drawRadialGlow(img *image.RGBA, cx, cy, r float64, c color.NRGBA) {
	xMin := int(math.Floor(cx - r))
	xMax := int(math.Ceil(cx + r))
	yMin := int(math.Floor(cy - r))
	yMax := int(math.Ceil(cy + r))
	for py := yMin; py <= yMax; py++ {
		fy := float64(py) + 0.5
		for px := xMin; px <= xMax; px++ {
			fx := float64(px) + 0.5
			dist := math.Hypot(fx-cx, fy-cy)
			if dist >= r {
				continue
			}
			t := 1.0 - dist/r
			a := uint8(clamp255(float64(c.A) * t * t))
			if a > 0 {
				blendPixel(img, px, py, color.NRGBA{c.R, c.G, c.B, a})
			}
		}
	}
}

// sdRoundedBox returns the signed distance from (px, py) to a centered rounded box of half-extents (bx, by) and corner radius r.
func sdRoundedBox(px, py, bx, by, r float64) float64 {
	qx := math.Abs(px) - (bx - r)
	qy := math.Abs(py) - (by - r)
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - r
}

func sdCapsule(px, py, ax, ay, bx, by, r float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	h := 0.0
	if denom > 0 {
		h = clamp01((pax*bax + pay*bay) / denom)
	}
	return math.Hypot(pax-bax*h, pay-bay*h) - r
}

func smin(a, b, k float64) float64 {
	h := clamp01(0.5 + 0.5*(b-a)/k)
	return lerp(b, a, h) - k*h*(1.0-h)
}

// BlendPremul composites a non-premultiplied source color over a premultiplied *image.RGBA pixel.
func BlendPremul(img *image.RGBA, x, y int, src color.NRGBA) {
	blendPixel(img, x, y, src)
}

func blendPixel(img *image.RGBA, x, y int, src color.NRGBA) {
	if src.A == 0 {
		return
	}
	if !image.Pt(x, y).In(img.Rect) {
		return
	}
	off := img.PixOffset(x, y)
	sa := float64(src.A) / 255.0
	invSa := 1.0 - sa

	sr := float64(src.R) * sa
	sg := float64(src.G) * sa
	sb := float64(src.B) * sa

	dr := float64(img.Pix[off+0])
	dg := float64(img.Pix[off+1])
	db := float64(img.Pix[off+2])
	da := float64(img.Pix[off+3])

	img.Pix[off+0] = uint8(clamp255(sr + dr*invSa))
	img.Pix[off+1] = uint8(clamp255(sg + dg*invSa))
	img.Pix[off+2] = uint8(clamp255(sb + db*invSa))
	img.Pix[off+3] = uint8(clamp255(float64(src.A) + da*invSa))
}

func scaleAlpha(c color.NRGBA, mul float64) color.NRGBA {
	c.A = uint8(clamp255(float64(c.A) * mul))
	return c
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clamp255(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return math.Round(v)
}
