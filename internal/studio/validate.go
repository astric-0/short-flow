package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/ai"
	"sort"
	"strings"
	"time"
)

const (
	maxOptionsPerQuestion = 8
	maxQuestionsPerTurn   = 5
	maxPulseEvents        = 16
)

var allowedPhaseStatuses = map[string]bool{
	"pending":   true,
	"active":    true,
	"completed": true,
	"skipped":   true,
}

var allowedAssetRoles = map[string]bool{
	"auto":                 true,
	"background":           true,
	"hero":                 true,
	"logo":                 true,
	"text_plate":           true,
	"font_style":           true,
	"badge":                true,
	"signature":            true,
	"scrim":                true,
	"overlay":              true,
	"reference":            true,
	"background_reference": true,
	"hero_reference":       true,
	"font_style_reference": true,
	"badge_reference":      true,
	"signature_reference":  true,
	"layout_reference":     true,
	"mood_reference":       true,
	"other":                true,
}

var allowedActionKinds = map[string]bool{
	"open_photopea": true,
	"open_path":     true,
	"open_url":      true,
	"approve_gate":  true,
	"restart_phase": true,
	"custom":        true,
}

var allowedOutputKinds = map[string]bool{
	"copy":     true,
	"markdown": true,
	"image":    true,
	"file":     true,
}

// ValidateAndNormalizeTurn extracts JSON from an agent output and enforces UI contract guardrails.
func ValidateAndNormalizeTurn(raw []byte) (TurnOutputEnvelope, error) {
	jsonBytes, err := ai.ExtractJSONObject(string(raw))
	if err != nil {
		return TurnOutputEnvelope{}, fmt.Errorf("invalid turn JSON: %w", err)
	}
	var env TurnOutputEnvelope
	if err := json.Unmarshal(jsonBytes, &env); err != nil {
		return TurnOutputEnvelope{}, fmt.Errorf("decode turn envelope: %w", err)
	}

	env.SessionTitle = clampText(strings.TrimSpace(env.SessionTitle), 100)
	env.TurnSummary = clampText(strings.TrimSpace(env.TurnSummary), 1400)
	switch strings.ToLower(strings.TrimSpace(env.Status)) {
	case "completed", "done":
		env.Status = "completed"
	default:
		env.Status = "waiting_input"
	}

	if env.Pulse != nil {
		p := *env.Pulse
		p.Understanding = clampText(strings.TrimSpace(p.Understanding), 220)
		p.Doing = clampText(strings.TrimSpace(p.Doing), 140)
		p.Next = clampText(strings.TrimSpace(p.Next), 140)
		env.Pulse = &p
	}

	env.Phases = normalizePhases(env.Phases)
	env.ActivePhaseID = strings.TrimSpace(env.ActivePhaseID)
	env.ActiveSubPhaseID = strings.TrimSpace(env.ActiveSubPhaseID)
	env.Questions = normalizeQuestions(env.Questions)

	if env.TurnSummary == "" && len(env.Questions) == 0 && env.RightPane == nil {
		return TurnOutputEnvelope{}, errors.New("turn output must contain turnSummary, questions, or rightPane updates")
	}

	if env.RightPane != nil {
		env.RightPane = normalizeRightPanePatch(env.RightPane)
	}
	return env, nil
}

func normalizePhases(in []PhaseNode) []PhaseNode {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]PhaseNode, 0, len(in))
	for i, ph := range in {
		id := strings.TrimSpace(ph.ID)
		if id == "" {
			id = fmt.Sprintf("phase-%d", i+1)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		st := strings.ToLower(strings.TrimSpace(ph.Status))
		switch st {
		case "done", "finished", "complete":
			st = "completed"
		}
		if !allowedPhaseStatuses[st] {
			st = "pending"
		}
		subs := make([]SubPhaseNode, 0, len(ph.SubPhases))
		subSeen := map[string]bool{}
		for j, sp := range ph.SubPhases {
			sid := strings.TrimSpace(sp.ID)
			if sid == "" {
				sid = fmt.Sprintf("%s-%d", id, j+1)
			}
			if subSeen[sid] {
				continue
			}
			subSeen[sid] = true
			sst := strings.ToLower(strings.TrimSpace(sp.Status))
			switch sst {
			case "done", "finished", "complete":
				sst = "completed"
			}
			if !allowedPhaseStatuses[sst] {
				sst = "pending"
			}
			subs = append(subs, SubPhaseNode{
				ID:     sid,
				Title:  clampText(nonEmptyOr(sp.Title, sid), 80),
				Status: sst,
				Note:   clampText(strings.TrimSpace(sp.Note), 180),
			})
		}
		out = append(out, PhaseNode{
			ID:        id,
			Title:     clampText(nonEmptyOr(ph.Title, id), 80),
			Status:    st,
			Summary:   clampText(strings.TrimSpace(ph.Summary), 220),
			SubPhases: subs,
		})
	}
	return out
}

