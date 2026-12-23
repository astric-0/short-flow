package editor

import "time"

type FormatMode string

const (
	FormatShort    FormatMode = "9:16"
	FormatLongForm FormatMode = "16:9"
)

type Project struct {
	ID            string          `json:"id"`
	Title         string          `json:"title"`
	Slug          string          `json:"slug"`
	Format        FormatMode      `json:"format"`
	Brief         string          `json:"brief"`
	Vibe          string          `json:"vibe"` // e.g., "gaming_fail", "chat_roast", "hype_clutch"
	Scenes        []Scene         `json:"scenes"`
	StyleMix      StyleMix        `json:"styleMix"`
	ActiveVersion int             `json:"activeVersion"`
	Versions      []VersionRecord `json:"versions"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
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
}

type Note struct {
	ID         string    `json:"id"`
	TimestampS float64   `json:"timestampSec"`
	Author     string    `json:"author"` // "user" | "ai"
	Kind       string    `json:"kind"`   // "feedback" | "meme" | "caption" | "sfx" | "cut"
	Text       string    `json:"text"`
	AssetPath  string    `json:"assetPath,omitempty"`
	Resolved   bool      `json:"resolved"`
	CreatedAt  time.Time `json:"createdAt"`
}

type VersionRecord struct {
	Version     int       `json:"version"`
	SpecFile    string    `json:"specFile"`    // relative: versions/v1.workflow.json
	DraftMP4    string    `json:"draftMp4"`    // relative: cache/v1_draft.mp4
	ReceiptFile string    `json:"receiptFile"` // relative: cache/v1_receipt.json
	Summary     string    `json:"summary"`
	CreatedAt   time.Time `json:"createdAt"`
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
	Kind              string    `json:"kind"` // "meme" | "gif" | "sfx" | "caption" | "pacing"
	Asset             string    `json:"asset,omitempty"`
	Action            string    `json:"action"` // "approved" | "swapped" | "rejected"
	SwappedFrom       string    `json:"swappedFrom,omitempty"`
	RetentionDeltaPct *float64  `json:"retentionDeltaPct,omitempty"`
}

type KinocutStatus struct {
	Installed bool   `json:"installed"`
	Command   string `json:"command"`
	Version   string `json:"version,omitempty"`
	Detail    string `json:"detail,omitempty"`
}
