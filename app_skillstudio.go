package main

import (
	"errors"
	"fmt"
	"short-flow/internal/skillstudio"
	"short-flow/internal/studio"
)

func (a *App) emitSkillStudioAndWorkflows(st skillstudio.StudioState) {
	a.emit("shortflow:skillstudio", st)
	a.emit("shortflow:skill", a.skill.Status())
	if a.studio != nil {
		a.emit("shortflow:studio-workflows", a.studio.ListWorkflows())
	}
}

// GetSkillStudioState returns registered AI layouts, skills, convo threads, and session counts.
func (a *App) GetSkillStudioState() skillstudio.StudioState {
	if a.skillStudio == nil {
		return skillstudio.StudioState{Layouts: studio.ListAILayouts(), Skills: []skillstudio.SkillRecord{}}
	}
	return a.skillStudio.ListState()
}

// SaveSkillStudioSkill saves a built-in override, custom Studio skill, or external skill and returns the saved canonical key.
func (a *App) SaveSkillStudioSkill(req skillstudio.SaveSkillRequest) (skillstudio.SaveSkillResult, error) {
	if a.skillStudio == nil {
		return skillstudio.SaveSkillResult{}, errors.New("Skill Studio manager is not initialized")
	}
	st, savedRec, err := a.skillStudio.SaveSkill(req)
	if err != nil {
		return skillstudio.SaveSkillResult{State: st}, err
	}
	a.emitSkillStudioAndWorkflows(st)
	return skillstudio.SaveSkillResult{State: st, SavedKey: savedRec.Key}, nil
}

// ResetSkillStudioBuiltin removes a user override to restore the embedded built-in default skill.
func (a *App) ResetSkillStudioBuiltin(key string, syncToAgent bool) (skillstudio.StudioState, error) {
	if a.skillStudio == nil {
		return skillstudio.StudioState{}, errors.New("Skill Studio manager is not initialized")
	}
	st, err := a.skillStudio.ResetBuiltinSkill(key, syncToAgent)
	if err != nil {
		return st, err
	}
	a.emitSkillStudioAndWorkflows(st)
	return st, nil
}

// DeleteSkillStudioCustom moves a custom Skill Studio folder to the Windows Recycle Bin.
func (a *App) DeleteSkillStudioCustom(slugOrKey string) (skillstudio.StudioState, error) {
	if a.skillStudio == nil {
		return skillstudio.StudioState{}, errors.New("Skill Studio manager is not initialized")
	}
	st, err := a.skillStudio.DeleteCustomSkill(slugOrKey)
	if err != nil {
		return st, err
	}
	a.emitSkillStudioAndWorkflows(st)
	return st, nil
}

// SyncSkillStudioToAgent writes the selected skill's SKILL.md into ~/.gemini/config/skills/.
func (a *App) SyncSkillStudioToAgent(key string) (skillstudio.StudioState, error) {
	if a.skillStudio == nil {
		return skillstudio.StudioState{}, errors.New("Skill Studio manager is not initialized")
	}
	st, _, err := a.skillStudio.SyncSkillToAgent(key)
	if err != nil {
		return st, err
	}
	a.emitSkillStudioAndWorkflows(st)
	return st, nil
}

// SendSkillStudioMessage runs one conversational AI Skill Architect turn (including opt-in session audits).
func (a *App) SendSkillStudioMessage(req skillstudio.ConvoRequest) (skillstudio.StudioState, error) {
	if a.skillStudio == nil {
		return skillstudio.StudioState{}, errors.New("Skill Studio manager is not initialized")
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return skillstudio.StudioState{}, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}
	st, _, err := a.skillStudio.SendConvoTurn(
		a.baseCtx(),
		req,
		ag,
		cfg.AgentModels[ag.ID],
		cfg.AgentEffort,
		cfg.NotesLocalDir,
		cfg.AssetsLocalDir,
	)
	if err != nil {
		return st, err
	}
	a.emit("shortflow:skillstudio", st)
	return st, nil
}

// ClearSkillStudioThread clears saved conversation history for one skill thread (via Recycle Bin).
func (a *App) ClearSkillStudioThread(threadKey string) (skillstudio.StudioState, error) {
	if a.skillStudio == nil {
		return skillstudio.StudioState{}, errors.New("Skill Studio manager is not initialized")
	}
	st, err := a.skillStudio.ClearThread(threadKey)
	if err != nil {
		return st, err
	}
	a.emit("shortflow:skillstudio", st)
	return st, nil
}

// MarkSkillStudioDraftApplied marks a draft proposal in conversation history as applied to the editor.
func (a *App) MarkSkillStudioDraftApplied(threadKey, messageID string) (skillstudio.StudioState, error) {
	if a.skillStudio == nil {
		return skillstudio.StudioState{}, errors.New("Skill Studio manager is not initialized")
	}
	st, err := a.skillStudio.MarkDraftApplied(threadKey, messageID)
	if err != nil {
		return st, err
	}
	a.emit("shortflow:skillstudio", st)
	return st, nil
}

// DraftSkillWithAI asks the active AI agent to propose or refine a skill and recommend the best AI layout.
func (a *App) DraftSkillWithAI(req skillstudio.AuthorRequest) (skillstudio.AuthorDraft, error) {
	if a.skillStudio == nil {
		return skillstudio.AuthorDraft{}, errors.New("Skill Studio manager is not initialized")
	}
	cfg := a.settings.Get()
	ag, ok := a.agents.Find(cfg.ActiveAgentID)
	if !ok {
		return skillstudio.AuthorDraft{}, fmt.Errorf("active agent %q not found in agents.json", cfg.ActiveAgentID)
	}
	return a.skillStudio.DraftWithAI(
		a.baseCtx(),
		req,
		ag,
		cfg.AgentModels[ag.ID],
		cfg.AgentEffort,
		cfg.NotesLocalDir,
		cfg.AssetsLocalDir,
	)
}
