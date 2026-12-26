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
	"auto":             true,
	"hero":             true,
	"background":       true,
	"logo":             true,
	"text_plate":       true,
	"font_style":       true,
	"badge":            true,
	"signature":        true,
	"scrim":            true,
	"overlay":          true,
	"layout_reference": true,
	"mood_reference":   true,
}

func normalizeBlueprintRole(raw string) string {
	r := strings.ToLower(strings.TrimSpace(raw))
	if r == "other" {
		return "overlay"
	}
	if strings.HasSuffix(r, "_reference") && r != "layout_reference" && r != "mood_reference" {
		base := strings.TrimSuffix(r, "_reference")
		if allowedBlueprintItemRoles[base] {
			return base
		}
	}
	if allowedBlueprintItemRoles[r] {
		return r
	}
	return "auto"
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
	case "badge", "signature", "logo", "text_plate", "scrim", "overlay":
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
	case "auto", "hero", "background", "logo", "text_plate", "badge", "signature", "scrim", "overlay":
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
	role := normalizeBlueprintRole(it.Role)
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
	case "badge", "logo":
		if placement != "top_left" && placement != "top_right" {
			placement = "auto"
		}
	default:
		placement = ""
	}
	origin := strings.ToLower(strings.TrimSpace(it.Origin))
	if origin != "ai" {
		origin = ""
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
		Purpose:          clampText(strings.TrimSpace(it.Purpose), 240),
		Origin:           origin,
		CreatedByTurn:    it.CreatedByTurn,
		ParentItemID:     strings.TrimSpace(it.ParentItemID),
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
	sp := strings.TrimSpace(r.SourcePath)
	if sp != "" {
		sp = filepath.Clean(sp)
	}
	origin := strings.ToLower(strings.TrimSpace(r.Origin))
	if origin != "ai" {
		origin = ""
	}
	role := ""
	if strings.TrimSpace(r.Role) != "" {
		role = normalizeBlueprintRole(r.Role)
	}
	return BlueprintItemResult{
		ItemID:           strings.TrimSpace(r.ItemID),
		Status:           status,
		ResultPath:       rp,
		ResultPreviewURL: strings.TrimSpace(r.ResultPreviewURL),
		Summary:          clampText(strings.TrimSpace(r.Summary), 220),
		Origin:           origin,
		SourcePath:       sp,
		SourceName:       clampText(strings.TrimSpace(r.SourceName), 120),
		Role:             role,
		Mode:             strings.ToLower(strings.TrimSpace(r.Mode)),
		Purpose:          clampText(strings.TrimSpace(r.Purpose), 240),
		ParentItemID:     strings.TrimSpace(r.ParentItemID),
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
		if cur.Origin == "" && prev.Origin != "" {
			cur.Origin = prev.Origin
		}
		if cur.CreatedByTurn == 0 && prev.CreatedByTurn != 0 {
			cur.CreatedByTurn = prev.CreatedByTurn
		}
		if cur.ParentItemID == "" && prev.ParentItemID != "" {
			cur.ParentItemID = prev.ParentItemID
		}
		if cur.Purpose == "" && prev.Purpose != "" {
			cur.Purpose = prev.Purpose
		}
	}
	return normIn
}

func normalizeCleanPathKey(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	cleaned := filepath.Clean(trimmed)
	if !filepath.IsAbs(cleaned) {
		if abs, err := filepath.Abs(cleaned); err == nil {
			cleaned = abs
		}
	}
	return strings.ToLower(cleaned)
}

func isCompositeOutputItem(o OutputItem) bool {
	if !strings.EqualFold(strings.TrimSpace(o.Kind), "image") {
		return false
	}
	id := strings.ToLower(strings.TrimSpace(o.ID))
	if strings.HasPrefix(id, "p2-thumb-") || strings.Contains(id, "-thumb-") {
		return true
	}
	return isCompositeOutputFilename(o.LocalPath)
}

