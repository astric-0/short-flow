package editor

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const blueprintStateFile = "blueprint_state.json"

func NormalizeAssetKey(p string) string {
	clean := strings.TrimSpace(p)
	if clean == "" {
		return ""
	}
	return strings.ToLower(filepath.ToSlash(filepath.Clean(clean)))
}

func LoadBlueprintState(projectDir string) BlueprintState {
	var st BlueprintState
	_ = readJSON(filepath.Join(projectDir, blueprintStateFile), &st)
	return st
}

func SaveBlueprintState(projectDir string, st BlueprintState) error {
	return writeJSONAtomic(filepath.Join(projectDir, blueprintStateFile), st)
}

func appendUniqueString(list []string, vals ...string) []string {
	seen := make(map[string]bool, len(list))
	for _, x := range list {
		seen[x] = true
	}
	for _, v := range vals {
		if v != "" && !seen[v] {
			seen[v] = true
			list = append(list, v)
		}
	}
	return list
}

func RecordCueTombstone(st *BlueprintState, cueID, assetPath string) {
	if st == nil {
		return
	}
	if id := strings.TrimSpace(cueID); id != "" {
		st.ExcludedCues = appendUniqueString(st.ExcludedCues, id)
	}
	if ak := NormalizeAssetKey(assetPath); ak != "" {
		st.ExcludedAssets = appendUniqueString(st.ExcludedAssets, ak)
	}
}

func ClearAssetTombstone(st *BlueprintState, assetPath string) {
	if st == nil {
		return
	}
	ak := NormalizeAssetKey(assetPath)
	if ak == "" {
		return
	}
	out := make([]string, 0, len(st.ExcludedAssets))
	for _, ex := range st.ExcludedAssets {
		if NormalizeAssetKey(ex) != ak {
			out = append(out, ex)
		}
	}
	st.ExcludedAssets = out
}

func IsCueTombstoned(st BlueprintState, cueID, assetPath string) bool {
	id := strings.TrimSpace(cueID)
	if id != "" {
		for _, ex := range st.ExcludedCues {
			if ex == id {
				return true
			}
		}
	}
	if ak := NormalizeAssetKey(assetPath); ak != "" {
		for _, ex := range st.ExcludedAssets {
			if NormalizeAssetKey(ex) == ak {
				return true
			}
		}
	}
	return false
}

func DefaultCueDuration(kind string) float64 {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "zoom":
		return 1.2
	case "sfx":
		return 1.5
	case "cutaway":
		return 2.5
	case "comment":
		return 2.8
	default:
		return 2.0
	}
}

func NormalizePlacement(raw, kind string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	p := strings.ToLower(strings.TrimSpace(raw))
	switch p {
	case "top-left", "top-right", "center-top", "full":
		return p
	}
	if k == "cutaway" {
		return "full"
	}
	if k == "hook" || k == "comment" {
		return "center-top"
	}
	return "top-right"
}

