package ui

import (
	"image"
	"image/color"
	"math"
)

// FallbackTextPainter draws clean geometric bitmap glyphs for non-Windows preview rendering and tests.
// On Windows, the app uses native Segoe UI via GDI (see window_windows.go).
type FallbackTextPainter struct{}

// 5x7 crisp bitmap font for ASCII characters used in widget previews.
var glyph5x7 = map[rune][7]string{
	' ': {"     ", "     ", "     ", "     ", "     ", "     ", "     "},
	'-': {"     ", "     ", "     ", "#####", "     ", "     ", "     "},
	'+': {"     ", "  #  ", "  #  ", "#####", "  #  ", "  #  ", "     "},
	'~': {"     ", " ##  ", "#  ##", "  ## ", "     ", "     ", "     "},
	'/': {"    #", "   # ", "   # ", "  #  ", " #   ", " #   ", "#    "},
	'<': {"   # ", "  #  ", " #   ", "#    ", " #   ", "  #  ", "   # "},
	'.': {"     ", "     ", "     ", "     ", "     ", " ##  ", " ##  "},
	'%': {"##  #", "## # ", "  #  ", " #   ", "#  ##", "   ##", "     "},
	'0': {" ### ", "#   #", "#  ##", "# # #", "##  #", "#   #", " ### "},
	'1': {"  #  ", " ##  ", "  #  ", "  #  ", "  #  ", "  #  ", " ### "},
	'2': {" ### ", "#   #", "    #", "  ## ", " #   ", "#    ", "#####"},
	'3': {" ### ", "#   #", "    #", " ### ", "    #", "#   #", " ### "},
	'4': {"   # ", "  ## ", " # # ", "#  # ", "#####", "   # ", "   # "},
	'5': {"#####", "#    ", "#### ", "    #", "    #", "#   #", " ### "},
	'6': {" ### ", "#    ", "#### ", "#   #", "#   #", "#   #", " ### "},
	'7': {"#####", "    #", "   # ", "  #  ", "  #  ", "  #  ", "  #  "},
	'8': {" ### ", "#   #", "#   #", " ### ", "#   #", "#   #", " ### "},
	'9': {" ### ", "#   #", "#   #", " ####", "    #", "   # ", " ##  "},
	'A': {" ### ", "#   #", "#   #", "#####", "#   #", "#   #", "#   #"},
	'B': {"#### ", "#   #", "#   #", "#### ", "#   #", "#   #", "#### "},
	'C': {" ### ", "#   #", "#    ", "#    ", "#    ", "#   #", " ### "},
	'D': {"#### ", "#   #", "#   #", "#   #", "#   #", "#   #", "#### "},
	'E': {"#####", "#    ", "#    ", "#### ", "#    ", "#    ", "#####"},
	'F': {"#####", "#    ", "#    ", "#### ", "#    ", "#    ", "#    "},
	'G': {" ### ", "#   #", "#    ", "# ###", "#   #", "#   #", " ### "},
	'H': {"#   #", "#   #", "#   #", "#####", "#   #", "#   #", "#   #"},
	'I': {" ### ", "  #  ", "  #  ", "  #  ", "  #  ", "  #  ", " ### "},
	'L': {"#    ", "#    ", "#    ", "#    ", "#    ", "#    ", "#####"},
	'M': {"#   #", "## ##", "# # #", "#   #", "#   #", "#   #", "#   #"},
	'N': {"#   #", "##  #", "# # #", "#  ##", "#   #", "#   #", "#   #"},
	'O': {" ### ", "#   #", "#   #", "#   #", "#   #", "#   #", " ### "},
	'P': {"#### ", "#   #", "#   #", "#### ", "#    ", "#    ", "#    "},
	'R': {"#### ", "#   #", "#   #", "#### ", "# #  ", "#  # ", "#   #"},
	'S': {" ####", "#    ", "#    ", " ### ", "    #", "    #", "#### "},
	'T': {"#####", "  #  ", "  #  ", "  #  ", "  #  ", "  #  ", "  #  "},
	'U': {"#   #", "#   #", "#   #", "#   #", "#   #", "#   #", " ### "},
	'V': {"#   #", "#   #", "#   #", "#   #", "#   #", " # # ", "  #  "},
	'W': {"#   #", "#   #", "#   #", "# # #", "# # #", "## ##", "#   #"},
	'a': {"     ", "     ", " ### ", "    #", " ####", "#   #", " ####"},
	'b': {"#    ", "#    ", "#### ", "#   #", "#   #", "#   #", "#### "},
	'c': {"     ", "     ", " ### ", "#    ", "#    ", "#   #", " ### "},
	'd': {"    #", "    #", " ####", "#   #", "#   #", "#   #", " ####"},
	'e': {"     ", "     ", " ### ", "#   #", "#####", "#    ", " ### "},
	'f': {"  ## ", " #   ", "#### ", " #   ", " #   ", " #   ", " #   "},
	'g': {"     ", "     ", " ####", "#   #", " ####", "    #", " ### "},
	'h': {"#    ", "#    ", "#### ", "#   #", "#   #", "#   #", "#   #"},
	'i': {"  #  ", "     ", " ##  ", "  #  ", "  #  ", "  #  ", " ### "},
	'l': {" ##  ", "  #  ", "  #  ", "  #  ", "  #  ", "  #  ", " ### "},
	'm': {"     ", "     ", "## # ", "# # #", "# # #", "#   #", "#   #"},
	'n': {"     ", "     ", "#### ", "#   #", "#   #", "#   #", "#   #"},
	'o': {"     ", "     ", " ### ", "#   #", "#   #", "#   #", " ### "},
	'p': {"     ", "     ", "#### ", "#   #", "#### ", "#    ", "#    "},
	'r': {"     ", "     ", "# ## ", "##  #", "#    ", "#    ", "#    "},
	's': {"     ", "     ", " ####", "#    ", " ### ", "    #", "#### "},
	't': {" #   ", " #   ", "#### ", " #   ", " #   ", " #  #", "  ## "},
	'u': {"     ", "     ", "#   #", "#   #", "#   #", "#  ##", " ## #"},
	'v': {"     ", "     ", "#   #", "#   #", "#   #", " # # ", "  #  "},
	'w': {"     ", "     ", "#   #", "#   #", "# # #", "# # #", " # # "},
	'y': {"     ", "     ", "#   #", "#   #", " ####", "    #", " ### "},
}