func normalizeQuestions(in []QuestionItem) []QuestionItem {
	if len(in) == 0 {
		return nil
	}
	if len(in) > maxQuestionsPerTurn {
		in = in[:maxQuestionsPerTurn]
	}
	seen := map[string]bool{}
	out := make([]QuestionItem, 0, len(in))
	for i, q := range in {
		prompt := strings.TrimSpace(q.Prompt)
		if prompt == "" {
			continue
		}
		qid := strings.TrimSpace(q.ID)
		if qid == "" {
			qid = fmt.Sprintf("q-%d", i+1)
		}
		if seen[qid] {
			qid = fmt.Sprintf("%s-%d", qid, i+1)
		}
		seen[qid] = true

		kind := strings.ToLower(strings.TrimSpace(q.Kind))
		if kind != "single" && kind != "multi" && kind != "text" {
			if len(q.Options) > 0 {
				if q.MultiSelect {
					kind = "multi"
				} else {
					kind = "single"
				}
			} else {
				kind = "text"
			}
		}
		if kind == "multi" {
			q.MultiSelect = true
		}

		opts := make([]QuestionOption, 0, len(q.Options))
		optSeen := map[string]bool{}
		for j, opt := range q.Options {
			lbl := strings.TrimSpace(opt.Label)
			if lbl == "" || isRedundantOtherOption(lbl) {
				continue
			}
			oid := strings.TrimSpace(opt.ID)
			if oid == "" {
				oid = fmt.Sprintf("opt-%d", j+1)
			}
			if optSeen[oid] {
				continue
			}
			optSeen[oid] = true
			opts = append(opts, QuestionOption{
				ID:          oid,
				Label:       clampText(lbl, 140),
				Hint:        clampText(strings.TrimSpace(opt.Hint), 180),
				Recommended: opt.Recommended,
			})
			if len(opts) >= maxOptionsPerQuestion {
				break
			}
		}

		out = append(out, QuestionItem{
			ID:           qid,
			Prompt:       clampText(prompt, 320),
			Detail:       clampText(strings.TrimSpace(q.Detail), 400),
			Kind:         kind,
			MultiSelect:  q.MultiSelect,
			AllowWriteIn: true, // Studio Center always supports write-in alongside options
			Placeholder:  clampText(strings.TrimSpace(q.Placeholder), 120),
			Options:      opts,
		})
	}
	return out
}

func normalizeRightPanePatch(p *RightPanePatch) *RightPanePatch {
	out := &RightPanePatch{
		ReplaceAssets:  p.ReplaceAssets,
		ReplaceLayers:  p.ReplaceLayers,
		ReplaceOutputs: p.ReplaceOutputs,
		ReplaceActions: p.ReplaceActions,
	}
	if p.Title != nil {
		t := clampText(strings.TrimSpace(*p.Title), 100)
		out.Title = &t
	}
	if p.Subtitle != nil {
		s := clampText(strings.TrimSpace(*p.Subtitle), 200)
		out.Subtitle = &s
	}
	if len(p.LinkedPhaseIDs) > 0 {
		for _, pid := range p.LinkedPhaseIDs {
			pid = strings.TrimSpace(pid)
			if pid != "" {
				out.LinkedPhaseIDs = append(out.LinkedPhaseIDs, pid)
			}
		}
	}
	if p.JoinedTabTitle != nil {
		j := clampText(strings.TrimSpace(*p.JoinedTabTitle), 80)
		out.JoinedTabTitle = &j
	}
	for i, a := range p.SelectedAssets {
		norm := normalizeSelectedAsset(a, i)
		if norm.Name != "" || norm.LocalPath != "" {
			out.SelectedAssets = append(out.SelectedAssets, norm)
		}
	}
	for i, l := range p.BlueprintLayers {
		out.BlueprintLayers = append(out.BlueprintLayers, normalizeBlueprintLayer(l, i))
	}
	for _, r := range p.BlueprintResults {
		nr := normalizeBlueprintResult(r)
		if nr.ItemID != "" {
			out.BlueprintResults = append(out.BlueprintResults, nr)
		}
	}
	for i, o := range p.Outputs {
		norm := normalizeOutputItem(o, i)
		if norm.Title != "" || norm.Content != "" || norm.LocalPath != "" {
			out.Outputs = append(out.Outputs, norm)
		}
	}
	for i, act := range p.Actions {
		norm, ok := normalizeUIAction(act, i)
		if ok {
			out.Actions = append(out.Actions, norm)
		}
	}
	return out
}