func ClampNoteFields(n *Note, totalDurationSec float64) {
	if n == nil {
		return
	}
	n.Kind = strings.ToLower(strings.TrimSpace(n.Kind))
	if n.Kind == "" {
		n.Kind = "feedback"
	}
	if n.Author == "" {
		n.Author = "ai"
	}
	if n.Origin == "" {
		n.Origin = n.Author
	}
	if totalDurationSec <= 0 {
		totalDurationSec = 3600
	}
	if n.TimestampS < 0 {
		n.TimestampS = 0
	}
	if n.TimestampS > totalDurationSec {
		n.TimestampS = math.Max(0, totalDurationSec-0.5)
	}
	n.TimestampS = math.Round(n.TimestampS*100) / 100

	dur := n.DurationSec
	if dur <= 0 {
		if n.Kind == "comment" && strings.TrimSpace(n.Text) != "" {
			wc := len(strings.Fields(strings.TrimSpace(n.Text)))
			dur = math.Max(2.6, math.Min(4.4, 1.4+0.34*float64(wc)))
		} else {
			dur = DefaultCueDuration(n.Kind)
		}
	}
	maxDur := math.Min(10.0, math.Max(0.3, totalDurationSec-n.TimestampS))
	if dur < 0.3 {
		dur = 0.3
	}
	if dur > maxDur {
		dur = maxDur
	}
	n.DurationSec = math.Round(dur*100) / 100

	if n.ScalePct < 0 {
		n.ScalePct = 0
	}
	if n.ScalePct > 0 {
		if n.ScalePct < 40 {
			n.ScalePct = 40
		} else if n.ScalePct > 160 {
			n.ScalePct = 160
		}
	}

	if n.Kind == "zoom" {
		if n.ZoomScale <= 0 {
			n.ZoomScale = 1.18
		}
		if n.ZoomScale < 1.05 {
			n.ZoomScale = 1.05
		}
		if n.ZoomScale > 1.45 {
			n.ZoomScale = 1.45
		}
		n.ZoomScale = math.Round(n.ZoomScale*100) / 100
	}

	if n.Kind == "sfx" || n.Kind == "cutaway" || n.Kind == "meme" {
		if n.Volume <= 0 {
			n.Volume = 0.85
		}
		if n.Volume > 1.0 {
			n.Volume = 1.0
		}
	}

	if n.Kind == "gif" || n.Kind == "overlay" || n.Kind == "meme" || n.Kind == "cutaway" || n.Kind == "hook" {
		n.Placement = NormalizePlacement(n.Placement, n.Kind)
	}
	if n.Muted == nil && (n.Kind == "cutaway" || n.Kind == "overlay" || n.Kind == "meme") {
		defaultMuted := n.Placement != "full"
		n.Muted = &defaultMuted
	}
}

