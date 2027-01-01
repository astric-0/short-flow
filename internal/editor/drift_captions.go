package editor

import (
	"fmt"
	"math"
	"short-flow/internal/clips"
	"strings"
)

type mainCapItem struct {
	chunk  CaptionChunk
	clipID string
}

type tmCapItem struct {
	chunk   CaptionChunk
	speaker string
}

func resolveStaticBaseline(base *CaptionBaseline, style StyleProfile, h, w int) (font, primaryCol, accentCol, hlRule string, hlPill bool, baseY float64, tmCol string, tmSides bool) {
	primaryCol = toDriftColor(style.Constants.Captions.PrimaryColor, "#ffffffff")
	accentCol = toDriftColor(style.Constants.Captions.AccentColor, "#ffffe600")
	font = strings.TrimSpace(style.Constants.Captions.Font)
	if font == "" {
		font = "Montserrat"
	}
	hlRule = "karaoke"
	tmCol = "#ffe2e8f0"
	tmSides = true

	yPct := style.Constants.Captions.YPositionPct
	if base != nil {
		if strings.TrimSpace(base.Font) != "" {
			font = strings.TrimSpace(base.Font)
		}
		if strings.TrimSpace(base.PrimaryColor) != "" {
			primaryCol = toDriftColor(base.PrimaryColor, primaryCol)
		}
		if strings.TrimSpace(base.AccentColor) != "" {
			accentCol = toDriftColor(base.AccentColor, accentCol)
		}
		if r := strings.TrimSpace(base.HighlightRule); r != "" {
			hlRule = r
		}
		hlPill = base.HighlightPill
		if base.MainYPositionPct > 0 {
			yPct = base.MainYPositionPct
		}
		if strings.TrimSpace(base.TeammateColor) != "" {
			tmCol = toDriftColor(base.TeammateColor, tmCol)
		}
		if strings.EqualFold(strings.TrimSpace(base.TeammateSide), "off") {
			tmSides = false
		}
	}

	baseY = 0.838 * float64(h)
	if yPct > 0 {
		baseY = (float64(yPct) / 100.0) * float64(h)
	} else if h > w {
		baseY = 0.78 * float64(h)
	}
	return
}

func buildTeammateCaptionOps(items []tmCapItem, base *CaptionBaseline, style StyleProfile, w, h int) []DriftOp {
	if len(items) == 0 {
		return nil
	}
	_, _, _, _, _, _, tmCol, tmSides := resolveStaticBaseline(base, style, h, w)
	if !tmSides {
		return nil
	}
	ops := []DriftOp{{Tool: "add_track", Args: map[string]any{"type": "text"}}}
	px := 32
	posY := round3(0.58 * float64(h))
	// Drift add_text creates a full-width box (frameW = w) centered at positionX,
	// so box.x = positionX - w/2. 0.536*w left-aligns at 3.6% margin; 0.464*w right-aligns at 96.4%.
	posXLeft := round3(0.536 * float64(w))
	posXRight := round3(0.464 * float64(w))
	if h > w {
		px = 30
		posY = round3(0.62 * float64(h))
		posXLeft = round3(0.58 * float64(w))
		posXRight = round3(0.42 * float64(w))
	}

	for ti, tm := range items {
		posX, align, col := posXLeft, "left", tmCol
		if strings.EqualFold(tm.speaker, "TM2") {
			posX, align = posXRight, "right"
			if base == nil || strings.TrimSpace(base.TeammateColor) == "" {
				col = "#ffcbd5e1"
			}
		}
		if strings.TrimSpace(tm.chunk.StaticColor) != "" {
			col = toDriftColor(tm.chunk.StaticColor, col)
		}
		dur := round3(tm.chunk.EndSec - tm.chunk.StartSec)
		if dur < 0.14 {
			dur = 0.14
		}
		tmLabel := fmt.Sprintf("sf_tm:%s:%d", tm.speaker, ti)
		if tm.chunk.Expression != nil {
			ops = append(ops, buildExpressiveCaptionOps(ti, tm.chunk, tm.chunk.Expression, dur, tmLabel, "Inter", col, "#FFE14D", posX, posY, h, align)...)
			continue
		}
		isWhisper := strings.EqualFold(tm.chunk.Effect, "whisper")
		tpx := px
		opacity := 0.90
		if isWhisper {
			tpx -= 3
			opacity = 0.78
		}
		ops = append(ops,
			DriftOp{Tool: "add_text", Args: map[string]any{"at": tm.chunk.StartSec, "preset": "subtitle", "text": tm.chunk.Text}},
			DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": ti, "duration": dur}},
			DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": ti, "positionX": posX, "positionY": posY, "rotation": 0.0, "opacity": opacity}},
			DriftOp{Tool: "set_text", Args: map[string]any{
				"track": 0, "index": ti,
				"style": map[string]any{
					"fontFamily": "Inter", "fontWeight": 600, "italic": isWhisper, "pixelSize": tpx, "align": align,
					"color": col, "outlineColor": "#cc000000", "outlineEnabled": true, "outlineWidth": 2.5,
					"shadowEnabled": true, "shadowBlur": 4, "shadowOpacity": 0.65, "shadowOffsetX": 0, "shadowOffsetY": 2,
					"boxEnabled": false,
					"accent":     map[string]any{"colorEnabled": false, "rule": "none"},
				},
			}},
			DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": ti, "which": "in", "preset": "fade", "duration": 0.10}},
			DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": ti, "which": "loop", "preset": "none"}},
			DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": ti, "which": "out", "preset": "fade", "duration": 0.08}},
			DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": ti, "label": tmLabel}},
		)
	}
	return ops
}

