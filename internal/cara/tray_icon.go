package cara

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"gato-cero-go/internal/proto"
)

// CatPalette holds the full RGBA palette for a given coat + collar combination.
type CatPalette struct {
	Outline   [4]byte
	Fur       [4]byte
	Shade     [4]byte
	Patch     [4]byte
	Cream     [4]byte
	Pink      [4]byte
	Eye       [4]byte
	Collar    [4]byte
	Bell      [4]byte
	Fish      [4]byte
	FishDark  [4]byte
	IsCalico  bool
	IsSiamese bool
}

// BuildPalette constructs the full RGBA palette for any coat/collar combination.
func BuildPalette(coat proto.CoatPalette, collar proto.CollarColor) CatPalette {
	c := collarRGBA(collar)
	bell := [4]byte{0xf7, 0xd0, 0x52, 0xff}
	fish := [4]byte{0x8e, 0xc5, 0xe6, 0xff}
	fishDark := [4]byte{0x3f, 0x78, 0xa8, 0xff}

	switch coat {
	case proto.CoatPaletteNaranja:
		return CatPalette{
			Outline:   [4]byte{0x2b, 0x23, 0x20, 0xff},
			Fur:       [4]byte{0xf0, 0xa3, 0x5e, 0xff},
			Shade:     [4]byte{0xc9, 0x76, 0x3a, 0xff},
			Patch:     [4]byte{0xd9, 0x86, 0x43, 0xff},
			Cream:     [4]byte{0xff, 0xf4, 0xe6, 0xff},
			Pink:      [4]byte{0xf3, 0xa0, 0xad, 0xff},
			Eye:       [4]byte{0x3f, 0x9b, 0x6e, 0xff},
			Collar:    c,
			Bell:      bell,
			Fish:      fish,
			FishDark:  fishDark,
			IsCalico:  false,
			IsSiamese: false,
		}
	case proto.CoatPaletteTuxedo:
		return CatPalette{
			Outline:   [4]byte{0x14, 0x16, 0x1c, 0xff},
			Fur:       [4]byte{0x2f, 0x34, 0x40, 0xff},
			Shade:     [4]byte{0x1f, 0x23, 0x2c, 0xff},
			Patch:     [4]byte{0x26, 0x2b, 0x36, 0xff},
			Cream:     [4]byte{0xf7, 0xf9, 0xfc, 0xff},
			Pink:      [4]byte{0xed, 0x95, 0xa4, 0xff},
			Eye:       [4]byte{0xf0, 0xc4, 0x46, 0xff},
			Collar:    c,
			Bell:      bell,
			Fish:      fish,
			FishDark:  fishDark,
			IsCalico:  false,
			IsSiamese: false,
		}
	case proto.CoatPaletteSiames:
		return CatPalette{
			Outline:   [4]byte{0x33, 0x25, 0x1e, 0xff},
			Fur:       [4]byte{0xeb, 0xdc, 0xc8, 0xff},
			Shade:     [4]byte{0x6a, 0x4c, 0x3e, 0xff},
			Patch:     [4]byte{0x5b, 0x40, 0x33, 0xff},
			Cream:     [4]byte{0xfb, 0xf4, 0xea, 0xff},
			Pink:      [4]byte{0xe8, 0x9c, 0xa6, 0xff},
			Eye:       [4]byte{0x45, 0x9c, 0xd6, 0xff},
			Collar:    c,
			Bell:      bell,
			Fish:      fish,
			FishDark:  fishDark,
			IsCalico:  false,
			IsSiamese: true,
		}
	case proto.CoatPaletteGris:
		return CatPalette{
			Outline:   [4]byte{0x25, 0x2a, 0x32, 0xff},
			Fur:       [4]byte{0x99, 0xa4, 0xb2, 0xff},
			Shade:     [4]byte{0x6e, 0x79, 0x87, 0xff},
			Patch:     [4]byte{0x7c, 0x87, 0x96, 0xff},
			Cream:     [4]byte{0xec, 0xf0, 0xf6, 0xff},
			Pink:      [4]byte{0xf2, 0xa2, 0xb0, 0xff},
			Eye:       [4]byte{0x46, 0xa8, 0x99, 0xff},
			Collar:    c,
			Bell:      bell,
			Fish:      fish,
			FishDark:  fishDark,
			IsCalico:  false,
			IsSiamese: false,
		}
	case proto.CoatPaletteCalico:
		return CatPalette{
			Outline:   [4]byte{0x24, 0x20, 0x1e, 0xff},
			Fur:       [4]byte{0xfa, 0xf5, 0xee, 0xff},
			Shade:     [4]byte{0xe4, 0x8b, 0x42, 0xff},
			Patch:     [4]byte{0x38, 0x33, 0x37, 0xff},
			Cream:     [4]byte{0xff, 0xff, 0xff, 0xff},
			Pink:      [4]byte{0xf3, 0xa0, 0xad, 0xff},
			Eye:       [4]byte{0x47, 0x9b, 0x62, 0xff},
			Collar:    c,
			Bell:      bell,
			Fish:      fish,
			FishDark:  fishDark,
			IsCalico:  true,
			IsSiamese: false,
		}
	default:
		return BuildPalette(proto.CoatPaletteNaranja, collar)
	}
}

