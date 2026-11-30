// Package installer provee instalación, actualización y desinstalación nativa en espacio de usuario (HKCU) para Windows 11.
package installer

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"

	"gato-cero-go/internal/cara"
	"gato-cero-go/internal/proto"
)

// BuildMultiSizeICO genera un archivo .ico válido para Windows 11 con marcos PNG en 32x32, 64x64 y 256x256.
func BuildMultiSizeICO() ([]byte, error) {
	pal := cara.BuildPalette(proto.CoatPaletteNaranja, proto.CollarColorRojo)
	rgba32 := cara.RenderTrayRGBA32(proto.VisualStateHealthy, pal)

	sizes := []int{32, 64, 256}
	frames := make([][]byte, 0, len(sizes))
	for _, sz := range sizes {
		pngBytes, err := encodeScaledPNG(rgba32, 32, sz)
		if err != nil {
			return nil, fmt.Errorf("installer: encode ico %dx%d: %w", sz, sz, err)
		}
		frames = append(frames, pngBytes)
	}

	// ICONDIR (6 bytes) + N * ICONDIRENTRY (16 bytes) + payloads PNG.
	headerSize := 6 + len(frames)*16
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))           // idReserved
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))           // idType = 1 (ICO)
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(frames))) //nolint:gosec // G115: len(frames) == 3

	offset := headerSize
	for i, pngData := range frames {
		sz := sizes[i]
		var wByte, hByte byte
		if sz < 256 {
			wByte = byte(sz) //nolint:gosec // G115: sz < 256
			hByte = byte(sz) //nolint:gosec // G115: sz < 256
		}
		out.WriteByte(wByte)                                              // bWidth
		out.WriteByte(hByte)                                              // bHeight
		out.WriteByte(0)                                                  // bColorCount
		out.WriteByte(0)                                                  // bReserved
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))            // wPlanes
		_ = binary.Write(&out, binary.LittleEndian, uint16(32))           // wBitCount
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(pngData))) //nolint:gosec // G115: PNG de icono acotado
		_ = binary.Write(&out, binary.LittleEndian, uint32(offset))       //nolint:gosec // G115: offset de icono acotado
		offset += len(pngData)
	}

	for _, pngData := range frames {
		_, _ = out.Write(pngData)
	}
	return out.Bytes(), nil
}

func encodeScaledPNG(srcRGBA []byte, srcSize, dstSize int) ([]byte, error) {
	scale := dstSize / srcSize
	if scale < 1 {
		scale = 1
	}
	img := image.NewNRGBA(image.Rect(0, 0, dstSize, dstSize))
	for y := 0; y < dstSize; y++ {
		sy := y / scale
		if sy >= srcSize {
			sy = srcSize - 1
		}
		for x := 0; x < dstSize; x++ {
			sx := x / scale
			if sx >= srcSize {
				sx = srcSize - 1
			}
			sIdx := (sy*srcSize + sx) * 4
			dIdx := (y*dstSize + x) * 4
			copy(img.Pix[dIdx:dIdx+4], srcRGBA[sIdx:sIdx+4])
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