func (FallbackTextPainter) DrawText(dst *image.RGBA, x, y, w, h int, text string, style TextStyle) {
	if text == "" {
		return
	}
	pixelScale := style.SizePx / 9.0
	if pixelScale < 1.0 {
		pixelScale = 1.0
	}
	charAdv := 6.0 * pixelScale
	runes := []rune(text)
	totalW := float64(len(runes))*charAdv - pixelScale
	glyphH := 7.0 * pixelScale

	startX := float64(x)
	switch style.Align {
	case AlignCenter:
		startX = float64(x) + (float64(w)-totalW)*0.5
	case AlignRight:
		startX = float64(x+w) - totalW
	}
	startY := float64(y) + (float64(h)-glyphH)*0.5

	for idx, r := range runes {
		g, ok := glyph5x7[r]
		if !ok {
			if r >= 'a' && r <= 'z' {
				g, ok = glyph5x7[r-'a'+'A']
			}
			if !ok {
				continue
			}
		}
		gx := startX + float64(idx)*charAdv
		for row := 0; row < 7; row++ {
			line := g[row]
			for col := 0; col < 5; col++ {
				if line[col] != '#' {
					continue
				}
				px0 := gx + float64(col)*pixelScale
				py0 := startY + float64(row)*pixelScale
				wCell := pixelScale
				if style.Bold {
					wCell *= 1.15
				}
				drawSoftRect(dst, px0, py0, wCell, pixelScale, style.Color)
			}
		}
	}
}

func drawSoftRect(dst *image.RGBA, x, y, w, h float64, c color.NRGBA) {
	xMin := int(math.Floor(x))
	xMax := int(math.Ceil(x + w))
	yMin := int(math.Floor(y))
	yMax := int(math.Ceil(y + h))
	for py := yMin; py < yMax; py++ {
		covY := math.Min(float64(py+1), y+h) - math.Max(float64(py), y)
		if covY <= 0 {
			continue
		}
		for px := xMin; px < xMax; px++ {
			covX := math.Min(float64(px+1), x+w) - math.Max(float64(px), x)
			if covX <= 0 {
				continue
			}
			a := uint8(clamp255(float64(c.A) * covX * covY))
			if a > 0 {
				blendPixel(dst, px, py, color.NRGBA{c.R, c.G, c.B, a})
			}
		}
	}
}