// collarRGBA returns the RGBA for a given collar color.
func collarRGBA(c proto.CollarColor) [4]byte {
	switch c {
	case proto.CollarColorRojo:
		return [4]byte{0xd6, 0x3b, 0x45, 0xff}
	case proto.CollarColorAzul:
		return [4]byte{0x2b, 0x7a, 0xd8, 0xff}
	case proto.CollarColorVerde:
		return [4]byte{0x26, 0x9b, 0x62, 0xff}
	case proto.CollarColorDorado:
		return [4]byte{0xe0, 0xa1, 0x20, 0xff}
	case proto.CollarColorMorado:
		return [4]byte{0x84, 0x4b, 0xc7, 0xff}
	default:
		return [4]byte{0xd6, 0x3b, 0x45, 0xff}
	}
}

// 16x16 tray sprite grids.
var traySit16 = [16]string{
	"................",
	"...k......k.....",
	"..kpk....kpk....",
	"..kwwkkkkwwk....",
	"..kwwswwbwwk....",
	".kwwewwwwewwk...",
	".kwwewwwwewwk...",
	".kwwwcppcwwwk...",
	"..kwwwwwwwwk....",
	"...kkrrrrkk.....",
	"...kwccccwk.....",
	"..kwwccccwwk.kk.",
	"..kwwswwbwwk.kwk",
	"..kwwkwwkwwkkwk.",
	"..kwwkwwkwwwwk..",
	"...kkkkkkkkkk...",
}

var trayAlert16 = [16]string{
	"...k......k.....",
	"..kpk....kpk....",
	"..kpk....kpk....",
	"..kwwkkkkwwk....",
	"..kwwswwbwwk....",
	".kwwewwwwewwk...",
	".kwwewwwwewwk...",
	".kwwwcppcwwwk...",
	"..kwwwwwwwwk....",
	"...kkrrrrkk.....",
	"...kwccccwk.....",
	"..kwwccccwwk.kk.",
	"..kwwswwbwwk.kwk",
	"..kwwkwwkwwkkwk.",
	"..kwwkwwkwwwwk..",
	"...kkkkkkkkkk...",
}

var trayHappy16 = [16]string{
	"................",
	"...k......k.....",
	"..kpk....kpk....",
	"..kwwkkkkwwk....",
	"..kwwswwbwwk....",
	".kwwkwwwwkwwk...",
	".kwkwkwwkwkwk...",
	".kwwwcppcwwwk...",
	"..kwwwwwwwwk....",
	"...kkrrrrkk.....",
	"...kwccccwk.....",
	"..kwwccccwwk.kk.",
	"..kwwswwbwwk.kwk",
	"..kwwkwwkwwkkwk.",
	"..kwwkwwkwwwwk..",
	"...kkkkkkkkkk...",
}

