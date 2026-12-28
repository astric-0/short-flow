package editor

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func DefaultChannelDNA() StyleProfile {
	return StyleProfile{
		Version:   1,
		ID:        "channel-dna",
		Source:    "self",
		Label:     "My Channel DNA",
		UpdatedAt: time.Now().UTC(),
		Constants: StyleConstants{
			AspectRatio:   "9:16",
			FramingPreset: "split_facecam_top",
			SafeZone:      SafeZone{TopPct: 12, BottomPct: 22, RightPct: 16},
			Captions: CaptionStyle{
				Font:           "Montserrat ExtraBold",
				WordsPerChunk:  [2]int{2, 4},
				YPositionPct:   76,
				HighlightRule:  "emphasis_and_punchlines",
				PrimaryColor:   "#FFFFFF",
				AccentColor:    "#FFE14D",
				StrokePx:       4,
				TimingOffsetMs: -40,
				AnimationStyle: "word_highlight",
			},
			Audio: AudioDefaults{
				TargetLUFS:          -14,
				BGMDuckDB:           -16,
				CutMusicOnPunchline: true,
				SFXPalette:          "subtle_whooshes",
			},
		},
		Pacing: StylePacing{
			TargetDurationSec:      [2]int{25, 45},
			AvgCutIntervalSec:      2.8,
			DeadAirCutMs:           350,
			PreserveAwkwardSilence: true,
			HookPattern:            "mid_action_cold_open",
			EndingStyle:            "abrupt_cut",
			HumorLevel:             2,
		},
	}
}

func (s *Service) ListStyleProfiles() ([]StyleProfile, error) {
	dir := filepath.Join(s.skillDir, "styles")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []StyleProfile{DefaultChannelDNA()}, nil
		}
		return nil, err
	}
	var out []StyleProfile
	hasBase := false
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var sp StyleProfile
		if readJSON(filepath.Join(dir, e.Name()), &sp) == nil {
			if sp.ID == "channel-dna" {
				hasBase = true
			}
			out = append(out, sp)
		}
	}
	if !hasBase {
		out = append([]StyleProfile{DefaultChannelDNA()}, out...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Source == "self" && out[j].Source != "self" {
			return true
		}
		if out[i].Source != "self" && out[j].Source == "self" {
			return false
		}
		return out[i].Label < out[j].Label
	})
	return out, nil
}

