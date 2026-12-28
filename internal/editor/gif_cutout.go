package editor

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// HasNativeAlpha reports whether a GIF or PNG image already has transparent corner pixels.
func HasNativeAlpha(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	ext := strings.ToLower(filepath.Ext(path))
	var img image.Image
	if ext == ".gif" {
		g, gErr := gif.DecodeAll(f)
		if gErr != nil || len(g.Image) == 0 {
			return false
		}
		img = g.Image[0]
	} else {
		decoded, _, dErr := image.Decode(f)
		if dErr != nil {
			return false
		}
		img = decoded
	}

	b := img.Bounds()
	if b.Dx() < 2 || b.Dy() < 2 {
		return false
	}
	corners := [4]image.Point{
		{b.Min.X, b.Min.Y},
		{b.Max.X - 1, b.Min.Y},
		{b.Min.X, b.Max.Y - 1},
		{b.Max.X - 1, b.Max.Y - 1},
	}
	transparentCorners := 0
	for _, pt := range corners {
		_, _, _, a := img.At(pt.X, pt.Y).RGBA()
		if a < 0x8000 {
			transparentCorners++
		}
	}
	return transparentCorners >= 2
}

// SampleCornerBGColorHex samples the 4 corners of an image and returns an averaged hex RGB color
// when at least 3 corners share a near-uniform solid background.
func SampleCornerBGColorHex(img image.Image) (string, bool) {
	if img == nil {
		return "000000", false
	}
	b := img.Bounds()
	if b.Dx() < 2 || b.Dy() < 2 {
		return "000000", false
	}
	pts := [4]image.Point{
		{b.Min.X, b.Min.Y},
		{b.Max.X - 1, b.Min.Y},
		{b.Min.X, b.Max.Y - 1},
		{b.Max.X - 1, b.Max.Y - 1},
	}
	type rgb struct{ r, g, b int }
	var cols [4]rgb
	for i, pt := range pts {
		r, g, bl, _ := img.At(pt.X, pt.Y).RGBA()
		cols[i] = rgb{int(r >> 8), int(g >> 8), int(bl >> 8)}
	}
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}
	for i := 0; i < 4; i++ {
		var rSum, gSum, bSum, cnt int
		for j := 0; j < 4; j++ {
			dist := abs(cols[i].r-cols[j].r) + abs(cols[i].g-cols[j].g) + abs(cols[i].b-cols[j].b)
			if dist <= 36 {
				rSum += cols[j].r
				gSum += cols[j].g
				bSum += cols[j].b
				cnt++
			}
		}
		if cnt >= 3 {
			return fmt.Sprintf("%02X%02X%02X", rSum/cnt, gSum/cnt, bSum/cnt), true
		}
	}
	return "000000", false
}

// CutoutCachePath returns the deterministic cached VP9 alpha WebM path for a Vault asset.
func CutoutCachePath(cacheDir, sourcePath string) string {
	info, err := os.Stat(sourcePath)
	sig := NormalizeAssetKey(sourcePath)
	if err == nil {
		sig = fmt.Sprintf("%s|%d|%d", sig, info.Size(), info.ModTime().Unix())
	}
	sum := sha1.Sum([]byte("v2|" + sig))
	return filepath.Join(cacheDir, "vault_cutouts", "cutout_v2_"+hex.EncodeToString(sum[:8])+".webm")
}

// BuildGIFCutoutFilter builds the FFmpeg filtergraph that keys out solid backgrounds
// and erodes 1px alpha edge fringe to prevent rectangular box/halo artifacts.
func BuildGIFCutoutFilter(bgHex string) string {
	clean := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(bgHex), "#"), "0x")
	if len(clean) != 6 {
		clean = "000000"
	}
	return fmt.Sprintf("colorkey=0x%s:0.22:0.08,split[c][a];[a]alphaextract,erosion[ae];[c][ae]alphamerge,format=yuva420p", clean)
}

// EnsureGIFCutout returns a transparent cutout path for sourcePath:
// - If sourcePath already has native alpha, returns (sourcePath, true, nil).
// - Otherwise keys out the corner-sampled solid background into a cached VP9 yuva420p WebM.
func EnsureGIFCutout(ctx context.Context, ffmpegPath, sourcePath, cacheDir string) (string, bool, error) {
	cleanSrc := strings.TrimSpace(sourcePath)
	if cleanSrc == "" {
		return "", false, errors.New("source path is empty")
	}
	if HasNativeAlpha(cleanSrc) {
		return cleanSrc, true, nil
	}
	if strings.TrimSpace(cacheDir) == "" {
		return "", false, errors.New("cacheDir is required")
	}
	destPath := CutoutCachePath(cacheDir, cleanSrc)
	if st, err := os.Stat(destPath); err == nil && !st.IsDir() && st.Size() > 512 {
		return destPath, false, nil
	}
	if strings.TrimSpace(ffmpegPath) == "" {
		return "", false, errors.New("ffmpeg unavailable for GIF background removal")
	}

	bgHex := "000000"
	isSolid := false
	if f, err := os.Open(cleanSrc); err == nil {
		if img, _, dErr := image.Decode(f); dErr == nil {
			if sampled, ok := SampleCornerBGColorHex(img); ok {
				bgHex = sampled
				isSolid = true
			}
		}
		_ = f.Close()
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return "", false, err
	}
	partPath := destPath + ".part.webm"
	if !isSolid {
		if rembgBin, rErr := exec.LookPath("rembg"); rErr == nil && rembgBin != "" {
			tmpPNG := destPath + ".rembg.png"
			rCmd := exec.CommandContext(ctx, rembgBin, "i", cleanSrc, tmpPNG)
			applyHideWindow(rCmd)
			if rCmd.Run() == nil {
				vCmd := exec.CommandContext(ctx, ffmpegPath,
					"-y", "-loop", "1", "-t", "2.0", "-i", tmpPNG,
					"-c:v", "libvpx-vp9", "-pix_fmt", "yuva420p", "-auto-alt-ref", "0", "-b:v", "1M", "-an",
					partPath,
				)
				applyHideWindow(vCmd)
				vErr := vCmd.Run()
				_ = os.Remove(tmpPNG)
				if vErr == nil && os.Rename(partPath, destPath) == nil {
					return destPath, false, nil
				}
				_ = os.Remove(partPath)
			} else {
				_ = os.Remove(tmpPNG)
			}
		}
	}

	args := []string{
		"-y", "-i", cleanSrc,
		"-vf", BuildGIFCutoutFilter(bgHex),
		"-c:v", "libvpx-vp9",
		"-pix_fmt", "yuva420p",
		"-auto-alt-ref", "0",
		"-b:v", "1M",
		"-an",
		partPath,
	}
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	applyHideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		_ = os.Remove(partPath)
		return "", false, fmt.Errorf("ffmpeg cutout failed: %v (%s)", err, strings.TrimSpace(stderr.String()))
	}
	if err := os.Rename(partPath, destPath); err != nil {
		_ = os.Remove(partPath)
		return "", false, err
	}
	return destPath, false, nil
}
