package skillstudio

import (
	"fmt"
	"short-flow/internal/studio"
	"strings"
)

// workflowIDForSkill maps a Skill Studio key/slug to matching Studio Session workflow IDs.
func matchesSkillWorkflow(rec SkillRecord, workflowID string) bool {
	wf := strings.ToLower(strings.TrimSpace(workflowID))
	key := strings.ToLower(strings.TrimSpace(rec.Key))
	slug := strings.ToLower(strings.TrimSpace(rec.Slug))

	if rec.Kind == KindCustom {
		return wf == key || wf == "custom:"+slug || wf == slug
	}
	if rec.Kind == KindBuiltin {
		switch key {
		case "shortflow-go-live-prep":
			return wf == "go-live-prep"
		case "shortflow-thumbnail-only":
			return wf == "thumbnail-only"
		case "shortflow-packaging-only":
			return wf == "packaging-only"
		case "shortflow-studio", "short-flow":
			// Core/studio protocol applies across all interactive Studio workflows.
			return true
		default:
			return wf == key || wf == slug || wf == strings.TrimPrefix(key, "shortflow-")
		}
	}
	return wf == key || wf == slug
}

// countMatchingSessions counts saved Studio sessions associated with a skill without scanning transcripts for AI.
func countMatchingSessions(rec SkillRecord, sessions []studio.Session) int {
	if len(sessions) == 0 {
		return 0
	}
	n := 0
	for _, s := range sessions {
		if matchesSkillWorkflow(rec, s.WorkflowID) {
			n++
		}
	}
	return n
}

// buildSessionDigests converts persisted Studio sessions into compact, signal-rich forensic digests.
// Called ONLY when the user explicitly triggers opt-in session analysis.
func buildSessionDigests(sessions []studio.Session, rec *SkillRecord, maxSessions int) []SessionDigest {
	if maxSessions <= 0 {
		maxSessions = 12
	}
	out := make([]SessionDigest, 0, maxSessions)
	for _, s := range sessions {
		if rec != nil && rec.Key != "" && !matchesSkillWorkflow(*rec, s.WorkflowID) {
			continue
		}
		// Skip completely empty untouched sessions.
		if len(s.Checkpoints) == 0 && len(s.UserRemovals) == 0 && s.LastError == "" && s.Status == studio.StatusIdle {
			continue
		}

		branches := make(map[string]bool)
		turns := make([]SessionTurnTrace, 0, len(s.Checkpoints))
		for _, cp := range s.Checkpoints {
			if cp.BranchID != "" {
				branches[cp.BranchID] = true
			}
			ansStrings := make([]string, 0, len(cp.SubmittedAnswers))
			for _, a := range cp.SubmittedAnswers {
				part := strings.Join(a.OptionTexts, ", ")
				if w := strings.TrimSpace(a.WriteIn); w != "" {
					if part != "" {
						part += " + write-in: " + w
					} else {
						part = "write-in: " + w
					}
				}
				if part != "" {
					ansStrings = append(ansStrings, clipStr(part, 140))
				}
			}
			turns = append(turns, SessionTurnTrace{
				Index:            cp.Index,
				BranchID:         cp.BranchID,
				PhaseID:          cp.PhaseID,
				UserWriteIn:      clipStr(cp.UserWriteIn, 240),
				SelectedAnswers:  ansStrings,
				AgentTurnSummary: clipStr(cp.TurnSummary, 160),
			})
		}

		// Keep only the most recent 10 checkpoints if a session was very long.
		if len(turns) > 10 {
			turns = turns[len(turns)-10:]
		}

		denied := make([]string, 0)
		for _, p := range s.PendingPermissions {
			if p.Status == "denied" {
				denied = append(denied, p.Rule)
			}
		}

		signals := make([]string, 0)
		if len(branches) > 1 {
			signals = append(signals, fmt.Sprintf("Non-linear flow: user rewound/restarted across %d branches", len(branches)))
		}
		if len(s.UserRemovals) > 0 {
			signals = append(signals, fmt.Sprintf("User removed %d AI-selected/generated item(s) from Right Pane", len(s.UserRemovals)))
		}
		if s.Status == studio.StatusStopped {
			signals = append(signals, "User manually stopped the AI mid-turn")
		}
		if s.Status == studio.StatusError || s.LastError != "" {
			signals = append(signals, "Session hit an error: "+clipStr(s.LastError, 160))
		}
		if len(denied) > 0 {
			signals = append(signals, "Permission(s) denied: "+strings.Join(denied, ", "))
		}
		writeInCount := 0
		for _, t := range turns {
			if t.UserWriteIn != "" {
				writeInCount++
			}
		}
		if writeInCount >= 3 {
			signals = append(signals, fmt.Sprintf("Heavy custom write-in corrections (%d turns had custom text)", writeInCount))
		}

		out = append(out, SessionDigest{
			SessionID:          s.ID,
			Title:              s.Title,
			WorkflowID:         s.WorkflowID,
			Status:             string(s.Status),
			UpdatedAt:          s.UpdatedAt,
			TurnCount:          len(s.Checkpoints),
			BranchCount:        len(branches),
			RewindOrRestart:    len(branches) > 1,
			LastError:          clipStr(s.LastError, 200),
			DeniedPermissions:  denied,
			UserRemovals:       append([]string(nil), s.UserRemovals...),
			FrustrationSignals: signals,
			Turns:              turns,
		})
		if len(out) >= maxSessions {
			break
		}
	}
	return out
}

func clipStr(s string, maxLen int) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) <= maxLen {
		return trimmed
	}
	return strings.TrimSpace(trimmed[:maxLen-1]) + "…"
}