func collectCompositeOutputPaths(lists ...[]OutputItem) map[string]struct{} {
	out := make(map[string]struct{})
	for _, list := range lists {
		for _, o := range list {
			if strings.TrimSpace(o.LocalPath) == "" {
				continue
			}
			if isCompositeOutputItem(o) {
				out[normalizeCleanPathKey(o.LocalPath)] = struct{}{}
			}
		}
	}
	return out
}

func isCompositeOutputFilename(p string) bool {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(p)))
	if base == "" || base == "." {
		return false
	}
	return strings.Contains(base, "_1920x1080.") ||
		strings.Contains(base, "_1080x1920.") ||
		strings.Contains(base, "_thumb_") ||
		strings.Contains(base, "thumb_preview") ||
		strings.Contains(base, "_qa_grid.")
}

func isExcludedAsset(excluded []string, values ...string) bool {
	if len(excluded) == 0 {
		return false
	}
	exSet := make(map[string]bool, len(excluded))
	for _, e := range excluded {
		low := strings.ToLower(strings.TrimSpace(e))
		if low != "" {
			exSet[low] = true
			if key := normalizeCleanPathKey(e); key != "" {
				exSet[key] = true
			}
		}
	}
	for _, v := range values {
		low := strings.ToLower(strings.TrimSpace(v))
		if low == "" {
			continue
		}
		if exSet[low] {
			return true
		}
		if key := normalizeCleanPathKey(v); key != "" && exSet[key] {
			return true
		}
	}
	return false
}

