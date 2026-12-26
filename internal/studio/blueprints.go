package studio

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// BlueprintSlotSpec defines one editable zone slot inside a composition archetype.
type BlueprintSlotSpec struct {
	Key          string `json:"key"`
	Label        string `json:"label"`
	Placeholder  string `json:"placeholder"`
	AcceptsAsset bool   `json:"acceptsAsset"`
	DefaultRole  string `json:"defaultRole,omitempty"`
}

// BlueprintArchetype describes a proven starter thumbnail/composition layout template.
// Unlike layouts.go (which lists ShortFlow app workspace layouts), blueprints model creative compositions.
type BlueprintArchetype struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Aspect      string              `json:"aspect"`
	Slots       []BlueprintSlotSpec `json:"slots"`
}

// ListStudioBlueprints returns the built-in starter composition style presets for AI Studio.
func ListStudioBlueprints() []BlueprintArchetype {
	return []BlueprintArchetype{
		{
			ID:          "big-face-hook",
			Name:        "Face + Text",
			Description: "Close-up expressive subject on one side with bold 2-4 word hook opposite.",
			Aspect:      "16:9",
			Slots: []BlueprintSlotSpec{
				{Key: "subject", Label: "Subject", Placeholder: "Creator/mascot expression or pose", AcceptsAsset: true, DefaultRole: "hero"},
				{Key: "hook_text", Label: "Hook Text", Placeholder: "2-4 punchy words", AcceptsAsset: false},
				{Key: "background", Label: "Background", Placeholder: "Setting, map, blur/glow backdrop", AcceptsAsset: true, DefaultRole: "background"},
			},
		},
		{
			ID:          "split-before-after",
			Name:        "Split",
			Description: "Two contrasting states side-by-side showing transformation, rank jump, or outcome.",
			Aspect:      "16:9",
			Slots: []BlueprintSlotSpec{
				{Key: "left_state", Label: "Left State", Placeholder: "Before / Fail state", AcceptsAsset: true, DefaultRole: "hero"},
				{Key: "right_state", Label: "Right State", Placeholder: "After / Win state", AcceptsAsset: true, DefaultRole: "hero"},
				{Key: "hook_text", Label: "Hook", Placeholder: "Divider or 2-3 words", AcceptsAsset: false},
			},
		},
		{
			ID:          "object-spotlight",
			Name:        "Spotlight",
			Description: "Centered hero item, gun, skin, or gadget framed with rim glow and short hook.",
			Aspect:      "16:9",
			Slots: []BlueprintSlotSpec{
				{Key: "hero_object", Label: "Hero Object", Placeholder: "Weapon, skin, gadget, or key item", AcceptsAsset: true, DefaultRole: "badge"},
				{Key: "background", Label: "Background", Placeholder: "Dark moody backdrop + accent glow", AcceptsAsset: true, DefaultRole: "background"},
			},
		},
		{
			ID:          "vs-tier",
			Name:        "VS",
			Description: "Head-to-head matchup or ranked comparison anchored by a bold central headline.",
			Aspect:      "16:9",
			Slots: []BlueprintSlotSpec{
				{Key: "item_a", Label: "Item A", Placeholder: "Left contender", AcceptsAsset: true, DefaultRole: "hero"},
				{Key: "item_b", Label: "Item B", Placeholder: "Right contender", AcceptsAsset: true, DefaultRole: "badge"},
			},
		},
		{
			ID:          "clean-irl",
			Name:        "Minimal",
			Description: "Uncluttered frame letting one real moment breathe with a subtle tag or no text.",
			Aspect:      "16:9",
			Slots: []BlueprintSlotSpec{
				{Key: "main_frame", Label: "Main Frame", Placeholder: "Best candid screenshot or photo", AcceptsAsset: true, DefaultRole: "hero"},
				{Key: "background", Label: "Background", Placeholder: "Optional ambient scene", AcceptsAsset: true, DefaultRole: "background"},
			},
		},
	}
}

