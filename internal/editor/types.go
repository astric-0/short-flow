package editor

import (
	"strings"
	"time"
)

type FormatMode string

const (
	FormatShort    FormatMode = "9:16"
	FormatLongForm FormatMode = "16:9"
)

// EditScope gates which AI Director & Drift editing dimensions are active for a project.
// Nil *EditScope on legacy project.json files resolves via DefaultEditScope() (all true).
type EditScope struct {
	Cuts     bool `json:"cuts"`
	Captions bool `json:"captions"`
	Comments bool `json:"comments"`
	Memes    bool `json:"memes"`
	Zooms    bool `json:"zooms"`
	SFX      bool `json:"sfx"`
	BGM      bool `json:"bgm"`
}

// DefaultEditScope returns the full all-enabled scope used by legacy or default projects.
func DefaultEditScope() EditScope {
	return EditScope{
		Cuts:     true,
		Captions: true,
		Comments: true,
		Memes:    true,
		Zooms:    true,
		SFX:      true,
		BGM:      true,
	}
}

// EffectiveScope returns the project's configured EditScope, defaulting all 7 flags to true when unset.
func (p Project) EffectiveScope() EditScope {
	if p.Scope == nil {
		return DefaultEditScope()
	}
	return *p.Scope
}

// AllowsNoteKind reports whether a note or cue suggestion kind is permitted by this EditScope.
func (s EditScope) AllowsNoteKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "gif", "cutaway", "meme":
		return s.Memes
	case "comment":
		return s.Comments
	case "zoom":
		return s.Zooms
	case "sfx":
		return s.SFX
	case "cut":
		return s.Cuts
	case "caption":
		return s.Captions
	case "cut_bgm":
		return s.BGM
	case "overlay":
		return s.Memes || s.Comments
	default:
		// "hook", "feedback", and general planning notes always stay enabled.
		return true
	}
}

// AllowsNote reports whether an individual cue/note (taking AssetPath into account for overlays) is permitted.
func (s EditScope) AllowsNote(n Note) bool {
	k := strings.ToLower(strings.TrimSpace(n.Kind))
	if k == "overlay" && strings.TrimSpace(n.AssetPath) != "" {
		return s.Memes
	}
	return s.AllowsNoteKind(k)
}

// CaptionBaseline defines project-wide static caption defaults editable from the CC tab top bar.
type CaptionBaseline struct {
	Font             string `json:"font,omitempty"`
	PrimaryColor     string `json:"primaryColor,omitempty"`
	AccentColor      string `json:"accentColor,omitempty"`
	HighlightRule    string `json:"highlightRule,omitempty"` // "karaoke" | "firstWord" | "none"
	HighlightPill    bool   `json:"highlightPill,omitempty"`
	MainYPositionPct int    `json:"mainYPositionPct,omitempty"`
	TeammateColor    string `json:"teammateColor,omitempty"`
	TeammateSide     string `json:"teammateSide,omitempty"` // "sides" | "off"
}

type Project struct {
	ID              string           `json:"id"`
	Title           string           `json:"title"`
	Slug            string           `json:"slug"`
	Format          FormatMode       `json:"format"`
	Brief           string           `json:"brief"`
	Vibe            string           `json:"vibe"` // e.g., "gaming_fail", "chat_roast", "hype_clutch"
	Scope           *EditScope       `json:"scope,omitempty"`
	CaptionBaseline *CaptionBaseline `json:"captionBaseline,omitempty"`
	KeepRanges      []TimeRange      `json:"keepRanges,omitempty"`
	Scenes          []Scene          `json:"scenes"`
	StyleMix        StyleMix         `json:"styleMix"`
	ActiveVersion   int              `json:"activeVersion"`
	Versions        []VersionRecord  `json:"versions"`
	CreatedAt       time.Time        `json:"createdAt"`
	UpdatedAt       time.Time        `json:"updatedAt"`
}

// Scene supports 1 default scene for Shorts and multiple collapsible chapters for Long-Form.
type Scene struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Clips []ClipItem `json:"clips"`
}

type ClipItem struct {
	ID            string  `json:"id"`
	SourcePath    string  `json:"sourcePath"`
	SourceOrigin  string  `json:"sourceOrigin"` // "local" | "clips_studio" | "obs"
	Label         string  `json:"label"`
	TrimStartSec  float64 `json:"trimStartSec"`
	TrimEndSec    float64 `json:"trimEndSec"` // 0 means full duration
	DurationSec   float64 `json:"durationSec"`
	Transcript    string  `json:"transcript"`
	FramingPreset string  `json:"framingPreset"` // "split_facecam_top" | "center_crop" | "blur_bg"
	Width         int     `json:"width,omitempty"`
	Height        int     `json:"height,omitempty"`
	FPS           float64 `json:"fps,omitempty"`
	HasAudio      bool    `json:"hasAudio,omitempty"`
	IntelStatus   string  `json:"intelStatus,omitempty"` // "" | "pending" | "ready" | "error"
}

