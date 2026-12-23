package skills

import _ "embed"

// CoreSkill is the updatable core ShortFlow SKILL.md bundled inside the executable.
//go:embed short-flow/SKILL.md
var CoreSkill string

// ChannelAuditSkill is the updatable YouTube Analytics channel-audit SKILL.md bundled inside the executable.
//go:embed short-flow-channel-audit/SKILL.md
var ChannelAuditSkill string

// SkillMaintainerSkill is the updatable cross-agent skill maintainer SKILL.md bundled inside the executable.
//go:embed short-flow-skill-maintainer/SKILL.md
var SkillMaintainerSkill string

// AssetOrganizerSkill is the Assets Library Sync draft triage & categorization SKILL.md bundled inside the executable.
//go:embed short-flow-asset-organizer/SKILL.md
var AssetOrganizerSkill string

// StudioSkill is the updatable runtime protocol SKILL.md powering ShortFlow's 3-pane AI Studio.
//go:embed shortflow-studio/SKILL.md
var StudioSkill string

// GoLivePrepSkill is the Studio-adapted Go-Live Prep + Thumbnail workflow SKILL.md.
//go:embed shortflow-go-live-prep/SKILL.md
var GoLivePrepSkill string

// ThumbnailOnlySkill is the Studio workflow SKILL.md focused purely on thumbnail creation.
//go:embed shortflow-thumbnail-only/SKILL.md
var ThumbnailOnlySkill string

// PackagingOnlySkill is the Studio workflow SKILL.md focused purely on Title, Description, Tags, and Pinned Chat.
//go:embed shortflow-packaging-only/SKILL.md
var PackagingOnlySkill string

// AIEditorSkill is the updatable AI Editor & Style Grammar SKILL.md bundled inside the executable.
//go:embed shortflow-ai-editor/SKILL.md
var AIEditorSkill string

// DefaultChannelProfile is seeded once on first launch and never overwritten on updates.
//go:embed short-flow/channel-profile.md
var DefaultChannelProfile string
