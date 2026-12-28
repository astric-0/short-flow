package editor

import (
	"html"
	"image"
	_ "image/jpeg"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

// TopCommentSlot represents one of 5 top-zone placement slots for editor commentary.
type TopCommentSlot string

const (
	SlotTopLeft       TopCommentSlot = "top-left"
	SlotCenterTop     TopCommentSlot = "center-top"
	SlotTopRight      TopCommentSlot = "top-right"
	SlotUpperMidLeft  TopCommentSlot = "upper-mid-left"
	SlotUpperMidRight TopCommentSlot = "upper-mid-right"
)

var allTopSlots = []TopCommentSlot{
	SlotTopLeft,
	SlotCenterTop,
	SlotTopRight,
	SlotUpperMidLeft,
	SlotUpperMidRight,
}

// SlotRect describes a normalized 2D rectangle on the canvas (0..1 coordinates).
type SlotRect struct {
	X0, Y0, X1, Y1 float64
}

var topSlotBoxes = map[TopCommentSlot]SlotRect{
	SlotTopLeft:       {0.05, 0.08, 0.42, 0.22},
	SlotCenterTop:     {0.24, 0.08, 0.76, 0.22},
	SlotTopRight:      {0.58, 0.08, 0.94, 0.22},
	SlotUpperMidLeft:  {0.05, 0.41, 0.44, 0.52},
	SlotUpperMidRight: {0.56, 0.41, 0.94, 0.52},
}

// OverlaySlotRect computes the normalized 2D canvas bounding box for an overlay placement & scalePct.
func OverlaySlotRect(placement string, scalePct int) SlotRect {
	sf := 1.0
	if scalePct > 0 {
		sf = float64(scalePct) / 100.0
	}
	w, h := 0.34*sf, 0.28*sf
	switch strings.ToLower(strings.TrimSpace(placement)) {
	case "top-left":
		if w > 0.84 {
			w = 0.84
		}
		if h > 0.55 {
			h = 0.55
		}
		return SlotRect{0.06, 0.12, math.Min(0.94, 0.06+w), math.Min(0.76, 0.12+h)}
	case "top-right":
		if w > 0.84 {
			w = 0.84
		}
		if h > 0.55 {
			h = 0.55
		}
		x1 := 0.84
		return SlotRect{math.Max(0.06, x1-w), 0.12, x1, math.Min(0.76, 0.12+h)}
	case "center-top":
		w, h = 0.56*sf, 0.30*sf
		if w > 0.84 {
			w = 0.84
		}
		if h > 0.55 {
			h = 0.55
		}
		half := w / 2.0
		return SlotRect{math.Max(0.06, 0.50-half), 0.12, math.Min(0.94, 0.50+half), math.Min(0.76, 0.12+h)}
	case "full":
		return SlotRect{0, 0, 1, 1}
	default:
		return SlotRect{0.50, 0.12, 0.84, 0.40}
	}
}

func rectsIntersect(a, b SlotRect, pad float64) bool {
	return (a.X0-pad) < b.X1 && (a.X1+pad) > b.X0 && (a.Y0-pad) < b.Y1 && (a.Y1+pad) > b.Y0
}

func rectOverlapArea(a, b SlotRect) float64 {
	w := math.Min(a.X1, b.X1) - math.Max(a.X0, b.X0)
	h := math.Min(a.Y1, b.Y1) - math.Max(a.Y0, b.Y0)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// TopSlotRect returns the normalized 2D rectangle for a named TopCommentSlot.
func TopSlotRect(slot TopCommentSlot) SlotRect {
	if r, ok := topSlotBoxes[slot]; ok {
		return r
	}
	return topSlotBoxes[SlotCenterTop]
}

// ScoreTopSlotsFromContactSheet computes a normalized edge/luminance clutter score (lower = cleaner)
// for each of the 5 top-zone slots on the contact-sheet tile matching timestampSec.
func ScoreTopSlotsFromContactSheet(sheet ContactSheet, timestampSec float64) map[TopCommentSlot]float64 {
	scores := map[TopCommentSlot]float64{}
	if strings.TrimSpace(sheet.Path) == "" || len(sheet.Tiles) == 0 {
		return scores
	}
	f, err := os.Open(sheet.Path)
	if err != nil {
		return scores
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return scores
	}

	// Pick tile closest to timestampSec
	bestTile := sheet.Tiles[0]
	bestDist := math.Abs(timestampSec - bestTile.TimeSec)
	for _, tl := range sheet.Tiles[1:] {
		d := math.Abs(timestampSec - tl.TimeSec)
		if d < bestDist {
			bestDist = d
			bestTile = tl
		}
	}
	cols := sheet.Cols
	rows := sheet.Rows
	if cols <= 0 {
		cols = 4
	}
	if rows <= 0 {
		rows = 4
	}
	b := img.Bounds()
	tileW := b.Dx() / cols
	tileH := b.Dy() / rows
	if tileW < 16 || tileH < 16 {
		return scores
	}
	tileCol := bestTile.Index % cols
	tileRow := bestTile.Index / cols
	if tileRow >= rows {
		tileRow = rows - 1
	}
	tileX0 := b.Min.X + tileCol*tileW
	tileY0 := b.Min.Y + tileRow*tileH

	lumaAt := func(x, y int) float64 {
		r, g, bl, _ := img.At(x, y).RGBA()
		return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bl)) / 65535.0
	}

	for _, slot := range allTopSlots {
		nb := topSlotBoxes[slot]
		sx0 := tileX0 + int(nb.X0*float64(tileW))
		sy0 := tileY0 + int(nb.Y0*float64(tileH))
		sx1 := tileX0 + int(nb.X1*float64(tileW))
		sy1 := tileY0 + int(nb.Y1*float64(tileH))
		if sx1 <= sx0+2 || sy1 <= sy0+2 {
			continue
		}
		var edgeSum, lumaSum float64
		count := 0
		for y := sy0; y < sy1-1; y += 2 {
			for x := sx0; x < sx1-1; x += 2 {
				l := lumaAt(x, y)
				lx := lumaAt(x+1, y)
				ly := lumaAt(x, y+1)
				edgeSum += math.Abs(l-lx) + math.Abs(l-ly)
				lumaSum += l
				count++
			}
		}
		if count > 0 {
			avgEdge := edgeSum / float64(count)
			avgLuma := lumaSum / float64(count)
			// Prefer low-edge, non-blown-out areas
			scores[slot] = avgEdge*3.0 + avgLuma*0.25
		}
	}
	return scores
}