type Note struct {
	ID             string    `json:"id"`
	ClipID         string    `json:"clipId,omitempty"`
	TimestampS     float64   `json:"timestampSec"`
	DurationSec    float64   `json:"durationSec,omitempty"`
	Author         string    `json:"author"` // "user" | "ai"
	Kind           string    `json:"kind"`   // "gif" | "cutaway" | "meme" | "comment" | "zoom" | "sfx" | "cut" | "hook" | "overlay" | "caption" | "feedback"
	Label          string    `json:"label,omitempty"`
	Text           string    `json:"text"`
	AssetPath      string    `json:"assetPath,omitempty"`
	Placement      string    `json:"placement,omitempty"` // "top-left" | "top-right" | "center-top" | "full"
	ScalePct       int       `json:"scalePct,omitempty"`  // 40..160 (0 -> default 100%)
	Effect         string    `json:"effect,omitempty"`    // "" | "standard" | "slam" | "scream_escalate" | "whisper"
	RemoveBG       bool      `json:"removeBg,omitempty"`
	Origin         string    `json:"origin,omitempty"` // "user" | "ai"
	Locked         bool      `json:"locked,omitempty"`
	ZoomScale      float64   `json:"zoomScale,omitempty"`
	Volume         float64   `json:"volume,omitempty"`
	Muted          *bool     `json:"muted,omitempty"`
	Reason         string    `json:"reason,omitempty"`
	SuggestedQuery string    `json:"suggestedQuery,omitempty"`
	Resolved       bool      `json:"resolved"`
	CreatedAt      time.Time `json:"createdAt"`
}

// BlueprintState persists tombstones for removed AI cues/assets so future turns do not resurrect them.
type BlueprintState struct {
	ExcludedCues   []string `json:"excludedCues,omitempty"`
	ExcludedAssets []string `json:"excludedAssets,omitempty"`
}

