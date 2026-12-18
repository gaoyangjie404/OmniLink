package traymenu

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
)

// Icon returns the tray icon for a state as PNG bytes: the app's
// triple-ring O recoloured, Clash Verge style — grey off, teal system
// proxy, purple enhanced (TUN) mode. Drawn here instead of shipped as
// image files so the three states cannot drift from the logo.
var stateIcons = sync.OnceValue(func() map[IconState][]byte {
	return map[IconState][]byte{
		IconOff:         drawIcon(color.NRGBA{0x3a, 0x3a, 0x40, 0xff}, color.NRGBA{0x96, 0x96, 0x9e, 0xff}),
		IconSystemProxy: drawIcon(color.NRGBA{0x0d, 0x94, 0x80, 0xff}, color.NRGBA{0xff, 0xff, 0xff, 0xff}),
		IconTUN:         drawIcon(color.NRGBA{0x7c, 0x5c, 0xff, 0xff}, color.NRGBA{0xff, 0xff, 0xff, 0xff}),
	}
})

func Icon(state IconState) []byte {
	if icon, ok := stateIcons()[state]; ok {
		return icon
	}
	return stateIcons()[IconOff]
}

// drawIcon renders a rounded square with three concentric rings,
// antialiased by signed distance so it stays clean at tray sizes.
func drawIcon(bg, ring color.NRGBA) []byte {
	const size = 256
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	half := float64(size) / 2
	// Rounded-square half extent and corner radius, near full canvas so
	// the colour reads at 16-24 px in the tray.
	extent := half - 6
	radius := float64(size) * 0.24
	rings := []float64{0.385, 0.285, 0.185} // ring radii, fraction of size
	ringHalf := float64(size) * 0.055 / 2   // half the ring stroke
	cover := func(dist float64) float64 {
		// 1 inside, 0 outside, smooth over ~1.5 px at the edge.
		return min(max(0.5-dist/1.5, 0), 1)
	}
	for y := range size {
		for x := range size {
			px, py := float64(x)+0.5-half, float64(y)+0.5-half
			// Signed distance to the rounded square.
			qx, qy := math.Abs(px)-(extent-radius), math.Abs(py)-(extent-radius)
			ax, ay := max(qx, 0), max(qy, 0)
			rectDist := math.Hypot(ax, ay) + min(max(qx, qy), 0) - radius
			alpha := cover(rectDist)
			if alpha == 0 {
				continue
			}
			// Signed distance to the nearest ring stroke.
			d := math.Hypot(px, py)
			ringDist := math.Inf(1)
			for _, r := range rings {
				ringDist = min(ringDist, math.Abs(d-r*float64(size))-ringHalf)
			}
			mix := cover(ringDist)
			blend := func(b, r uint8) uint8 {
				return uint8(float64(b)*(1-mix) + float64(r)*mix + 0.5)
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: blend(bg.R, ring.R),
				G: blend(bg.G, ring.G),
				B: blend(bg.B, ring.B),
				A: uint8(alpha*255 + 0.5),
			})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