// BuildDirectorContext builds the compact 3-layer prompt context:
// 1) What the user wants (Project Brief + Order + Notes)
// 2) What the user likes (Base Channel DNA + Playbook + Recent Approved Learnings)
// 3) What the user might like (Explicit Reference StyleMix Overlays + Cooldown list)
func (s *Service) BuildDirectorContext(p Project, notes []Note) (string, error) {
	baseID := p.StyleMix.Base
	if baseID == "" {
		baseID = "channel-dna"
	}
	baseProfile, err := s.LoadStyleProfile(baseID)
	if err != nil {
		baseProfile = DefaultChannelDNA()
	}

	var b strings.Builder
	b.WriteString("## 1. WHAT THE USER WANTS (HIGHEST PRIORITY)\n")
	fmt.Fprintf(&b, "- Format: %s | Vibe: %s\n", p.Format, p.Vibe)
	fmt.Fprintf(&b, "- Brief: %s\n", strings.TrimSpace(p.Brief))
	b.WriteString("- Storyboard Order:\n")
	for si, sc := range p.Scenes {
		fmt.Fprintf(&b, "  Scene %d (%s):\n", si+1, sc.Title)
		for ci, c := range sc.Clips {
			fmt.Fprintf(&b, "    %d. [%s] %s (%.1fs, framing=%s) — %s\n",
				ci+1, c.ID, c.Label, c.DurationSec, c.FramingPreset, truncate(c.Transcript, 120))
		}
	}
	if len(notes) > 0 {
		b.WriteString("- Active Timestamped Notes:\n")
		for _, n := range notes {
			if !n.Resolved {
				fmt.Fprintf(&b, "  - @%.1fs [%s/%s]: %s\n", n.TimestampS, n.Author, n.Kind, n.Text)
			}
		}
	}

	b.WriteString("\n## 2. WHAT THE USER LIKES (BASE CHANNEL DNA — KEEP BY DEFAULT)\n")
	baseJSON, _ := json.MarshalIndent(baseProfile, "", "  ")
	b.Write(baseJSON)
	b.WriteString("\n")

	if playbook, err := os.ReadFile(filepath.Join(s.skillDir, "editing-playbook.md")); err == nil && len(playbook) > 0 {
		b.WriteString("\n### Distilled Editing Playbook:\n")
		b.WriteString(strings.TrimSpace(string(playbook)))
		b.WriteString("\n")
	}

	learnings, _ := s.RecentLearnings(p.Vibe, 8)
	if len(learnings) > 0 {
		b.WriteString("\n### Recent Approved/Swapped Patterns:\n")
		for _, l := range learnings {
			fmt.Fprintf(&b, "- [%s | origin:%s] beat=%q kind=%s asset=%q action=%s\n",
				l.Vibe, l.Origin, l.Beat, l.Kind, l.Asset, l.Action)
		}
	}

	if cooldown := s.RecentApprovedAssetsForProject(3, p.ID); len(cooldown) > 0 {
		b.WriteString("\n### Cooldown Assets (Avoid repeating back-to-back unless user asks):\n")
		for _, asset := range cooldown {
			fmt.Fprintf(&b, "- %s\n", asset)
		}
	}

	if len(p.StyleMix.Imports) > 0 {
		b.WriteString("\n## 3. WHAT THE USER MIGHT LIKE (BORROWED REFERENCE OVERLAYS)\n")
		b.WriteString("Apply ONLY the listed borrowed slots from each reference creator. Keep all other traits from Base Channel DNA.\n")
		for _, imp := range p.StyleMix.Imports {
			ref, err := s.LoadStyleProfile(imp.ProfileID)
			if err != nil {
				continue
			}
			fmt.Fprintf(&b, "\n### Reference: %s (weight: %.2f, borrow: %s)\n", imp.Label, imp.Weight, strings.Join(imp.Borrow, ", "))
			if imp.Note != "" {
				fmt.Fprintf(&b, "User Note: %s\n", imp.Note)
			}
			refJSON, _ := json.MarshalIndent(ref, "", "  ")
			b.Write(refJSON)
			b.WriteString("\n")
		}
	}

	return b.String(), nil
}

func (s *Service) AppendLearning(entry LearningEntry) error {
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	path := filepath.Join(s.skillDir, "editing-learnings.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

func (s *Service) RecentLearnings(vibe string, limit int) ([]LearningEntry, error) {
	path := filepath.Join(s.skillDir, "editing-learnings.jsonl")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var all []LearningEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e LearningEntry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			if vibe == "" || e.Vibe == vibe || e.Vibe == "" {
				all = append(all, e)
			}
		}
	}
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all, nil
}

// RecentApprovedAssets returns up to N most recently approved meme/gif/sfx asset paths
// so the AI avoids pattern fatigue across consecutive Shorts.
func (s *Service) RecentApprovedAssets(limit int) []string {
	return s.RecentApprovedAssetsForProject(limit, "")
}

// RecentApprovedAssetsForProject returns up to N recently approved assets while never placing
// the current project's own BGM on cooldown.
func (s *Service) RecentApprovedAssetsForProject(limit int, currentProjectID string) []string {
	entries, err := s.RecentLearnings("", 25)
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	for i := len(entries) - 1; i >= 0 && len(out) < limit; i-- {
		e := entries[i]
		if e.Kind == "bgm" && currentProjectID != "" && e.ProjectID == currentProjectID {
			continue
		}
		if e.Action == "approved" && e.Asset != "" && !seen[e.Asset] {
			seen[e.Asset] = true
			out = append(out, e.Asset)
		}
	}
	return out
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
