package studio

// AILayoutSpec describes one interactive AI workspace layout available in ShortFlow.
// Future layouts register here so Skill Studio stays aware of every available setup and can recommend the best fit.
type AILayoutSpec struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	BestFor          []string `json:"bestFor"`
	ProtocolSkillKey string   `json:"protocolSkillKey,omitempty"`
	Available        bool     `json:"available"`
}

// ListAILayouts returns the registered AI Studio layouts available for binding new or customized skills.
func ListAILayouts() []AILayoutSpec {
	return []AILayoutSpec{
		{
			ID:          "studio-3pane",
			Name:        "3-Pane Interactive Studio",
			Description: "Merged Asset Explorer + Live Pulse & Phase Steps + 1-Question Center + Phase-Linked Blueprint & Copy Right Canvas.",
			BestFor: []string{
				"Multi-phase planning & packaging (livestreams, videos, sponsors)",
				"Visual thumbnail/cover design needing asset picking & layer blueprints",
				"Interactive caption/copy workflows saving outputs to Notes",
				"Focused discovery Q&A with instant copy cards or previews",
			},
			ProtocolSkillKey: "shortflow-studio",
			Available:        true,
		},
		{
			ID:          "clip-scout-3pane",
			Name:        "Clips Studio (Scout + Captions)",
			Description: "Two-tab workspace: YouTube VOD Scout (chat + video queue + clip picker/player) and Clip Captions (speaker dialogue, separate emoji copy, synced video player).",
			BestFor: []string{
				"Mining past livestreams & VODs for Shorts/compilation clips",
				"Cross-checking comment timestamps against audio/transcript",
				"Generating multi-speaker captions with Whisper + AI cleanup",
			},
			Available: true,
		},
		{
			ID:          "none",
			Name:        "Standalone Agent Skill (No Studio Layout)",
			Description: "Pure CLI/MCP agent skill synced to your agent directories without launching a ShortFlow Studio workflow tab.",
			BestFor: []string{
				"Background helper utilities and CLI/MCP automations",
				"Cross-agent reference playbooks used inside terminal chats",
			},
			Available: true,
		},
	}
}
