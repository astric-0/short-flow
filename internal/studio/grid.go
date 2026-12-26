package studio

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// RenderQAGrid loads a PNG/JPEG image, overlays a 10% coordinate grid with percentage labels,
// a 5% inner safe-margin guide, and a dashed red/amber YouTube bottom-right safe-zone box
// (x: 83%..100%, y: 86%..100%), and writes the annotated PNG to dstPath.
func RenderQAGrid(srcPath, dstPath string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open source image: %w", err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return fmt.Errorf("decode source image: %w", err)
	}

	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return fmt.Errorf("invalid image dimensions %dx%d", w, h)
	}

	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(canvas, canvas.Bounds(), src, b.Min, draw.Src)

	darkOutline := color.NRGBA{R: 0, G: 0, B: 0, A: 145}
	cyanLine := color.NRGBA{R: 34, G: 211, B: 238, A: 135}
	marginLine := color.NRGBA{R: 255, G: 255, B: 255, A: 95}
	ytFill := color.NRGBA{R: 239, G: 68, B: 68, A: 32}
	ytStroke := color.NRGBA{R: 245, G: 158, B: 11, A: 230}
	labelFg := color.NRGBA{R: 255, G: 255, B: 255, A: 245}
	labelBg := color.NRGBA{R: 0, G: 0, B: 0, A: 185}

	// 1. Faint 5% inner edge margin rectangle (x: 5%..95%, y: 5%..95%).
	mx0, mx1 := int(math.Round(float64(w)*0.05)), int(math.Round(float64(w)*0.95))
	my0, my1 := int(math.Round(float64(h)*0.05)), int(math.Round(float64(h)*0.95))
	drawDashedRect(canvas, mx0, my0, mx1, my1, 10, 8, marginLine)

	// 2. 10%..90% vertical and horizontal grid lines with subtle dark outline.
	for pct := 10; pct <= 90; pct += 10 {
		x := int(math.Round(float64(w) * float64(pct) / 100.0))
		y := int(math.Round(float64(h) * float64(pct) / 100.0))
		drawVLine(canvas, x-1, 0, h-1, darkOutline)
		drawVLine(canvas, x+1, 0, h-1, darkOutline)
		drawVLine(canvas, x, 0, h-1, cyanLine)

		drawHLine(canvas, 0, w-1, y-1, darkOutline)
		drawHLine(canvas, 0, w-1, y+1, darkOutline)
		drawHLine(canvas, 0, w-1, y, cyanLine)
	}

	// 3. YouTube duration/LIVE safe-zone box in bottom-right (x: 83%..100%, y: 86%..100%).
	zx0 := int(math.Round(float64(w) * 0.83))
	zy0 := int(math.Round(float64(h) * 0.86))
	for py := zy0; py < h; py++ {
		for px := zx0; px < w; px++ {
			blendPixel(canvas, px, py, ytFill)
		}
	}
	drawDashedRect(canvas, zx0, zy0, w-2, h-2, 12, 6, ytStroke)
	drawDashedRect(canvas, zx0+1, zy0+1, w-3, h-3, 12, 6, color.NRGBA{R: 239, G: 68, B: 68, A: 230})

	// 4. Bitmap percentage labels along top and left edges.
	scale := 1
	if w >= 900 {
		scale = 2
	}
	for pct := 10; pct <= 90; pct += 10 {
		lbl := fmt.Sprintf("%d%%", pct)
		x := int(math.Round(float64(w) * float64(pct) / 100.0))
		y := int(math.Round(float64(h) * float64(pct) / 100.0))
		drawBitmapText(canvas, x+4, 6, lbl, scale, labelFg, labelBg)
		drawBitmapText(canvas, 6, y+4, lbl, scale, labelFg, labelBg)
	}
	drawBitmapText(canvas, zx0+6, zy0+6, "YT", scale, color.NRGBA{R: 254, G: 226, B: 226, A: 255}, color.NRGBA{R: 127, G: 29, B: 29, A: 215})

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return fmt.Errorf("create qa grid dir: %w", err)
	}
	out, err := os.Create(dstPath)
	if err != nil {
		return fmt.Errorf("create qa grid png: %w", err)
	}
	if err := png.Encode(out, canvas); err != nil {
		_ = out.Close()
		return fmt.Errorf("encode qa grid png: %w", err)
	}
	return out.Close()
}