func buildMainCaptionOps(items []mainCapItem, base *CaptionBaseline, style StyleProfile, w, h int) []DriftOp {
	if len(items) == 0 {
		return nil
	}
	baseFont, primaryCol, accentCol, hlRule, hlPill, baseY, _, _ := resolveStaticBaseline(base, style, h, w)
	centerX := 0.5 * float64(w)

	ops := []DriftOp{{Tool: "add_track", Args: map[string]any{"type": "text"}}}
	for mi, m := range items {
		dur := round3(m.chunk.EndSec - m.chunk.StartSec)
		if dur < 0.14 {
			dur = 0.14
		}
		label := fmt.Sprintf("sf_cap:%s:%s:%d", m.clipID, m.chunk.LineID, mi)

		if m.chunk.Expression != nil {
			ops = append(ops, buildExpressiveCaptionOps(mi, m.chunk, m.chunk.Expression, dur, label, baseFont, primaryCol, accentCol, centerX, baseY, h, "")...)
			continue
		}

		eff := strings.ToLower(strings.TrimSpace(m.chunk.Effect))
		switch eff {
		case "whisper":
			ops = append(ops,
				DriftOp{Tool: "add_text", Args: map[string]any{"at": m.chunk.StartSec, "preset": "subtitle", "text": m.chunk.Text}},
				DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": mi, "duration": dur}},
				DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": mi, "positionX": centerX, "positionY": round3(baseY + 8), "opacity": 0.78}},
				DriftOp{Tool: "set_text", Args: map[string]any{
					"track": 0, "index": mi,
					"style": map[string]any{
						"fontFamily": "Inter", "fontWeight": 500, "italic": true, "pixelSize": 44, "letterSpacing": 1.2,
						"color": "#e6e2e8f0", "outlineColor": "#b3000000", "outlineEnabled": true, "outlineWidth": 2.5,
						"shadowEnabled": true, "shadowBlur": 5, "shadowOpacity": 0.45, "shadowOffsetX": 0, "shadowOffsetY": 2,
						"accent": map[string]any{"colorEnabled": false, "rule": "none"},
					},
				}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "in", "preset": "fade", "duration": 0.16}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "loop", "preset": "none"}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "out", "preset": "fade", "duration": 0.14}},
				DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": mi, "label": label}},
			)

		case "countdown":
			ops = append(ops,
				DriftOp{Tool: "add_text", Args: map[string]any{"at": m.chunk.StartSec, "preset": "plain", "text": strings.ToUpper(m.chunk.Text)}},
				DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": mi, "duration": dur}},
				DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": mi, "positionX": centerX, "positionY": round3(baseY - 0.06*float64(h))}},
				DriftOp{Tool: "set_keyframes", Args: map[string]any{
					"track": 0, "index": mi, "interpolation": "smooth",
					"keys": map[string]any{
						"scaleX": [][]float64{{m.chunk.StartSec, 1.12}, {round3(m.chunk.StartSec + math.Min(0.14, dur*0.4)), 1.0}},
						"scaleY": [][]float64{{m.chunk.StartSec, 1.12}, {round3(m.chunk.StartSec + math.Min(0.14, dur*0.4)), 1.0}},
					},
				}},
				DriftOp{Tool: "set_text", Args: map[string]any{
					"track": 0, "index": mi,
					"style": map[string]any{
						"fontFamily": "Anton", "fontWeight": 800, "pixelSize": 92, "letterSpacing": 4,
						"color": accentCol, "outlineColor": "#ff000000", "outlineEnabled": true, "outlineWidth": 7,
						"shadowEnabled": true, "shadowBlur": 10, "shadowOpacity": 0.70, "shadowOffsetX": 0, "shadowOffsetY": 4,
						"accent": map[string]any{"color": primaryCol, "colorEnabled": true, "rule": "firstWord", "sizeScale": 1.08},
					},
				}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "in", "preset": "none"}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "loop", "preset": "none"}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "out", "preset": "none"}},
				DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": mi, "label": label}},
			)

		case "scream_escalate":
			basePx := int(math.Min(88, float64(64+m.chunk.Tier*8)))
			peakAt := round3(m.chunk.StartSec + dur*0.80)
			ops = append(ops,
				DriftOp{Tool: "add_text", Args: map[string]any{"at": m.chunk.StartSec, "preset": "plain", "text": strings.ToUpper(m.chunk.Text)}},
				DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": mi, "duration": dur}},
				DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": mi, "positionX": centerX, "positionY": round3(baseY - 12)}},
				DriftOp{Tool: "set_keyframes", Args: map[string]any{
					"track": 0, "index": mi, "interpolation": "smooth",
					"keys": map[string]any{
						"scaleX": [][]float64{{m.chunk.StartSec, 0.98}, {peakAt, 1.14}},
						"scaleY": [][]float64{{m.chunk.StartSec, 0.98}, {peakAt, 1.14}},
					},
				}},
				DriftOp{Tool: "set_text", Args: map[string]any{
					"track": 0, "index": mi,
					"style": map[string]any{
						"fontFamily": "Anton", "fontWeight": 900, "pixelSize": basePx, "color": accentCol,
						"outlineColor": "#ff000000", "outlineEnabled": true, "outlineWidth": 7,
						"shadowEnabled": true, "shadowBlur": 10, "shadowOpacity": 0.70, "shadowOffsetX": 0, "shadowOffsetY": 4,
						"accent": map[string]any{"color": primaryCol, "colorEnabled": true, "rule": "karaoke", "sizeScale": 1.05},
					},
				}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "in", "preset": "none"}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "loop", "preset": "none"}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "out", "preset": "none"}},
				DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": mi, "label": label}},
			)

		case "slam":
			ops = append(ops,
				DriftOp{Tool: "add_text", Args: map[string]any{"at": m.chunk.StartSec, "preset": "plain", "text": m.chunk.Text}},
				DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": mi, "duration": dur}},
				DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": mi, "positionX": centerX, "positionY": round3(baseY - 14)}},
				DriftOp{Tool: "set_keyframes", Args: map[string]any{
					"track": 0, "index": mi, "interpolation": "smooth",
					"keys": map[string]any{
						"scaleX": [][]float64{{m.chunk.StartSec, 1.16}, {round3(m.chunk.StartSec + math.Min(0.12, dur*0.4)), 1.0}},
						"scaleY": [][]float64{{m.chunk.StartSec, 1.16}, {round3(m.chunk.StartSec + math.Min(0.12, dur*0.4)), 1.0}},
					},
				}},
				DriftOp{Tool: "set_text", Args: map[string]any{
					"track": 0, "index": mi,
					"style": map[string]any{
						"fontFamily": "Anton", "fontWeight": 900, "pixelSize": 84, "color": accentCol,
						"outlineColor": "#ff000000", "outlineEnabled": true, "outlineWidth": 7,
						"shadowEnabled": true, "shadowBlur": 12, "shadowOpacity": 0.75, "shadowOffsetX": 0, "shadowOffsetY": 5,
					},
				}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "in", "preset": "none"}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "loop", "preset": "none"}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "out", "preset": "none"}},
				DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": mi, "label": label}},
			)

		default:
			linePrimary := primaryCol
			lineAccent := accentCol
			if strings.TrimSpace(m.chunk.StaticColor) != "" {
				linePrimary = toDriftColor(m.chunk.StaticColor, linePrimary)
			}
			if strings.TrimSpace(m.chunk.StaticAccentColor) != "" {
				lineAccent = toDriftColor(m.chunk.StaticAccentColor, lineAccent)
			}
			accentCfg := map[string]any{
				"color":        lineAccent,
				"colorEnabled": hlRule != "none",
				"rule":         hlRule,
				"sizeScale":    1.0,
			}
			if hlPill && hlRule != "none" {
				accentCfg["highlight"] = map[string]any{
					"enabled": true,
					"color":   lineAccent,
					"padding": 6,
					"radius":  5,
				}
				accentCfg["color"] = "#ff111111"
			}
			ops = append(ops,
				DriftOp{Tool: "add_text", Args: map[string]any{"at": m.chunk.StartSec, "preset": "plain", "text": m.chunk.Text}},
				DriftOp{Tool: "set_duration", Args: map[string]any{"track": 0, "index": mi, "duration": dur}},
				DriftOp{Tool: "set_transform", Args: map[string]any{"track": 0, "index": mi, "positionX": centerX, "positionY": round3(baseY)}},
				DriftOp{Tool: "set_text", Args: map[string]any{
					"track": 0, "index": mi,
					"style": map[string]any{
						"fontFamily": baseFont, "fontWeight": 800, "pixelSize": 60, "color": linePrimary,
						"outlineColor": "#ff000000", "outlineEnabled": true, "outlineWidth": 5,
						"shadowEnabled": true, "shadowBlur": 6, "shadowOpacity": 0.55, "shadowOffsetX": 0, "shadowOffsetY": 3,
						"accent": accentCfg,
					},
				}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "in", "preset": "none"}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "loop", "preset": "none"}},
				DriftOp{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "out", "preset": "none"}},
				DriftOp{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": mi, "label": label}},
			)
		}
	}
	return ops
}

