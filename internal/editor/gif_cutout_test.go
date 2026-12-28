package editor

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSampleCornerBGColorHexAndNativeAlpha(t *testing.T) {
	tmp := t.TempDir()

	// 1. Opaque green-screen PNG
	opaque := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			opaque.Set(x, y, color.RGBA{R: 0, G: 255, B: 0, A: 255})
		}
	}
	hex, ok := SampleCornerBGColorHex(opaque)
	if !ok || hex != "00FF00" {
		t.Fatalf("expected 00FF00 corner bg, got hex=%q ok=%v", hex, ok)
	}
	opaquePath := filepath.Join(tmp, "green.png")
	f1, _ := os.Create(opaquePath)
	_ = png.Encode(f1, opaque)
	_ = f1.Close()
	if HasNativeAlpha(opaquePath) {
		t.Fatalf("expected opaque PNG HasNativeAlpha=false")
	}

	// 2. Transparent-corner PNG
	trans := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			if x > 4 && x < 15 && y > 4 && y < 15 {
				trans.Set(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
			} else {
				trans.Set(x, y, color.RGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}
	transPath := filepath.Join(tmp, "alpha.png")
	f2, _ := os.Create(transPath)
	_ = png.Encode(f2, trans)
	_ = f2.Close()
	if !HasNativeAlpha(transPath) {
		t.Fatalf("expected transparent PNG HasNativeAlpha=true")
	}

	// 3. Deterministic CutoutCachePath (v2 cache bump)
	cacheDir := filepath.Join(tmp, "cache")
	p1 := CutoutCachePath(cacheDir, opaquePath)
	p2 := CutoutCachePath(cacheDir, opaquePath)
	if p1 == "" || p1 != p2 || !strings.HasSuffix(p1, ".webm") || !strings.Contains(filepath.Base(p1), "cutout_v2_") {
		t.Fatalf("unexpected CutoutCachePath: p1=%q p2=%q", p1, p2)
	}

	// 4. Cutout filter includes alpha erosion + alphamerge
	flt := strings.ToLower(BuildGIFCutoutFilter("#00FF00"))
	for _, want := range []string{"colorkey=0x00ff00", "alphaextract,erosion", "alphamerge"} {
		if !strings.Contains(flt, want) {
			t.Fatalf("expected %q in BuildGIFCutoutFilter output: %s", want, flt)
		}
	}
}