func appendUniqueExcluded(existing []string, values ...string) []string {
	out := append([]string(nil), existing...)
	for _, v := range values {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			continue
		}
		norm := trimmed
		if strings.Contains(trimmed, `\`) || strings.Contains(trimmed, `/`) {
			norm = normalizeCleanPathKey(trimmed)
		} else {
			norm = strings.ToLower(trimmed)
		}
		if norm == "" {
			continue
		}
		exists := false
		for _, e := range out {
			if strings.EqualFold(e, norm) {
				exists = true
				break
			}
		}
		if !exists {
			out = append(out, norm)
		}
	}
	if len(out) > 60 {
		out = out[len(out)-60:]
	}
	return out
}

func filterOutExplicitlyReattachedExcluded(existing []string, explicitAtts []TurnAttachment) []string {
	if len(existing) == 0 || len(explicitAtts) == 0 {
		return existing
	}
	reattached := map[string]bool{}
	for _, a := range explicitAtts {
		if key := normalizeCleanPathKey(a.LocalPath); key != "" {
			reattached[key] = true
		}
	}
	out := make([]string, 0, len(existing))
	for _, ex := range existing {
		if reattached[normalizeCleanPathKey(ex)] {
			continue
		}
		out = append(out, ex)
	}
	return out
}

// sanitizeBlueprintResultAgainstComposite enforces that blueprintResults[].resultPath
// never points to a final composite thumbnail, QA grid, or duplicates sourcePath.
func sanitizeBlueprintResultAgainstComposite(res BlueprintItemResult, sourcePath string, compositePaths map[string]struct{}) BlueprintItemResult {
	nr := normalizeBlueprintResult(res)
	rpKey := normalizeCleanPathKey(nr.ResultPath)
	if rpKey == "" {
		return nr
	}
	srcKey := normalizeCleanPathKey(sourcePath)
	_, inComposites := compositePaths[rpKey]
	if (srcKey != "" && rpKey == srcKey) || inComposites || isCompositeOutputFilename(nr.ResultPath) {
		nr.ResultPath = ""
		nr.ResultPreviewURL = ""
		if nr.Status == "adapted" || nr.Status == "generated" {
			if nr.Summary != "" {
				nr.Status = "adapted"
			} else {
				nr.Status = "used_as_is"
			}
		}
	}
	return nr
}

func sanitizeBlueprintBoardResults(bp *BlueprintInput, compositePaths map[string]struct{}) bool {
	if bp == nil || len(bp.Items) == 0 {
		return false
	}
	changed := false
	for i := range bp.Items {
		it := &bp.Items[i]
		if it.Locked || it.Result == nil {
			continue
		}
		sanitized := sanitizeBlueprintResultAgainstComposite(*it.Result, it.SourcePath, compositePaths)
		if sanitized != *it.Result {
			it.Result = &sanitized
			changed = true
		}
	}
	return changed
}

// projectSelectedAssetsIntoBlueprint idempotently projects legacy rightPane.selectedAssets[]
// into sess.Blueprint.Items with origin:"ai" without duplicating existing user items or results.
func projectSelectedAssetsIntoBlueprint(sess *Session) bool {
	if sess == nil || len(sess.RightPane.SelectedAssets) == 0 {
		return false
	}
	// Do not auto-project legacy selectedAssets into non-thumbnail workflows without a Blueprint board
	// when workflowId is packaging-only.
	if strings.EqualFold(sess.WorkflowID, "packaging-only") {
		return false
	}
	if sess.Blueprint == nil {
		sess.Blueprint = &BlueprintInput{CompositionStyle: "auto"}
	}

	knownPaths := map[string]bool{}
	knownIDs := map[string]bool{}
	for _, it := range sess.Blueprint.Items {
		knownIDs[strings.ToLower(strings.TrimSpace(it.ID))] = true
		if k := normalizeCleanPathKey(it.SourcePath); k != "" {
			knownPaths[k] = true
		}
		if it.Result != nil {
			if k := normalizeCleanPathKey(it.Result.ResultPath); k != "" {
				knownPaths[k] = true
			}
		}
	}

	changed := false
	for _, a := range sess.RightPane.SelectedAssets {
		lp := strings.TrimSpace(a.LocalPath)
		if lp == "" {
			continue
		}
		key := normalizeCleanPathKey(lp)
		if key == "" || knownPaths[key] {
			continue
		}
		if isExcludedAsset(sess.ExcludedAssets, a.ID, lp) {
			continue
		}
		id := "ai-" + strings.ToLower(strings.TrimSpace(a.ID))
		if id == "ai-" {
			id = fmt.Sprintf("ai-%d", len(sess.Blueprint.Items)+1)
		}
		if knownIDs[id] {
			continue
		}
		role := normalizeBlueprintRole(a.Role)
		mode := defaultBlueprintItemMode(role)
		if role != "font_style" && role != "layout_reference" && role != "mood_reference" {
			mode = "exact"
		}
		name := nonEmptyOr(a.Name, filepath.Base(lp))
		sess.Blueprint.Items = append(sess.Blueprint.Items, BlueprintItem{
			ID:               id,
			SourcePath:       filepath.Clean(lp),
			SourceName:       clampText(name, 120),
			SourcePreviewURL: strings.TrimSpace(a.PreviewURL),
			Role:             role,
			Mode:             mode,
			Purpose:          clampText(strings.TrimSpace(a.Purpose), 240),
			Origin:           "ai",
			Result: &BlueprintItemResult{
				ItemID:  id,
				Status:  "used_as_is",
				Summary: clampText(strings.TrimSpace(a.Purpose), 220),
			},
		})
		knownIDs[id] = true
		knownPaths[key] = true
		changed = true
	}
	return changed
}

func applyBlueprintResults(bp *BlueprintInput, results []BlueprintItemResult, resolvePreview func(string) string, compositePaths map[string]struct{}, excluded []string, turnNumber int) bool {
	if bp == nil || len(results) == 0 {
		return false
	}
	changed := false
	for _, raw := range results {
		nr := normalizeBlueprintResult(raw)
		if nr.ItemID == "" {
			continue
		}
		// Match existing item by ID first, or by normalized asset path for AI upserts.
		idx := -1
		for i := range bp.Items {
			if bp.Items[i].ID == nr.ItemID {
				idx = i
				break
			}
		}
		if idx < 0 && nr.Origin == "ai" {
			candKey := normalizeCleanPathKey(nonEmptyOr(nr.SourcePath, nr.ResultPath))
			if candKey != "" {
				for i := range bp.Items {
					it := bp.Items[i]
					if normalizeCleanPathKey(it.SourcePath) == candKey || (it.Result != nil && normalizeCleanPathKey(it.Result.ResultPath) == candKey) {
						idx = i
						break
					}
				}
			}
		}

		if idx >= 0 {
			it := &bp.Items[idx]
			if it.Locked {
				continue // Never overwrite a locked item.
			}
			sanitized := sanitizeBlueprintResultAgainstComposite(nr, it.SourcePath, compositePaths)
			sanitized.ItemID = it.ID
			if sanitized.ResultPath != "" && resolvePreview != nil {
				if u := resolvePreview(sanitized.ResultPath); u != "" {
					sanitized.ResultPreviewURL = u
				}
			}
			// Preserve user-owned Role once changed away from "auto".
			if it.Role == "auto" && nr.Role != "" && nr.Role != "auto" {
				it.Role = nr.Role
				it.Mode = normalizeBlueprintItemMode(it.Role, it.Mode)
			}
			if nr.Purpose != "" {
				it.Purpose = nr.Purpose
			}
			// Guard reference-only items: mode=="inspo" or layout_reference/mood_reference
			// cannot retain "adapted"/"generated" status or an isolated resultPath.
			if it.Mode == "inspo" || it.Role == "layout_reference" || it.Role == "mood_reference" {
				if sanitized.Status == "adapted" || sanitized.Status == "generated" {
					sanitized.Status = "used_as_is"
				}
				sanitized.ResultPath = ""
				sanitized.ResultPreviewURL = ""
			}
			// Clear AI-creation transport fields from stored Result.
			cleanRes := BlueprintItemResult{
				ItemID:           sanitized.ItemID,
				Status:           sanitized.Status,
				ResultPath:       sanitized.ResultPath,
				ResultPreviewURL: sanitized.ResultPreviewURL,
				Summary:          sanitized.Summary,
			}
			it.Result = &cleanRes
			changed = true
			continue
		}

		// Genuinely new AI-created asset (origin:"ai" with a backing file path).
		if nr.Origin == "ai" {
			assetPath := nonEmptyOr(nr.SourcePath, nr.ResultPath)
			if assetPath == "" {
				continue
			}
			if isExcludedAsset(excluded, nr.ItemID, assetPath, nr.SourcePath, nr.ResultPath) {
				continue
			}
			if isCompositeOutputFilename(assetPath) {
				continue
			}
			if _, inComps := compositePaths[normalizeCleanPathKey(assetPath)]; inComps {
				continue
			}
			role := normalizeBlueprintRole(nr.Role)
			mode := normalizeBlueprintItemMode(role, nonEmptyOr(nr.Mode, "exact"))
			srcPreview := ""
			if resolvePreview != nil {
				srcPreview = resolvePreview(assetPath)
			}
			status := nr.Status
			if status == "" || status == "pending" {
				status = "generated"
			}
			newItem := BlueprintItem{
				ID:               nr.ItemID,
				SourcePath:       filepath.Clean(assetPath),
				SourceName:       clampText(nonEmptyOr(nr.SourceName, filepath.Base(assetPath)), 120),
				SourcePreviewURL: srcPreview,
				Role:             role,
				Mode:             mode,
				Purpose:          clampText(nonEmptyOr(nr.Purpose, nr.Summary), 240),
				Origin:           "ai",
				CreatedByTurn:    turnNumber,
				ParentItemID:     nr.ParentItemID,
				Result: &BlueprintItemResult{
					ItemID:  nr.ItemID,
					Status:  status,
					Summary: nr.Summary,
				},
			}
			bp.Items = append(bp.Items, newItem)
			changed = true
		}
	}
	return changed
}

func compactBlueprintForInput(bp *BlueprintInput) *BlueprintInput {
	if bp == nil {
		return nil
	}
	cp := cloneBlueprintInput(bp)
	for i := range cp.Items {
		cp.Items[i].SourcePreviewURL = ""
		if cp.Items[i].Result != nil {
			cp.Items[i].Result.ResultPreviewURL = ""
		}
	}
	return cp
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
