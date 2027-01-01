package clips

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// UnmarshalJSON tolerates AI-emitted string equivalents for numeric/bool fields
// (e.g. fontWeight: "bold" / "900", pixelSize: "76px", rotation: "-3.5deg", italic: "true").
func (e *CaptionExpression) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		*e = CaptionExpression{}
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	*e = CaptionExpression{
		Emotion:        unmarshalFlexString(raw["emotion"]),
		Rationale:      unmarshalFlexString(raw["rationale"]),
		FontFamily:     unmarshalFlexString(raw["fontFamily"]),
		FontWeight:     unmarshalFlexWeight(raw["fontWeight"]),
		Italic:         unmarshalFlexBool(raw["italic"]),
		TextCase:       unmarshalFlexString(raw["textCase"]),
		PixelSize:      unmarshalFlexPixelSize(raw["pixelSize"]),
		LetterSpacing:  unmarshalFlexFloat(raw["letterSpacing"]),
		LineHeight:     unmarshalFlexFloat(raw["lineHeight"]),
		Color:          unmarshalFlexString(raw["color"]),
		OutlineColor:   unmarshalFlexString(raw["outlineColor"]),
		OutlineWidth:   unmarshalFlexFloat(raw["outlineWidth"]),
		ShadowStyle:    unmarshalFlexString(raw["shadowStyle"]),
		ShadowColor:    unmarshalFlexString(raw["shadowColor"]),
		AccentRule:     unmarshalFlexString(raw["accentRule"]),
		AccentColor:    unmarshalFlexString(raw["accentColor"]),
		HighlightPill:  unmarshalFlexBool(raw["highlightPill"]),
		HighlightColor: unmarshalFlexString(raw["highlightColor"]),
		Rotation:       unmarshalFlexFloat(raw["rotation"]),
		ScalePeak:      unmarshalFlexFloat(raw["scalePeak"]),
		Opacity:        unmarshalFlexFloat(raw["opacity"]),
		YOffsetPct:     unmarshalFlexFloat(raw["yOffsetPct"]),
		AnimIn:         unmarshalFlexString(raw["animIn"]),
		AnimOut:        unmarshalFlexString(raw["animOut"]),
		Multiline:      unmarshalFlexBool(raw["multiline"]),
	}
	return nil
}

func unmarshalFlexString(r json.RawMessage) string {
	if len(r) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(r, &s) == nil {
		return s
	}
	return ""
}

func unmarshalFlexBool(r json.RawMessage) bool {
	if len(r) == 0 {
		return false
	}
	var b bool
	if json.Unmarshal(r, &b) == nil {
		return b
	}
	var s string
	if json.Unmarshal(r, &s) == nil {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true", "1", "yes":
			return true
		}
	}
	return false
}

func unmarshalFlexFloat(r json.RawMessage) float64 {
	if len(r) == 0 {
		return 0
	}
	var f float64
	if json.Unmarshal(r, &f) == nil {
		return f
	}
	var s string
	if json.Unmarshal(r, &s) == nil {
		clean := strings.ToLower(strings.TrimSpace(s))
		for _, suf := range []string{"px", "deg", "%", "em", "s"} {
			clean = strings.TrimSuffix(clean, suf)
		}
		clean = strings.TrimSpace(clean)
		if v, err := strconv.ParseFloat(clean, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v
		}
	}
	return 0
}

func unmarshalFlexWeight(r json.RawMessage) int {
	if v := unmarshalFlexFloat(r); v > 0 {
		return int(math.Round(v))
	}
	s := strings.ToLower(strings.TrimSpace(unmarshalFlexString(r)))
	switch s {
	case "thin":
		return 100
	case "light":
		return 300
	case "normal", "regular":
		return 400
	case "medium":
		return 500
	case "semibold", "semi-bold", "demibold":
		return 600
	case "bold":
		return 700
	case "extrabold", "extra-bold", "heavy":
		return 800
	case "black":
		return 900
	}
	return 0
}

func unmarshalFlexPixelSize(r json.RawMessage) int {
	if v := unmarshalFlexFloat(r); v > 0 {
		return int(math.Round(v))
	}
	s := strings.ToLower(strings.TrimSpace(unmarshalFlexString(r)))
	switch s {
	case "small", "sm":
		return 44
	case "medium", "md", "normal":
		return 60
	case "large", "lg":
		return 78
	case "xl", "xlarge", "huge":
		return 92
	}
	return 0
}