func normalizeSelectedAsset(a SelectedAssetItem, idx int) SelectedAssetItem {
	role := strings.ToLower(strings.TrimSpace(a.Role))
	if role == "other" {
		role = "overlay"
	}
	if !allowedAssetRoles[role] {
		role = "auto"
	}
	lp := strings.TrimSpace(a.LocalPath)
	if lp != "" {
		lp = filepath.Clean(lp)
	}
	id := strings.TrimSpace(a.ID)
	if id == "" {
		if lp != "" {
			id = strings.ToLower(filepath.Base(lp))
		} else {
			id = fmt.Sprintf("asset-%d", idx+1)
		}
	}
	name := strings.TrimSpace(a.Name)
	if name == "" && lp != "" {
		name = filepath.Base(lp)
	}
	return SelectedAssetItem{
		ID:          id,
		PhaseID:     strings.TrimSpace(a.PhaseID),
		Name:        clampText(name, 120),
		Key:         strings.TrimSpace(a.Key),
		LocalPath:   lp,
		DriveFileID: strings.TrimSpace(a.DriveFileID),
		Role:        role,
		Purpose:     clampText(strings.TrimSpace(a.Purpose), 240),
		PreviewURL:  strings.TrimSpace(a.PreviewURL),
		Source:      strings.TrimSpace(a.Source),
	}
}