// SanitizeAndMergeAICues enforces locked-cue preservation, tombstone rejection, deduplication,
// unlocked comment replacement, and bounds clamping before writing notes.json.
func SanitizeAndMergeAICues(
	existing []Note,
	incoming []Note,
	state BlueprintState,
	totalDurationSec float64,
	replaceCommentsOpt ...bool,
) ([]Note, []string) {
	replaceComments := len(replaceCommentsOpt) > 0 && replaceCommentsOpt[0]
	merged := make([]Note, 0, len(existing))
	hasIncomingComment := false
	for _, n := range incoming {
		if strings.EqualFold(strings.TrimSpace(n.Kind), "comment") {
			hasIncomingComment = true
			break
		}
	}
	for _, ex := range existing {
		if replaceComments && hasIncomingComment && !ex.Locked && strings.EqualFold(strings.TrimSpace(ex.Kind), "comment") {
			continue
		}
		merged = append(merged, ex)
	}

	lockedByID := make(map[string]bool)
	for _, ex := range existing {
		if ex.Locked {
			lockedByID[ex.ID] = true
		}
	}

	var dropped []string
	now := time.Now().UTC()
	for i, n := range incoming {
		if strings.TrimSpace(n.Text) == "" && strings.TrimSpace(n.AssetPath) == "" && strings.TrimSpace(n.SuggestedQuery) == "" && n.Kind != "zoom" {
			continue
		}
		if n.ID != "" && lockedByID[n.ID] {
			dropped = append(dropped, fmt.Sprintf("preserved locked cue %s", n.ID))
			continue
		}
		if IsCueTombstoned(state, n.ID, n.AssetPath) {
			dropped = append(dropped, fmt.Sprintf("rejected tombstoned cue %s (%s)", n.ID, n.AssetPath))
			continue
		}
		if n.Author == "" {
			n.Author = "ai"
		}
		if n.Origin == "" {
			n.Origin = "ai"
		}
		if n.ID == "" {
			n.ID = fmt.Sprintf("cue-%d-%d", time.Now().UnixNano(), i)
		}
		if n.CreatedAt.IsZero() {
			n.CreatedAt = now
		}
		ClampNoteFields(&n, totalDurationSec)

		// Preserve any locked cue that overlaps closely with an incoming AI zoom on the same beat.
		if n.Kind == "zoom" {
			overlapsLockedZoom := false
			for _, ex := range merged {
				if ex.Locked && ex.Kind == "zoom" && math.Abs(ex.TimestampS-n.TimestampS) < 0.5 {
					overlapsLockedZoom = true
					break
				}
			}
			if overlapsLockedZoom {
				dropped = append(dropped, fmt.Sprintf("preserved locked zoom near %.1fs", n.TimestampS))
				continue
			}
		}

		// When an unlocked comment arrives within +/-2.5s of an existing unlocked comment, replace it in place.
		if n.Kind == "comment" && !replaceComments {
			replacedIdx := -1
			for idx, ex := range merged {
				if !ex.Locked && ex.Kind == "comment" && math.Abs(ex.TimestampS-n.TimestampS) <= 2.5 {
					replacedIdx = idx
					break
				}
			}
			if replacedIdx >= 0 {
				if n.Label == "" && merged[replacedIdx].Label != "" {
					n.Label = merged[replacedIdx].Label
				}
				if n.ScalePct <= 0 && merged[replacedIdx].ScalePct > 0 {
					n.ScalePct = merged[replacedIdx].ScalePct
				}
				merged[replacedIdx] = n
				continue
			}
		}

		dup := false
		for _, ex := range merged {
			if ex.Kind == n.Kind &&
				strings.TrimSpace(ex.Text) == strings.TrimSpace(n.Text) &&
				NormalizeAssetKey(ex.AssetPath) == NormalizeAssetKey(n.AssetPath) &&
				math.Abs(ex.TimestampS-n.TimestampS) < 0.25 {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		merged = append(merged, n)
	}

	sort.Slice(merged, func(i, j int) bool { return merged[i].TimestampS < merged[j].TimestampS })
	return merged, dropped
}

func (s *Service) UpdateNote(projectID string, updated Note, totalDurationSec float64) ([]Note, error) {
	notes, err := s.LoadNotes(projectID)
	if err != nil {
		return nil, err
	}
	projectDir := s.ProjectDir(projectID)
	st := LoadBlueprintState(projectDir)
	if strings.TrimSpace(updated.AssetPath) != "" {
		ClearAssetTombstone(&st, updated.AssetPath)
		_ = SaveBlueprintState(projectDir, st)
	}
	ClampNoteFields(&updated, totalDurationSec)

	found := false
	for i := range notes {
		if notes[i].ID == updated.ID {
			if updated.CreatedAt.IsZero() {
				updated.CreatedAt = notes[i].CreatedAt
			}
			notes[i] = updated
			found = true
			break
		}
	}
	if !found {
		if updated.ID == "" {
			updated.ID = fmt.Sprintf("note-%d", time.Now().UnixNano())
		}
		if updated.CreatedAt.IsZero() {
			updated.CreatedAt = time.Now().UTC()
		}
		notes = append(notes, updated)
	}
	return notes, s.SaveNotes(projectID, notes)
}

func (s *Service) DeleteNoteWithTombstone(projectID, noteID string, tombstone bool) ([]Note, error) {
	notes, err := s.LoadNotes(projectID)
	if err != nil {
		return nil, err
	}
	projectDir := s.ProjectDir(projectID)
	st := LoadBlueprintState(projectDir)
	out := make([]Note, 0, len(notes))
	for _, n := range notes {
		if n.ID == noteID {
			if tombstone {
				RecordCueTombstone(&st, n.ID, n.AssetPath)
			}
			continue
		}
		out = append(out, n)
	}
	if tombstone {
		_ = SaveBlueprintState(projectDir, st)
	}
	return out, s.SaveNotes(projectID, out)
}

func (s *Service) ToggleNoteLock(projectID, noteID string, locked bool) ([]Note, error) {
	notes, err := s.LoadNotes(projectID)
	if err != nil {
		return nil, err
	}
	for i := range notes {
		if notes[i].ID == noteID {
			notes[i].Locked = locked
			break
		}
	}
	return notes, s.SaveNotes(projectID, notes)
}