var traySleep16 = [16]string{
	"................",
	"................",
	"................",
	"................",
	"................",
	"................",
	"................",
	"..k.k...........",
	".kpkpk..........",
	".kwwwwkkkkkk....",
	"kwkkwwwwwwwwk...",
	"kwwwpwwswwbwwk..",
	"kwwwwwwwwwwwwk..",
	".kwwwwwwwwwwwwk.",
	".kwwwwwwwkkkkwk.",
	"..kkkkkkkwwwwk..",
}

// trayBaseSprite selects the 16x16 grid for a given visual state.
func trayBaseSprite(state proto.VisualState) [16]string {
	switch state {
	case proto.VisualStateAllClear:
		return traySit16
	case proto.VisualStateProwling, proto.VisualStateHunting, proto.VisualStateNeedsYou:
		return trayAlert16
	case proto.VisualStateFish:
		return trayHappy16
	case proto.VisualStateStoreClosed, proto.VisualStateOffline:
		return traySleep16
	default:
		return traySit16
	}
}

// tintWarm applies a warm tint to an RGBA pixel.
func tintWarm(px [4]byte) [4]byte {
	if px[3] == 0 {
		return px
	}
	r := uint16(px[0]) + 26
	if r > 255 {
		r = 255
	}
	g := uint16(px[1]) + 14
	if g > 255 {
		g = 255
	}
	b := px[2]
	if b > 24 {
		b -= 24
	} else {
		b = 0
	}
	return [4]byte{byte(r), byte(g), b, px[3]}
}

// setPx sets a single pixel in a flat RGBA buffer.
func setPx(buf []byte, dim int, x, y int, col [4]byte) {
	if x >= 0 && y >= 0 && x < dim && y < dim {
		idx := (y*dim + x) * 4
		copy(buf[idx:idx+4], col[:])
	}
}

// fillRect fills a rectangle in a flat RGBA buffer.
func fillRect(buf []byte, dim int, x0, y0, w, h int, col [4]byte) {
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			setPx(buf, dim, x, y, col)
		}
	}
}

// drawRoundedBox draws a rectangle skipping the 4 corners.
func drawRoundedBox(buf []byte, dim int, x0, y0, w, h int, col [4]byte) {
	x1 := x0 + w - 1
	y1 := y0 + h - 1
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			isCorner := (x == x0 || x == x1) && (y == y0 || y == y1)
			if !isCorner {
				setPx(buf, dim, x, y, col)
			}
		}
	}
}