func buildExpressiveCaptionOps(
	mi int,
	chunk CaptionChunk,
	expr *clips.CaptionExpression,
	dur float64,
	label, baseFont, primaryCol, accentCol string,
	posX, baseY float64,
	h int,
	align string,
) []DriftOp {
	font := strings.TrimSpace(expr.FontFamily)
	if font == "" {
		font = baseFont
	}
	weight := expr.FontWeight
	if weight <= 0 {
		weight = 900
	}
	px := expr.PixelSize
	if px <= 0 {
		px = 68
	}
	col := toDriftColor(expr.Color, primaryCol)
	outCol := toDriftColor(expr.OutlineColor, "#ff000000")
	outW := expr.OutlineWidth
	if outW <= 0 {
		outW = 5.5
	}
	opacity := expr.Opacity
	if opacity <= 0 {
		opacity = 1.0
	}
	posY := round3(baseY + (expr.YOffsetPct/100.0)*float64(h))
	textCase := strings.TrimSpace(expr.TextCase)
	if textCase == "" {
		textCase = "none"
	}
	lineHeight := expr.LineHeight
	if lineHeight <= 0 {
		lineHeight = 1.1
	}

	styleMap := map[string]any{
		"fontFamily":     font,
		"fontWeight":     weight,
		"italic":         expr.Italic,
		"textCase":       textCase,
		"pixelSize":      px,
		"letterSpacing":  expr.LetterSpacing,
		"lineHeight":     lineHeight,
		"color":          col,
		"outlineEnabled": true,
		"outlineColor":   outCol,
		"outlineWidth":   outW,
	}
	if strings.TrimSpace(align) != "" {
		styleMap["align"] = strings.TrimSpace(align)
	}

	switch strings.ToLower(strings.TrimSpace(expr.ShadowStyle)) {
	case "comic_hard":
		styleMap["shadowEnabled"] = true
		styleMap["shadowColor"] = toDriftColor(expr.ShadowColor, "#ff000000")
		styleMap["shadowBlur"] = 0
		styleMap["shadowOpacity"] = 1.0
		styleMap["shadowOffsetX"] = 6
		styleMap["shadowOffsetY"] = 6
	case "none":
		styleMap["shadowEnabled"] = false
	default:
		styleMap["shadowEnabled"] = true
		styleMap["shadowColor"] = toDriftColor(expr.ShadowColor, "#ff000000")
		styleMap["shadowBlur"] = 8
		styleMap["shadowOpacity"] = 0.65
		styleMap["shadowOffsetX"] = 0
		styleMap["shadowOffsetY"] = 4
	}

	accRule := strings.TrimSpace(expr.AccentRule)
	if accRule == "" {
		accRule = "none"
	}
	accCol := toDriftColor(expr.AccentColor, accentCol)
	accMap := map[string]any{
		"color":        accCol,
		"colorEnabled": accRule != "none",
		"rule":         accRule,
		"sizeScale":    1.08,
	}
	if expr.HighlightPill {
		accMap["highlight"] = map[string]any{
			"enabled": true,
			"color":   toDriftColor(expr.HighlightColor, "#ffe11d48"),
			"padding": 7,
			"radius":  5,
		}
	}
	styleMap["accent"] = accMap

	animIn := strings.TrimSpace(expr.AnimIn)
	if animIn == "" {
		animIn = "none"
	}
	animOut := strings.TrimSpace(expr.AnimOut)
	if animOut == "" {
		animOut = "none"
	}

	ops := []DriftOp{
		{Tool: "add_text", Args: map[string]any{"at": chunk.StartSec, "preset": "plain", "text": chunk.Text}},
		{Tool: "set_duration", Args: map[string]any{"track": 0, "index": mi, "duration": dur}},
		{Tool: "set_transform", Args: map[string]any{"track": 0, "index": mi, "positionX": posX, "positionY": posY, "rotation": round3(expr.Rotation), "opacity": opacity}},
		{Tool: "set_text", Args: map[string]any{"track": 0, "index": mi, "style": styleMap}},
		{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "in", "preset": animIn}},
		{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "loop", "preset": "none"}},
		{Tool: "set_text_animation", Args: map[string]any{"track": 0, "index": mi, "which": "out", "preset": animOut}},
		{Tool: "set_clip_label", Args: map[string]any{"track": 0, "index": mi, "label": label}},
	}
	if expr.ScalePeak > 1.01 {
		settleAt := round3(chunk.StartSec + math.Min(0.16, dur*0.45))
		ops = append(ops, DriftOp{
			Tool: "set_keyframes",
			Args: map[string]any{
				"track": 0, "index": mi, "interpolation": "smooth",
				"keys": map[string]any{
					"scaleX": [][]float64{{chunk.StartSec, round3(expr.ScalePeak)}, {settleAt, 1.0}},
					"scaleY": [][]float64{{chunk.StartSec, round3(expr.ScalePeak)}, {settleAt, 1.0}},
				},
			},
		})
	}
	return ops
}