type VersionRecord struct {
	Version   int       `json:"version"`
	DriftFile string    `json:"driftFile,omitempty"` // relative: versions/v1.drift
	DraftMP4  string    `json:"draftMp4"`            // relative: cache/v1_drift_draft_*.mp4
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"createdAt"`
}

// StyleProfile represents either the user's own Channel DNA ("self")
// or a read-only reference creator profile ("reference").
type StyleProfile struct {
	Version    int                   `json:"version"`
	ID         string                `json:"id"`     // "channel-dna" or "ref-<slug>"
	Source     string                `json:"source"` // "self" | "reference"
	Label      string                `json:"label"`
	SourceURLs []string              `json:"sourceUrls,omitempty"`
	UpdatedAt  time.Time             `json:"updatedAt"`
	Constants  StyleConstants        `json:"constants"`
	Pacing     StylePacing           `json:"pacing"`
	VibeRules  map[string]VibePreset `json:"vibeRules,omitempty"`
}

type StyleConstants struct {
	AspectRatio   string        `json:"aspectRatio"`
	FramingPreset string        `json:"framingPreset"`
	SafeZone      SafeZone      `json:"safeZone"`
	Captions      CaptionStyle  `json:"captions"`
	Audio         AudioDefaults `json:"audio"`
}

type SafeZone struct {
	TopPct    int `json:"topPct"`
	BottomPct int `json:"bottomPct"`
	RightPct  int `json:"rightPct"`
}

type CaptionStyle struct {
	Font           string `json:"font"`
	WordsPerChunk  [2]int `json:"wordsPerChunk"`
	YPositionPct   int    `json:"yPositionPct"`
	HighlightRule  string `json:"highlightRule"`
	PrimaryColor   string `json:"primaryColor"`
	AccentColor    string `json:"accentColor"`
	StrokePx       int    `json:"strokePx"`
	TimingOffsetMs int    `json:"timingOffsetMs"`
	AnimationStyle string `json:"animationStyle,omitempty"` // e.g., "pop_scale", "word_highlight", "static_bold"
}

type AudioDefaults struct {
	TargetLUFS          float64 `json:"targetLufs"`
	BGMDuckDB           float64 `json:"bgmDuckDb"`
	CutMusicOnPunchline bool    `json:"cutMusicOnPunchline"`
	SFXPalette          string  `json:"sfxPalette,omitempty"` // e.g., "subtle_whooshes", "meme_heavy", "clean_game_audio"
}

type StylePacing struct {
	TargetDurationSec      [2]int  `json:"targetDurationSec"`
	AvgCutIntervalSec      float64 `json:"avgCutIntervalSec"`
	DeadAirCutMs           int     `json:"deadAirCutMs"`
	PreserveAwkwardSilence bool    `json:"preserveAwkwardSilence"`
	HookPattern            string  `json:"hookPattern"`
	EndingStyle            string  `json:"endingStyle,omitempty"` // "abrupt_cut" | "clean_payoff" | "seamless_loop"
	HumorLevel             int     `json:"humorLevel,omitempty"`  // 1=Chill, 2=Witty, 3=Sarcastic, 4=Roast
}

type VibePreset struct {
	MemeStyle    string `json:"memeStyle"`
	SFXIntensity string `json:"sfxIntensity"`
	CaptionBurst string `json:"captionBurst"`
}

// StyleMix blends the user's base Channel DNA with explicit borrowed slots from reference creators.
type StyleMix struct {
	Base    string        `json:"base"` // default: "channel-dna"
	Imports []StyleImport `json:"imports,omitempty"`
}

type StyleImport struct {
	ProfileID string   `json:"profileId"`
	Label     string   `json:"label"`
	Borrow    []string `json:"borrow"` // e.g., "pacing", "caption_timing", "caption_look", "memes_sfx", "framing"
	Weight    float64  `json:"weight"` // 0.0 - 1.0
	Note      string   `json:"note,omitempty"`
}

// LearningEntry is appended to skill/editing-learnings.jsonl.
type LearningEntry struct {
	Timestamp         time.Time `json:"ts"`
	ProjectID         string    `json:"project"`
	Origin            string    `json:"origin"` // "self" or "ref-<slug>"
	Vibe              string    `json:"vibe"`
	Beat              string    `json:"beat"`
	Kind              string    `json:"kind"` // "meme" | "gif" | "sfx" | "bgm" | "caption" | "pacing"
	Asset             string    `json:"asset,omitempty"`
	Action            string    `json:"action"` // "approved" | "swapped" | "rejected"
	SwappedFrom       string    `json:"swappedFrom,omitempty"`
	RetentionDeltaPct *float64  `json:"retentionDeltaPct,omitempty"`
}

// BGMSegment defines a single BGM act/range for multi-act long-form videos.
type BGMSegment struct {
	StartSec        float64 `json:"startSec"`
	EndSec          float64 `json:"endSec"`
	Path            string  `json:"path"`
	Name            string  `json:"name,omitempty"`
	VolumeDB        float64 `json:"volumeDb"`
	StartOffsetSec  float64 `json:"startOffsetSec,omitempty"`
	License         string  `json:"license,omitempty"`
	AttributionText string  `json:"attributionText,omitempty"`
	Artist          string  `json:"artist,omitempty"`
	Source          string  `json:"source,omitempty"`
}

// BGMConfig persists the optional background music track(s) and dynamic ducking settings.
type BGMConfig struct {
	Path            string       `json:"path,omitempty"`
	Name            string       `json:"name,omitempty"`
	VolumeDB        float64      `json:"volumeDb"`
	Enabled         bool         `json:"enabled"`
	Notes           string       `json:"notes,omitempty"`
	License         string       `json:"license,omitempty"`
	AttributionText string       `json:"attributionText,omitempty"`
	Artist          string       `json:"artist,omitempty"`
	Source          string       `json:"source,omitempty"`
	AutoDuck        *bool        `json:"autoDuck,omitempty"`
	DuckDepthDB     float64      `json:"duckDepthDb,omitempty"`
	CutOnPunchline  *bool        `json:"cutOnPunchline,omitempty"`
	StartOffsetSec  float64      `json:"startOffsetSec,omitempty"`
	IntegratedLUFS  float64      `json:"integratedLufs,omitempty"`
	Segments        []BGMSegment `json:"segments,omitempty"`
}

// AutoDuckEnabled returns true unless AutoDuck was explicitly set to false.
func (c BGMConfig) AutoDuckEnabled() bool {
	if c.AutoDuck == nil {
		return true
	}
	return *c.AutoDuck
}

// CutOnPunchlineEnabled returns true unless CutOnPunchline was explicitly set to false.
func (c BGMConfig) CutOnPunchlineEnabled() bool {
	if c.CutOnPunchline == nil {
		return true
	}
	return *c.CutOnPunchline
}