// PickCommentSlot selects the cleanest non-colliding top-zone slot for an editor comment.
func PickCommentSlot(
	preferred string,
	sheet *ContactSheet,
	timestampSec float64,
	occupiedSlots map[TopCommentSlot]bool,
	prevSlot TopCommentSlot,
	commentIdx int,
) TopCommentSlot {
	var rects []SlotRect
	for slot, occ := range occupiedSlots {
		if occ {
			rects = append(rects, OverlaySlotRect(string(slot), 100))
		}
	}
	return PickCommentSlotRect(preferred, sheet, timestampSec, rects, prevSlot, commentIdx)
}

// PickCommentSlotRect selects the cleanest non-colliding top-zone slot using 2D bounding-box intersection
// against active overlays and prior comments (overriding explicit preferred placement if it collides).
func PickCommentSlotRect(
	preferred string,
	sheet *ContactSheet,
	timestampSec float64,
	activeRects []SlotRect,
	prevSlot TopCommentSlot,
	commentIdx int,
) TopCommentSlot {
	collides := func(slot TopCommentSlot) bool {
		sb := TopSlotRect(slot)
		for _, r := range activeRects {
			if rectsIntersect(sb, r, 0.02) {
				return true
			}
		}
		return false
	}

	pref := TopCommentSlot(strings.ToLower(strings.TrimSpace(preferred)))
	isExplicit := false
	for _, s := range allTopSlots {
		if pref == s {
			isExplicit = true
			break
		}
	}
	if isExplicit && !collides(pref) {
		return pref
	}

	var scores map[TopCommentSlot]float64
	if sheet != nil {
		scores = ScoreTopSlotsFromContactSheet(*sheet, timestampSec)
	}

	// Rank candidates by 2D collision + clutter score (or deterministic rotation if no contact sheet)
	type cand struct {
		slot    TopCommentSlot
		overlap float64
		score   float64
		order   int
	}
	freeCands := make([]cand, 0, len(allTopSlots))
	allCands := make([]cand, 0, len(allTopSlots))
	for i, s := range allTopSlots {
		sb := TopSlotRect(s)
		ov := 0.0
		for _, r := range activeRects {
			ov += rectOverlapArea(sb, r)
		}
		sc := 0.5 + float64((i+commentIdx)%len(allTopSlots))*0.05
		if val, ok := scores[s]; ok {
			sc = val
		}
		if s == prevSlot {
			sc += 1.5 // strong penalty for repeating the immediately preceding slot
		}
		c := cand{slot: s, overlap: ov, score: sc, order: (i + commentIdx) % len(allTopSlots)}
		allCands = append(allCands, c)
		if !collides(s) {
			freeCands = append(freeCands, c)
		}
	}
	pool := freeCands
	if len(pool) == 0 {
		pool = allCands
	}
	sort.Slice(pool, func(i, j int) bool {
		if math.Abs(pool[i].overlap-pool[j].overlap) > 1e-6 {
			return pool[i].overlap < pool[j].overlap
		}
		if math.Abs(pool[i].score-pool[j].score) < 1e-6 {
			return pool[i].order < pool[j].order
		}
		return pool[i].score < pool[j].score
	})
	return pool[0].slot
}

// CommentRotationDeg returns a subtle deterministic inward/outward tilt (-6°..+6°) for a comment slot.
func CommentRotationDeg(slot TopCommentSlot, commentIdx int) float64 {
	offsets := []float64{3.2, 4.8, 5.5, 4.0}
	mag := offsets[commentIdx%len(offsets)]
	switch slot {
	case SlotTopLeft, SlotUpperMidLeft:
		if commentIdx%2 == 0 {
			return -mag
		}
		return mag * 0.75
	case SlotTopRight, SlotUpperMidRight:
		if commentIdx%2 == 0 {
			return mag
		}
		return -mag * 0.75
	default: // center-top
		if commentIdx%2 == 0 {
			return -2.8
		}
		return 2.8
	}
}

var commentEmphRe = regexp.MustCompile(`\*([^*\n]+)\*`)

// FormatEditorCommentHTML wraps text in (...) if missing, escapes HTML, and turns *word* into yellow accent spans.
func FormatEditorCommentHTML(raw string) string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return ""
	}
	if !(strings.HasPrefix(clean, "(") && strings.HasSuffix(clean, ")")) {
		clean = "(" + clean + ")"
	}
	var b strings.Builder
	last := 0
	for _, m := range commentEmphRe.FindAllStringSubmatchIndex(clean, -1) {
		if m[0] > last {
			b.WriteString(html.EscapeString(clean[last:m[0]]))
		}
		b.WriteString(`<span class="sf-comment-hl">`)
		b.WriteString(html.EscapeString(clean[m[2]:m[3]]))
		b.WriteString(`</span>`)
		last = m[1]
	}
	if last < len(clean) {
		b.WriteString(html.EscapeString(clean[last:]))
	}
	return b.String()
}
