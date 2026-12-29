package traymenu

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"
	"sync"
)

// Use the same alpha mask as the desktop icon for every tray state.
//
//go:embed mark.png
var mark []byte

var stateIcons = sync.OnceValue(func() map[IconState][]byte {
	src, err := png.Decode(bytes.NewReader(mark))
	if err != nil {
		panic(err)
	}
	return map[IconState][]byte{
		IconOff:         tint(src, color.NRGBA{0x86, 0x91, 0xa6, 0xff}),
		IconSystemProxy: mark,
		IconTUN:         tint(src, color.NRGBA{0x91, 0x67, 0xff, 0xff}),
	}
})

// Icon returns the tray PNG for the current proxy state.
func Icon(state IconState) []byte {
	if icon, ok := stateIcons()[state]; ok {
		return icon
	}
	return stateIcons()[IconOff]
}

func tint(src image.Image, ink color.NRGBA) []byte {
	img := image.NewNRGBA(src.Bounds())
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			_, _, _, a := src.At(x, y).RGBA()
			ink.A = uint8(a >> 8)
			img.SetNRGBA(x, y, ink)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