// drawTrayBadge32 draws a large, high-contrast badge in the bottom-right of a 32x32 buffer.
func drawTrayBadge32(out []byte, state proto.VisualState) {
	white := [4]byte{0xff, 0xff, 0xff, 0xff}
	dark := [4]byte{0x0f, 0x17, 0x2a, 0xff}

	switch state {
	case proto.VisualStateHealthy:
		green := [4]byte{0x22, 0xc5, 0x5e, 0xff}
		shine := [4]byte{0x86, 0xef, 0xac, 0xff}
		for y := 19; y < 32; y++ {
			for x := 19; x < 32; x++ {
				dx := x - 25
				dy := y - 25
				d2 := dx*dx + dy*dy
				if d2 <= 20 {
					setPx(out, 32, x, y, green)
				} else if d2 <= 34 {
					setPx(out, 32, x, y, dark)
				}
			}
		}
		fillRect(out, 32, 23, 22, 2, 2, shine)

	case proto.VisualStateRecovering:
		amber := [4]byte{0xf5, 0x9e, 0x0b, 0xff}
		border := [4]byte{0x1c, 0x19, 0x17, 0xff}
		drawRoundedBox(out, 32, 18, 18, 14, 14, border)
		drawRoundedBox(out, 32, 19, 19, 12, 12, white)
		drawRoundedBox(out, 32, 20, 20, 10, 10, amber)
		fillRect(out, 32, 21, 24, 2, 2, white)
		fillRect(out, 32, 24, 24, 2, 2, white)
		fillRect(out, 32, 27, 24, 2, 2, white)

	case proto.VisualStateHunting:
		orange := [4]byte{0xf9, 0x73, 0x16, 0xff}
		spark := [4]byte{0xfb, 0xbf, 0x24, 0xff}
		border := [4]byte{0x1c, 0x19, 0x17, 0xff}
		fillRect(out, 32, 2, 0, 2, 2, orange)
		fillRect(out, 32, 0, 2, 2, 2, spark)
		fillRect(out, 32, 24, 0, 2, 2, orange)
		fillRect(out, 32, 26, 2, 2, 2, spark)

		drawRoundedBox(out, 32, 18, 18, 14, 14, border)
		drawRoundedBox(out, 32, 19, 19, 12, 12, white)
		drawRoundedBox(out, 32, 20, 20, 10, 10, orange)
		fillRect(out, 32, 24, 21, 2, 8, white)
		fillRect(out, 32, 22, 23, 2, 2, white)
		fillRect(out, 32, 26, 23, 2, 2, white)
		fillRect(out, 32, 23, 22, 4, 2, white)

	case proto.VisualStateNeedsHuman:
		red := [4]byte{0xef, 0x44, 0x44, 0xff}
		darkRed := [4]byte{0x45, 0x0a, 0x0a, 0xff}
		drawRoundedBox(out, 32, 18, 18, 14, 14, darkRed)
		drawRoundedBox(out, 32, 19, 19, 12, 12, white)
		fillRect(out, 32, 20, 20, 10, 10, red)
		fillRect(out, 32, 24, 21, 2, 5, white)
		fillRect(out, 32, 24, 27, 2, 2, white)

	case proto.VisualStateStoreClosed:
		// Tienda cerrada: duerme a color ronroneando, badge suave índigo/luna sin alerta.
		indigo := [4]byte{0x63, 0x66, 0xf1, 0xff}
		border := [4]byte{0x1e, 0x1b, 0x4b, 0xff}
		for y := 19; y < 32; y++ {
			for x := 19; x < 32; x++ {
				dx := x - 25
				dy := y - 25
				d2 := dx*dx + dy*dy
				if d2 <= 22 {
					setPx(out, 32, x, y, indigo)
				} else if d2 <= 36 {
					setPx(out, 32, x, y, border)
				}
			}
		}
		// Pequeña Z de descanso en crema
		cream := [4]byte{0xf8, 0xfa, 0xfc, 0xff}
		fillRect(out, 32, 23, 22, 5, 1, cream)
		setPx(out, 32, 26, 23, cream)
		setPx(out, 32, 25, 24, cream)
		setPx(out, 32, 24, 25, cream)
		fillRect(out, 32, 23, 26, 5, 1, cream)

	case proto.VisualStateOffline:
		// Sin conexión real: círculo rojo de prohibido clásico sobre el gato a color.
		red := [4]byte{0xdc, 0x26, 0x26, 0xff}
		darkRed := [4]byte{0x45, 0x0a, 0x0a, 0xff}
		for y := 18; y < 32; y++ {
			for x := 18; x < 32; x++ {
				dx := x - 25
				dy := y - 25
				d2 := dx*dx + dy*dy
				if d2 <= 25 {
					setPx(out, 32, x, y, red)
				} else if d2 <= 38 {
					setPx(out, 32, x, y, darkRed)
				}
			}
		}
		// Símbolo de prohibido / barra diagonal blanca intuitiva sobre círculo rojo
		for i := -3; i <= 3; i++ {
			setPx(out, 32, 25+i, 25+i, white)
			setPx(out, 32, 25+i, 24+i, white)
		}
		// Punto Wi-Fi base
		fillRect(out, 32, 24, 28, 2, 1, white)

	case proto.VisualStateFish:
		border := [4]byte{0x06, 0x4e, 0x3b, 0xff}
		emerald := [4]byte{0x10, 0xb9, 0x81, 0xff}
		cyan := [4]byte{0x06, 0xb6, 0xd4, 0xff}
		fishDark := [4]byte{0x0c, 0x4a, 0x6e, 0xff}
		fishBody := [4]byte{0x7d, 0xd3, 0xfc, 0xff}
		fishHi := [4]byte{0xe0, 0xf2, 0xfe, 0xff}

		drawRoundedBox(out, 32, 16, 18, 16, 14, border)
		drawRoundedBox(out, 32, 17, 19, 14, 12, emerald)
		fillRect(out, 32, 18, 19, 12, 5, cyan)

		fillRect(out, 32, 19, 22, 7, 6, fishDark)
		fillRect(out, 32, 18, 24, 1, 2, fishDark)
		fillRect(out, 32, 20, 23, 5, 4, fishBody)
		fillRect(out, 32, 19, 24, 1, 2, fishBody)
		fillRect(out, 32, 22, 23, 2, 1, fishHi)
		setPx(out, 32, 21, 24, fishDark)
		fillRect(out, 32, 26, 24, 2, 2, fishBody)
		fillRect(out, 32, 27, 22, 2, 2, fishBody)
		fillRect(out, 32, 27, 26, 2, 2, fishBody)
		setPx(out, 32, 29, 22, fishHi)
		setPx(out, 32, 29, 27, fishHi)
	}
}