var allowedBlueprintItemRoles = map[string]bool{
	"hero":             true,
	"background":       true,
	"font_style":       true,
	"layout_reference": true,
	"badge":            true,
	"signature":        true,
	"mood_reference":   true,
}

var allowedBlueprintResultStatuses = map[string]bool{
	"pending":    true,
	"adapted":    true,
	"generated":  true,
	"used_as_is": true,
	"flagged":    true,
}

var allowedCompositionStyles = map[string]bool{
	"auto":               true,
	"big-face-hook":      true,
	"split-before-after": true,
	"object-spotlight":   true,
	"vs-tier":            true,
	"clean-irl":          true,
}

// UnmarshalJSON seamlessly decodes both the new Phase 2C BlueprintInput schema and
// legacy Phase 2B JSON payloads (archetypeId, mode, layoutRefPath, slots, notes).
func (b *BlueprintInput) UnmarshalJSON(data []byte) error {
	type alias BlueprintInput
	var raw struct {
		alias
		// Legacy Phase 2B fields
		ArchetypeID   string `json:"archetypeId"`
		ArchetypeName string `json:"archetypeName"`
		Mode          string `json:"mode"`
		LayoutRefPath string `json:"layoutRefPath"`
		LayoutRefName string `json:"layoutRefName"`
		LayoutRefPrev string `json:"layoutRefPreviewUrl"`
		Notes         string `json:"notes"`
		Slots         []struct {
			Key        string `json:"key"`
			Label      string `json:"label"`
			Text       string `json:"text"`
			AssetPath  string `json:"assetPath"`
			AssetName  string `json:"assetName"`
			AssetRole  string `json:"assetRole"`
			PreviewURL string `json:"previewUrl"`
		} `json:"slots"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*b = BlueprintInput(raw.alias)

	// Migrate legacy fields only when the new schema has no style/items yet.
	if b.CompositionStyle == "" && raw.ArchetypeID != "" {
		b.CompositionStyle = raw.ArchetypeID
	}
	if len(b.Items) == 0 && (raw.LayoutRefPath != "" || len(raw.Slots) > 0) {
		idx := 1
		if raw.LayoutRefPath != "" {
			mode := "explore"
			if strings.EqualFold(raw.Mode, "strict") {
				mode = "strict"
			}
			b.Items = append(b.Items, BlueprintItem{
				ID:               fmt.Sprintf("bp-%d", idx),
				SourcePath:       raw.LayoutRefPath,
				SourceName:       nonEmptyOr(raw.LayoutRefName, filepath.Base(raw.LayoutRefPath)),
				SourcePreviewURL: raw.LayoutRefPrev,
				Role:             "layout_reference",
				Mode:             mode,
				Note:             raw.Notes,
			})
			idx++
		}
		for _, sl := range raw.Slots {
			if strings.TrimSpace(sl.AssetPath) == "" {
				continue
			}
			role := strings.ToLower(strings.TrimSpace(sl.AssetRole))
			if !allowedBlueprintItemRoles[role] {
				role = "background"
			}
			b.Items = append(b.Items, BlueprintItem{
				ID:               fmt.Sprintf("bp-%d", idx),
				SourcePath:       sl.AssetPath,
				SourceName:       nonEmptyOr(sl.AssetName, filepath.Base(sl.AssetPath)),
				SourcePreviewURL: sl.PreviewURL,
				Role:             role,
				Mode:             defaultBlueprintItemMode(role),
				Note:             sl.Text,
			})
			idx++
		}
	}
	return nil
}

func defaultBlueprintItemMode(role string) string {
	switch role {
	case "badge", "signature":
		return "exact"
	case "font_style":
		return "ai_render_style"
	case "layout_reference":
		return "explore"
	case "mood_reference":
		return "inspo"
	default:
		return "adapt"
	}
}

func normalizeBlueprintItemMode(role, mode string) string {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch role {
	case "font_style":
		if m == "photopea_editable" {
			return "photopea_editable"
		}
		return "ai_render_style"
	case "layout_reference":
		if m == "strict" {
			return "strict"
		}
		return "explore"
	case "mood_reference":
		return "inspo"
	case "hero", "background", "badge", "signature":
		switch m {
		case "adapt", "exact", "inspo":
			return m
		default:
			return defaultBlueprintItemMode(role)
		}
	default:
		return "adapt"
	}
}

func normalizeBlueprintItem(it BlueprintItem, idx int) BlueprintItem {
	id := strings.TrimSpace(it.ID)
	if id == "" {
		id = fmt.Sprintf("bp-%d", idx+1)
	}
	role := strings.ToLower(strings.TrimSpace(it.Role))
	if !allowedBlueprintItemRoles[role] {
		role = "background"
	}
	src := strings.TrimSpace(it.SourcePath)
	if src != "" {
		src = filepath.Clean(src)
	}
	name := clampText(strings.TrimSpace(it.SourceName), 120)
	if name == "" && src != "" {
		name = filepath.Base(src)
	}
	var tweaks []string
	seen := map[string]bool{}
	for _, tw := range it.Tweaks {
		clean := strings.ToLower(strings.TrimSpace(tw))
		if clean != "" && !seen[clean] {
			seen[clean] = true
			tweaks = append(tweaks, clean)
		}
	}
	var res *BlueprintItemResult
	if it.Result != nil {
		nr := normalizeBlueprintResult(*it.Result)
		if nr.ItemID == "" {
			nr.ItemID = id
		}
		res = &nr
	}
	placement := strings.ToLower(strings.TrimSpace(it.Placement))
	switch role {
	case "hero":
		if placement != "left" && placement != "center" && placement != "right" {
			placement = "auto"
		}
	case "badge":
		if placement != "top_left" && placement != "top_right" {
			placement = "auto"
		}
	default:
		placement = ""
	}
	return BlueprintItem{
		ID:               id,
		SourcePath:       src,
		SourceName:       name,
		SourcePreviewURL: strings.TrimSpace(it.SourcePreviewURL),
		Role:             role,
		Mode:             normalizeBlueprintItemMode(role, it.Mode),
		Tweaks:           tweaks,
		CustomText:       clampText(strings.TrimSpace(it.CustomText), 80),
		Placement:        placement,
		Note:             clampText(strings.TrimSpace(it.Note), 240),
		Locked:           it.Locked,
		Result:           res,
	}
}

func normalizeBlueprintResult(r BlueprintItemResult) BlueprintItemResult {
	status := strings.ToLower(strings.TrimSpace(r.Status))
	if !allowedBlueprintResultStatuses[status] {
		status = "pending"
	}
	rp := strings.TrimSpace(r.ResultPath)
	if rp != "" {
		rp = filepath.Clean(rp)
	}
	return BlueprintItemResult{
		ItemID:           strings.TrimSpace(r.ItemID),
		Status:           status,
		ResultPath:       rp,
		ResultPreviewURL: strings.TrimSpace(r.ResultPreviewURL),
		Summary:          clampText(strings.TrimSpace(r.Summary), 220),
	}
}

func normalizeBlueprintInput(in *BlueprintInput) *BlueprintInput {
	if in == nil {
		return nil
	}
	style := strings.ToLower(strings.TrimSpace(in.CompositionStyle))
	if !allowedCompositionStyles[style] {
		style = "auto"
	}
	items := make([]BlueprintItem, 0, len(in.Items))
	for i, it := range in.Items {
		if strings.TrimSpace(it.SourcePath) == "" && strings.TrimSpace(it.SourceName) == "" {
			continue
		}
		items = append(items, normalizeBlueprintItem(it, i))
	}
	if style == "auto" && len(items) == 0 {
		return nil
	}
	return &BlueprintInput{
		CompositionStyle: style,
		Items:            items,
	}
}

func blueprintItemConfigChanged(oldIt, newIt BlueprintItem) bool {
	if oldIt.Role != newIt.Role ||
		oldIt.Mode != newIt.Mode ||
		oldIt.CustomText != newIt.CustomText ||
		oldIt.Placement != newIt.Placement ||
		oldIt.Note != newIt.Note ||
		!strings.EqualFold(oldIt.SourcePath, newIt.SourcePath) {
		return true
	}
	if len(oldIt.Tweaks) != len(newIt.Tweaks) {
		return true
	}
	for i := range oldIt.Tweaks {
		if oldIt.Tweaks[i] != newIt.Tweaks[i] {
			return true
		}
	}
	return false
}

func mergeBlueprintUpdate(existing, incoming *BlueprintInput) *BlueprintInput {
	normIn := normalizeBlueprintInput(incoming)
	if normIn == nil {
		return nil
	}
	if existing == nil || len(existing.Items) == 0 {
		return normIn
	}
	oldByID := make(map[string]BlueprintItem, len(existing.Items))
	for _, it := range existing.Items {
		oldByID[it.ID] = it
	}
	for i := range normIn.Items {
		cur := &normIn.Items[i]
		prev, ok := oldByID[cur.ID]
		if !ok {
			continue
		}
		if prev.Locked && cur.Locked {
			// Preserve locked result verbatim.
			if prev.Result != nil {
				nr := *prev.Result
				cur.Result = &nr
			}
			continue
		}
		if !cur.Locked && blueprintItemConfigChanged(prev, *cur) {
			// Mark stale result pending so user sees it needs re-processing.
			cur.Result = &BlueprintItemResult{
				ItemID: cur.ID,
				Status: "pending",
			}
		} else if cur.Result == nil && prev.Result != nil {
			nr := *prev.Result
			cur.Result = &nr
		}
	}
	return normIn
}

func applyBlueprintResults(bp *BlueprintInput, results []BlueprintItemResult, resolvePreview func(string) string) bool {
	if bp == nil || len(bp.Items) == 0 || len(results) == 0 {
		return false
	}
	changed := false
	for _, raw := range results {
		nr := normalizeBlueprintResult(raw)
		if nr.ItemID == "" {
			continue
		}
		for i := range bp.Items {
			it := &bp.Items[i]
			if it.ID != nr.ItemID {
				continue
			}
			if it.Locked {
				break // Never overwrite a locked item's result.
			}
			if nr.ResultPath != "" && resolvePreview != nil {
				if u := resolvePreview(nr.ResultPath); u != "" {
					nr.ResultPreviewURL = u
				}
			}
			it.Result = &nr
			changed = true
			break
		}
	}
	return changed
}

func normalizeCreativeBrief(in *CreativeBrief) *CreativeBrief {
	if in == nil {
		return nil
	}
	out := &CreativeBrief{
		Energy:    strings.ToLower(strings.TrimSpace(in.Energy)),
		ThumbText: strings.ToLower(strings.TrimSpace(in.ThumbText)),
	}
	switch out.Energy {
	case "clean", "bold", "high-click":
	default:
		out.Energy = ""
	}
	switch out.ThumbText {
	case "short", "none":
	default:
		out.ThumbText = ""
	}
	if out.Energy == "" && out.ThumbText == "" {
		return nil
	}
	return out
}

func cloneBlueprintInput(in *BlueprintInput) *BlueprintInput {
	if in == nil {
		return nil
	}
	cp := *in
	if in.Items != nil {
		cp.Items = make([]BlueprintItem, len(in.Items))
		for i, it := range in.Items {
			copyIt := it
			if it.Tweaks != nil {
				copyIt.Tweaks = append([]string(nil), it.Tweaks...)
			}
			if it.Result != nil {
				nr := *it.Result
				copyIt.Result = &nr
			}
			cp.Items[i] = copyIt
		}
	}
	return &cp
}

func cloneCreativeBrief(in *CreativeBrief) *CreativeBrief {
	if in == nil {
		return nil
	}
	cp := *in
	return &cp
}
