package editor

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommentLayoutClutterCollisionAndFormat(t *testing.T) {
	// Build a 160x160 2x2 contact sheet JPEG where top-left is noisy checkerboard and top-right is clean black
	img := image.NewRGBA(image.Rect(0, 0, 160, 160))
	for y := 0; y < 80; y++ {
		for x := 0; x < 80; x++ {
			if x < 40 && y < 30 {
				if (x+y)%2 == 0 {
					img.Set(x, y, color.White)
				} else {
					img.Set(x, y, color.Black)
				}
			} else {
				img.Set(x, y, color.RGBA{R: 10, G: 10, B: 10, A: 255})
			}
		}
	}
	jpgPath := filepath.Join(t.TempDir(), "overview.jpg")
	f, err := os.Create(jpgPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = jpeg.Encode(f, img, nil)
	_ = f.Close()

	sheet := ContactSheet{
		Kind:  "overview",
		Path:  jpgPath,
		Cols:  2,
		Rows:  2,
		Tiles: []SheetTile{{Index: 0, TimeSec: 5.0}},
	}
	scores := ScoreTopSlotsFromContactSheet(sheet, 5.0)
	if len(scores) == 0 {
		t.Fatalf("expected non-empty clutter scores")
	}
	if scores[SlotTopLeft] <= scores[SlotTopRight] {
		t.Fatalf("expected noisy top-left (%v) > clean top-right (%v)", scores[SlotTopLeft], scores[SlotTopRight])
	}

	// Collision avoidance: if top-right is occupied by a GIF, pick another clean slot
	picked := PickCommentSlot("", &sheet, 5.0, map[TopCommentSlot]bool{SlotTopRight: true}, "", 0)
	if picked == SlotTopRight {
		t.Fatalf("expected collision avoidance to skip occupied SlotTopRight")
	}

	// Parentheses + yellow highlight span formatting
	htmlOut := FormatEditorCommentHTML("famous *last* words")
	if !strings.HasPrefix(htmlOut, "(") || !strings.HasSuffix(htmlOut, ")") || !strings.Contains(htmlOut, `<span class="sf-comment-hl">last</span>`) {
		t.Fatalf("unexpected formatted comment HTML: %q", htmlOut)
	}

	// Deterministic tilt angles vary across indices
	r0 := CommentRotationDeg(SlotTopLeft, 0)
	r1 := CommentRotationDeg(SlotTopLeft, 1)
	if r0 == r1 || r0 == 0 {
		t.Fatalf("expected varied non-zero tilt angles, got r0=%v r1=%v", r0, r1)
	}
}

func TestPickCommentSlotRect_AvoidsDualCornerGIFsAndScaledOverlays(t *testing.T) {
	// At 28.8s, BOTH top-left (100%) and top-right (100%) are occupied -> even explicit "top-left"
	// must move to upper-mid-* (top: 41%) with zero overlap against 12%-40% corner overlays.
	active := []SlotRect{
		OverlaySlotRect("top-left", 100),
		OverlaySlotRect("top-right", 100),
	}
	picked := PickCommentSlotRect("top-left", nil, 28.8, active, "", 0)
	if picked != SlotUpperMidLeft && picked != SlotUpperMidRight {
		t.Fatalf("expected comment to clear both top-left and top-right GIFs via upper-mid slot, got %q", picked)
	}
	for _, r := range active {
		if rectOverlapArea(TopSlotRect(picked), r) > 0 {
			t.Fatalf("picked slot %q still overlaps overlay rect %+v", picked, r)
		}
	}

	// If top-right is scaled to 140% (extends down to y=0.512), comment picks upper-mid-left cleanly.
	activeScaled := []SlotRect{
		OverlaySlotRect("top-left", 100),
		OverlaySlotRect("top-right", 140),
	}
	picked2 := PickCommentSlotRect("", nil, 28.8, activeScaled, "", 0)
	if picked2 != SlotUpperMidLeft {
		t.Fatalf("expected upper-mid-left when top-right is 140%% scaled, got %q", picked2)
	}
}
