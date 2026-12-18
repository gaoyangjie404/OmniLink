package traymenu

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"testing"
)

// TestIcon checks each state draws its own background colour (sampled at
// the centre, inside the innermost ring) and a transparent corner.
func TestIcon(t *testing.T) {
	for state, want := range map[IconState]color.NRGBA{
		IconOff:         {0x3a, 0x3a, 0x40, 0xff},
		IconSystemProxy: {0x0d, 0x94, 0x80, 0xff},
		IconTUN:         {0x7c, 0x5c, 0xff, 0xff},
	} {
		img, err := png.Decode(bytes.NewReader(Icon(state)))
		if err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		if got := color.NRGBAModel.Convert(img.At(128, 128)).(color.NRGBA); got != want {
			t.Errorf("%s centre = %v, want %v", state, got, want)
		}
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Errorf("%s corner alpha = %d, want 0", state, a)
		}
		if dir := os.Getenv("TRAY_ICON_DUMP"); dir != "" {
			_ = os.WriteFile(dir+"/tray-"+string(state)+".png", Icon(state), 0o644)
		}
	}
	if !bytes.Equal(Icon("bogus"), Icon(IconOff)) {
		t.Error("unknown state should fall back to the off icon")
	}
}
