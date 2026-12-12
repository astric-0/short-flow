package skills

import _ "embed"

// CoreSkill is the updatable core ShortFlow SKILL.md bundled inside the executable.
//go:embed short-flow/SKILL.md
var CoreSkill string

// DefaultChannelProfile is seeded once on first launch and never overwritten on updates.
//go:embed short-flow/channel-profile.md
var DefaultChannelProfile string
