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

// DefaultChannelProfile is seeded once on first launch and never overwritten on updates.
//go:embed short-flow/channel-profile.md
var DefaultChannelProfile string