func normalizeBlueprintLayer(l BlueprintLayer, idx int) BlueprintLayer {
	order := l.Order
	if order <= 0 {
		order = idx + 1
	}
	src := strings.TrimSpace(l.SourcePath)
	if src != "" && (strings.Contains(src, `\`) || strings.Contains(src, `/`)) {
		src = filepath.Clean(src)
	}
	role := strings.TrimSpace(l.Role)
	if strings.EqualFold(role, "other") {
		role = "overlay"
	}
	return BlueprintLayer{
		Order:      order,
		PhaseID:    strings.TrimSpace(l.PhaseID),
		Name:       clampText(nonEmptyOr(l.Name, fmt.Sprintf("Layer %d", order)), 80),
		Role:       clampText(role, 80),
		Text:       clampText(strings.TrimSpace(l.Text), 180),
		SourcePath: clampText(src, 260),
		PreviewURL: strings.TrimSpace(l.PreviewURL),
		FontSpec:   clampText(strings.TrimSpace(l.FontSpec), 140),
		Treatment:  clampText(strings.TrimSpace(l.Treatment), 220),
	}
}

func normalizeOutputItem(o OutputItem, idx int) OutputItem {
	kind := strings.ToLower(strings.TrimSpace(o.Kind))
	if !allowedOutputKinds[kind] {
		kind = "markdown"
	}
	lp := strings.TrimSpace(o.LocalPath)
	if lp != "" {
		lp = filepath.Clean(lp)
	}
	id := strings.TrimSpace(o.ID)
	if id == "" {
		id = fmt.Sprintf("out-%d", idx+1)
	}
	return OutputItem{
		ID:         id,
		PhaseID:    strings.TrimSpace(o.PhaseID),
		Kind:       kind,
		Title:      clampText(nonEmptyOr(o.Title, "Output"), 120),
		Subtitle:   clampText(strings.TrimSpace(o.Subtitle), 180),
		Content:    clampText(strings.TrimSpace(o.Content), 16000),
		LocalPath:  lp,
		PreviewURL: strings.TrimSpace(o.PreviewURL),
		Badge:      clampText(strings.TrimSpace(o.Badge), 40),
	}
}

func normalizeUIAction(a UIAction, idx int) (UIAction, bool) {
	lbl := strings.TrimSpace(a.Label)
	if lbl == "" {
		return UIAction{}, false
	}
	kind := strings.ToLower(strings.TrimSpace(a.Kind))
	if !allowedActionKinds[kind] {
		kind = "custom"
	}
	target := strings.TrimSpace(a.Target)
	if kind == "open_url" && target != "" && !strings.HasPrefix(strings.ToLower(target), "http://") && !strings.HasPrefix(strings.ToLower(target), "https://") {
		return UIAction{}, false
	}
	if kind == "open_path" && target != "" {
		target = filepath.Clean(target)
	}
	id := strings.TrimSpace(a.ID)
	if id == "" {
		id = fmt.Sprintf("act-%d", idx+1)
	}
	return UIAction{
		ID:          id,
		PhaseID:     strings.TrimSpace(a.PhaseID),
		Label:       clampText(lbl, 60),
		Kind:        kind,
		Target:      clampText(target, 320),
		Description: clampText(strings.TrimSpace(a.Description), 200),
	}, true
}

// ApplyRightPanePatch merges validated RightPane updates onto an existing RightPaneState and refreshes local image URLs.
func ApplyRightPanePatch(rp *RightPaneState, patch *RightPanePatch, activePhaseID string, resolvePreview func(localPath string) string) {
	if rp == nil || patch == nil {
		return
	}
	if patch.Title != nil && *patch.Title != "" {
		rp.Title = *patch.Title
	}
	if patch.Subtitle != nil {
		rp.Subtitle = *patch.Subtitle
	}
	if patch.LinkedPhaseIDs != nil {
		rp.LinkedPhaseIDs = append([]string(nil), patch.LinkedPhaseIDs...)
	}
	if patch.JoinedTabTitle != nil {
		rp.JoinedTabTitle = *patch.JoinedTabTitle
	}

	if patch.ReplaceAssets {
		rp.SelectedAssets = filterLockedAssets(rp.SelectedAssets)
	}
	if len(patch.SelectedAssets) > 0 {
		for _, incoming := range patch.SelectedAssets {
			if incoming.PhaseID == "" {
				incoming.PhaseID = activePhaseID
			}
			if incoming.LocalPath != "" && resolvePreview != nil {
				if u := resolvePreview(incoming.LocalPath); u != "" {
					incoming.PreviewURL = u
				}
			}
			upsertSelectedAsset(&rp.SelectedAssets, incoming)
		}
	}

	if patch.ReplaceLayers {
		rp.BlueprintLayers = filterLockedLayers(rp.BlueprintLayers)
	}
	if len(patch.BlueprintLayers) > 0 {
		for _, incoming := range patch.BlueprintLayers {
			if incoming.PhaseID == "" {
				incoming.PhaseID = activePhaseID
			}
			if incoming.SourcePath != "" && resolvePreview != nil {
				if u := resolvePreview(incoming.SourcePath); u != "" {
					incoming.PreviewURL = u
				}
			}
			upsertBlueprintLayer(&rp.BlueprintLayers, incoming)
		}
		sort.SliceStable(rp.BlueprintLayers, func(i, j int) bool {
			return rp.BlueprintLayers[i].Order < rp.BlueprintLayers[j].Order
		})
	}

	if patch.ReplaceOutputs {
		rp.Outputs = filterLockedOutputs(rp.Outputs)
	}
	if len(patch.Outputs) > 0 {
		for _, incoming := range patch.Outputs {
			if incoming.PhaseID == "" {
				incoming.PhaseID = activePhaseID
			}
			if incoming.LocalPath != "" && resolvePreview != nil {
				if u := resolvePreview(incoming.LocalPath); u != "" {
					incoming.PreviewURL = u
				}
			}
			upsertOutputItem(&rp.Outputs, incoming)
		}
	}

	if patch.ReplaceActions {
		actions := make([]UIAction, 0, len(patch.Actions))
		for _, a := range patch.Actions {
			if a.PhaseID == "" {
				a.PhaseID = activePhaseID
			}
			actions = append(actions, a)
		}
		rp.Actions = actions
	} else if len(patch.Actions) > 0 {
		for _, a := range patch.Actions {
			if a.PhaseID == "" {
				a.PhaseID = activePhaseID
			}
			upsertUIAction(&rp.Actions, a)
		}
	}
}

// ApplyLiveEvent validates and folds one incremental NDJSON side-channel event into the active Session in real time.
func ApplyLiveEvent(sess *Session, ev LivePatchEvent, resolvePreview func(localPath string) string, now time.Time) bool {
	if sess == nil {
		return false
	}
	ts := now.UTC().Format(time.RFC3339)
	changed := false

	switch strings.ToLower(strings.TrimSpace(ev.Type)) {
	case "pulse":
		if u := clampText(strings.TrimSpace(ev.Understanding), 220); u != "" && u != sess.Pulse.Understanding {
			sess.Pulse.Understanding = u
			changed = true
		}
		if d := clampText(strings.TrimSpace(ev.Doing), 140); d != "" && d != sess.Pulse.Doing {
			sess.Pulse.Doing = d
			appendPulseEvent(&sess.Pulse, PulseEvent{Kind: "thought", Detail: d, Timestamp: ts})
			changed = true
		}
		if n := clampText(strings.TrimSpace(ev.Next), 140); n != "" && n != sess.Pulse.Next {
			sess.Pulse.Next = n
			changed = true
		}
		if changed {
			sess.Pulse.UpdatedAt = ts
		}

	case "phases":
		if len(ev.Phases) > 0 {
			sess.Phases = normalizePhases(ev.Phases)
			changed = true
		}
		if strings.TrimSpace(ev.ActivePhaseID) != "" {
			sess.ActivePhaseID = strings.TrimSpace(ev.ActivePhaseID)
			changed = true
		}
		if strings.TrimSpace(ev.ActiveSubID) != "" {
			sess.ActiveSubPhaseID = strings.TrimSpace(ev.ActiveSubID)
			changed = true
		}

	case "select_asset":
		if ev.Asset != nil {
			a := normalizeSelectedAsset(*ev.Asset, len(sess.RightPane.SelectedAssets))
			if isExcludedAsset(sess.ExcludedAssets, a.ID, a.LocalPath) {
				break
			}
			if a.PhaseID == "" {
				a.PhaseID = sess.ActivePhaseID
			}
			if a.PreviewURL == "" && a.LocalPath != "" && resolvePreview != nil {
				a.PreviewURL = resolvePreview(a.LocalPath)
			}
			upsertSelectedAsset(&sess.RightPane.SelectedAssets, a)
			projectSelectedAssetsIntoBlueprint(sess)
			appendPulseEvent(&sess.Pulse, PulseEvent{
				Kind:      "update",
				Detail:    fmt.Sprintf("Selected %s (%s)", a.Name, a.Role),
				Timestamp: ts,
			})
			changed = true
		}

	case "blueprint_layer":
		if ev.Layer != nil {
			l := normalizeBlueprintLayer(*ev.Layer, len(sess.RightPane.BlueprintLayers))
			if l.PhaseID == "" {
				l.PhaseID = sess.ActivePhaseID
			}
			if l.PreviewURL == "" && l.SourcePath != "" && resolvePreview != nil {
				l.PreviewURL = resolvePreview(l.SourcePath)
			}
			upsertBlueprintLayer(&sess.RightPane.BlueprintLayers, l)
			sort.SliceStable(sess.RightPane.BlueprintLayers, func(i, j int) bool {
				return sess.RightPane.BlueprintLayers[i].Order < sess.RightPane.BlueprintLayers[j].Order
			})
			appendPulseEvent(&sess.Pulse, PulseEvent{
				Kind:      "update",
				Detail:    fmt.Sprintf("Blueprint layer %d: %s", l.Order, l.Name),
				Timestamp: ts,
			})
			changed = true
		}

	case "blueprint_result":
		if ev.BlueprintResult != nil {
			if sess.Blueprint == nil && strings.EqualFold(ev.BlueprintResult.Origin, "ai") {
				sess.Blueprint = &BlueprintInput{CompositionStyle: "auto"}
			}
			if sess.Blueprint != nil {
				composites := collectCompositeOutputPaths(sess.RightPane.Outputs)
				turnNum := len(sess.Checkpoints) + 1
				if applyBlueprintResults(sess.Blueprint, []BlueprintItemResult{*ev.BlueprintResult}, resolvePreview, composites, sess.ExcludedAssets, turnNum) {
					appendPulseEvent(&sess.Pulse, PulseEvent{
						Kind:      "update",
						Detail:    fmt.Sprintf("Blueprint result %s: %s", ev.BlueprintResult.ItemID, ev.BlueprintResult.Status),
						Timestamp: ts,
					})
					changed = true
				}
			}
		}

	case "output":
		if ev.Output != nil {
			o := normalizeOutputItem(*ev.Output, len(sess.RightPane.Outputs))
			if o.PhaseID == "" {
				o.PhaseID = sess.ActivePhaseID
			}
			if o.PreviewURL == "" && o.LocalPath != "" && resolvePreview != nil {
				o.PreviewURL = resolvePreview(o.LocalPath)
			}
			upsertOutputItem(&sess.RightPane.Outputs, o)
			if sess.Blueprint != nil {
				sanitizeBlueprintBoardResults(sess.Blueprint, collectCompositeOutputPaths(sess.RightPane.Outputs))
			}
			appendPulseEvent(&sess.Pulse, PulseEvent{
				Kind:      "update",
				Detail:    fmt.Sprintf("Updated output: %s", o.Title),
				Timestamp: ts,
			})
			changed = true
		}

	case "summary":
		if s := clampText(strings.TrimSpace(ev.Summary), 1400); s != "" && s != sess.TurnSummary {
			sess.TurnSummary = s
			changed = true
		}
	}

	if changed {
		sess.UpdatedAt = ts
	}
	return changed
}

func appendPulseEvent(p *PulseState, ev PulseEvent) {
	if p == nil || strings.TrimSpace(ev.Detail) == "" {
		return
	}
	if n := len(p.RecentEvents); n > 0 && p.RecentEvents[n-1].Detail == ev.Detail && p.RecentEvents[n-1].Kind == ev.Kind {
		return
	}
	p.RecentEvents = append(p.RecentEvents, ev)
	if len(p.RecentEvents) > maxPulseEvents {
		p.RecentEvents = p.RecentEvents[len(p.RecentEvents)-maxPulseEvents:]
	}
}

func filterLockedAssets(in []SelectedAssetItem) []SelectedAssetItem {
	var out []SelectedAssetItem
	for _, a := range in {
		if a.Locked {
			out = append(out, a)
		}
	}
	return out
}

func filterLockedLayers(in []BlueprintLayer) []BlueprintLayer {
	var out []BlueprintLayer
	for _, l := range in {
		if l.Locked {
			out = append(out, l)
		}
	}
	return out
}

func filterLockedOutputs(in []OutputItem) []OutputItem {
	var out []OutputItem
	for _, o := range in {
		if o.Locked {
			out = append(out, o)
		}
	}
	return out
}

func upsertSelectedAsset(list *[]SelectedAssetItem, item SelectedAssetItem) {
	for i := range *list {
		cur := &(*list)[i]
		if cur.ID == item.ID || (item.LocalPath != "" && strings.EqualFold(cur.LocalPath, item.LocalPath)) {
			if cur.Locked {
				return
			}
			if item.PreviewURL == "" {
				item.PreviewURL = cur.PreviewURL
			}
			*cur = item
			return
		}
	}
	*list = append(*list, item)
}

func upsertBlueprintLayer(list *[]BlueprintLayer, item BlueprintLayer) {
	for i := range *list {
		cur := &(*list)[i]
		if strings.EqualFold(cur.Name, item.Name) {
			if cur.Locked {
				return
			}
			if item.PreviewURL == "" {
				item.PreviewURL = cur.PreviewURL
			}
			*cur = item
			return
		}
	}
	// Avoid silently overwriting an unrelated layer when order collides: shift colliding orders up by 1.
	collides := false
	for i := range *list {
		if (*list)[i].Order == item.Order {
			collides = true
			break
		}
	}
	if collides {
		for i := range *list {
			if (*list)[i].Order >= item.Order {
				(*list)[i].Order++
			}
		}
	}
	*list = append(*list, item)
}

func upsertOutputItem(list *[]OutputItem, item OutputItem) {
	for i := range *list {
		cur := &(*list)[i]
		samePath := item.LocalPath != "" && cur.LocalPath != "" && strings.EqualFold(filepath.Clean(cur.LocalPath), filepath.Clean(item.LocalPath))
		if cur.ID == item.ID || samePath || strings.EqualFold(cur.Title, item.Title) {
			if cur.Locked {
				return
			}
			if item.PreviewURL == "" {
				item.PreviewURL = cur.PreviewURL
			}
			*cur = item
			return
		}
	}
	*list = append(*list, item)
}

func upsertUIAction(list *[]UIAction, item UIAction) {
	for i := range *list {
		cur := &(*list)[i]
		if cur.ID == item.ID || strings.EqualFold(cur.Label, item.Label) {
			*cur = item
			return
		}
	}
	*list = append(*list, item)
}

func isRedundantOtherOption(label string) bool {
	lower := strings.ToLower(strings.TrimSpace(label))
	return lower == "other" || strings.HasPrefix(lower, "other (") || strings.HasPrefix(lower, "other:")
}

func clampText(s string, maxLen int) string {
	if maxLen <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return string(runes[:maxLen])
	}
	return strings.TrimSpace(string(runes[:maxLen-3])) + "..."
}

func nonEmptyOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}

func isImageFilePath(p string) bool {
	if p == "" {
		return false
	}
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp":
		return true
	default:
		return false
	}
}

func fileExistsRegular(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
