package traymenu

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"testing"
)

// Verify the two open loops, transparent margin and status colours.
func TestIcon(t *testing.T) {
	for state, want := range map[IconState]color.NRGBA{
		IconOff:         {0x86, 0x91, 0xa6, 0xff},
		IconSystemProxy: {0x08, 0x66, 0xff, 0xff},
		IconTUN:         {0x91, 0x67, 0xff, 0xff},
	} {
		img, err := png.Decode(bytes.NewReader(Icon(state)))
		if err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		if got := color.NRGBAModel.Convert(img.At(22, 128)).(color.NRGBA); got != want {
			t.Errorf("%s left arc = %v, want %v", state, got, want)
		}
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Errorf("%s corner alpha = %d, want 0", state, a)
		}
		for _, x := range []int{68, 188} {
			if _, _, _, a := img.At(x, 128).RGBA(); a != 0 {
				t.Errorf("%s loop at %d is filled", state, x)
			}
		}
		if dir := os.Getenv("TRAY_ICON_DUMP"); dir != "" {
			_ = os.WriteFile(dir+"/tray-"+string(state)+".png", Icon(state), 0o644)
		}
	}
	if !bytes.Equal(Icon("bogus"), Icon(IconOff)) {
		t.Error("unknown state should fall back to the off icon")
	}
}