// QAGridOutputPath returns the default annotated PNG path next to srcPath.
func QAGridOutputPath(srcPath string) string {
	dir := filepath.Dir(srcPath)
	base := filepath.Base(srcPath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		stem = "draft"
	}
	return filepath.Join(dir, stem+"_qa_grid.png")
}

func blendPixel(img *image.RGBA, x, y int, c color.NRGBA) {
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		return
	}
	if c.A == 0 {
		return
	}
	dst := img.RGBAAt(x, y)
	sa := float64(c.A) / 255.0
	inv := 1.0 - sa
	img.SetRGBA(x, y, color.RGBA{
		R: uint8(float64(c.R)*sa + float64(dst.R)*inv),
		G: uint8(float64(c.G)*sa + float64(dst.G)*inv),
		B: uint8(float64(c.B)*sa + float64(dst.B)*inv),
		A: 255,
	})
}

func drawHLine(img *image.RGBA, x0, x1, y int, c color.NRGBA) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	for x := x0; x <= x1; x++ {
		blendPixel(img, x, y, c)
	}
}

func drawVLine(img *image.RGBA, x, y0, y1 int, c color.NRGBA) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	for y := y0; y <= y1; y++ {
		blendPixel(img, x, y, c)
	}
}

func drawDashedRect(img *image.RGBA, x0, y0, x1, y1, dash, gap int, c color.NRGBA) {
	period := dash + gap
	if period <= 0 {
		period = 1
	}
	for x := x0; x <= x1; x++ {
		if ((x - x0) % period) < dash {
			blendPixel(img, x, y0, c)
			blendPixel(img, x, y1, c)
		}
	}
	for y := y0; y <= y1; y++ {
		if ((y - y0) % period) < dash {
			blendPixel(img, x0, y, c)
			blendPixel(img, x1, y, c)
		}
	}
}

// Tiny built-in 5x7 pixel font for digits, '%', 'Y', 'T'.
var miniGlyphs = map[rune][7]string{
	'0': {"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	'1': {"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	'2': {"01110", "10001", "00001", "00110", "01000", "10000", "11111"},
	'3': {"11110", "00001", "00001", "01110", "00001", "00001", "11110"},
	'4': {"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	'5': {"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	'6': {"00110", "01000", "10000", "11110", "10001", "10001", "01110"},
	'7': {"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	'8': {"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	'9': {"01110", "10001", "10001", "01111", "00001", "00010", "01100"},
	'%': {"11001", "11010", "00010", "00100", "01000", "01011", "10011"},
	'Y': {"10001", "10001", "01010", "00100", "00100", "00100", "00100"},
	'T': {"11111", "00100", "00100", "00100", "00100", "00100", "00100"},
}

func drawBitmapText(img *image.RGBA, x, y int, text string, scale int, fg, bg color.NRGBA) {
	if scale < 1 {
		scale = 1
	}
	charW := 6 * scale
	boxW := len([]rune(text))*charW + 2*scale
	boxH := 7*scale + 2*scale
	for py := y - scale; py < y-scale+boxH; py++ {
		for px := x - scale; px < x-scale+boxW; px++ {
			blendPixel(img, px, py, bg)
		}
	}
	cx := x
	for _, r := range text {
		glyph, ok := miniGlyphs[r]
		if !ok {
			cx += charW
			continue
		}
		for row := 0; row < 7; row++ {
			line := glyph[row]
			for col := 0; col < 5; col++ {
				if line[col] == '1' {
					for dy := 0; dy < scale; dy++ {
						for dx := 0; dx < scale; dx++ {
							blendPixel(img, cx+col*scale+dx, y+row*scale+dy, fg)
						}
					}
				}
			}
		}
		cx += charW
	}
}