// RenderTrayRGBA32 renders a 32x32 RGBA tray icon (4096 bytes) for the given state and palette.
func RenderTrayRGBA32(state proto.VisualState, pal CatPalette) []byte {
	src := trayBaseSprite(state)
	warm := state == proto.VisualStateProwling

	out := make([]byte, 32*32*4)

	for r := 0; r < 16; r++ {
		row := src[r]
		for c := 0; c < 16; c++ {
			ch := row[c]
			var px [4]byte
			switch ch {
			case 'k':
				px = pal.Outline
			case 'w':
				px = pal.Fur
			case 's':
				px = pal.Shade
			case 'b':
				px = pal.Patch
			case 'c':
				px = pal.Cream
			case 'p':
				px = pal.Pink
			case 'e':
				px = pal.Eye
			case 'r':
				px = pal.Collar
			default:
				continue
			}

			if warm {
				px = tintWarm(px)
			}

			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					y := r*2 + dy
					x := c*2 + dx
					idx := (y*32 + x) * 4
					copy(out[idx:idx+4], px[:])
				}
			}
		}
	}

	drawTrayBadge32(out, state)
	return out
}

// RenderTrayPNG renders a 32x32 PNG tray icon for the given state, coat, and collar.
func RenderTrayPNG(state proto.VisualState, coat proto.CoatPalette, collar proto.CollarColor) []byte {
	pal := BuildPalette(coat, collar)
	rgba := RenderTrayRGBA32(state, pal)

	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	copy(img.Pix, rgba)

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// BubbleForState returns the speech-bubble text for a given visual state.
// Textos decididos por JC el 30/11/2026; deben coincidir con bubbleForState de frontend/src/sprites.ts.
func BubbleForState(state proto.VisualState) string {
	switch state {
	case proto.VisualStateProwling:
		return "hmm..."
	case proto.VisualStateHunting:
		return "¡Veo algo!"
	case proto.VisualStateNeedsYou:
		return "¡Sígueme!"
	case proto.VisualStateFish:
		return "¡Para ti! 🐟"
	default:
		return ""
	}
}

// Ensure color package is used (satisfies import requirement).
var _ = color.RGBA{}
