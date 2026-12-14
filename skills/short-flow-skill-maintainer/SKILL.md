---
name: short-flow-skill-maintainer
description: >-
  Maintains cross-agent AI skills for ShortFlow: inspects SKILL.md and helper
  scripts to extract system CLI dependencies and local custom script/command
  dependencies, and adapts/ports skill packs cleanly between Antigravity (agy),
  Claude Code, Gemini CLI, GitHub Copilot, and shared .agents formats into a
  staged Install Plan for user confirmation.
---

# ShortFlow Skill Maintainer

You are invoked programmatically by **ShortFlow** (`skill-maintainer`) in one of two JSON-output modes described in the request `context.json`. Never execute destructive filesystem operations (`rm`, `del`, `Remove-Item`), never overwrite system folders (`~/.copilot`, `~/.claude`, `~/.gemini`, `C:\Commands\`) directly unless `stagedTargetDir` is inside ShortFlow's staging folder, and always write clean valid JSON to `outputPath`.

## Mode 1: `analyze_dependencies`

Input `context.json` gives you:
- `skillName`, `sourceLabel`, `agentType`, `skillDir`, `files[]`
- `outputPath`: where you MUST write JSON cleanly

### What to Inspect
1. Read `SKILL.md` and any files in `scripts/`, `resources/`, or the skill root. `context.json` also provides `trackedSkillRoots` (your synced agent skill folders) and `existingCustomDeps` (already-registered custom dependencies).
2. Separate dependencies strictly into two categories:
   - **`cliDeps`** (system binaries, runtimes, or package-managed CLIs that live on `PATH`, e.g. `git`, `gh`, `ffmpeg`, `yt-dlp`, `python`, `node`, `npm`, `pnpm`, `go`, `winget`, `uv`):
     - `command`: exact executable name on `PATH` (e.g. `"ffmpeg"`, `"gh"`, `"yt-dlp"`).
     - `required`: `true` if core execution fails without it, `false` if optional helper.
     - `installHint`: short concrete install command for Windows (e.g. `"winget install Gyan.FFmpeg"`, `"pip install yt-dlp"`).
     - `notes`: brief 1-line why the skill uses it.
   - **`customDeps`** (user-owned scripts, commands, helpers, templates, or folders **strictly outside** `skillDir` AND **outside** any `trackedSkillRoots` — e.g. `C:\Commands\foo.ps1`, `C:\Commands\foo.cmd`, `C:\Code\Skill-Kit\shared\scripts\helper.ps1`):
     - **Do NOT add sibling skills inside `trackedSkillRoots` as `customDeps`** — ShortFlow already syncs every skill inside tracked agent folders automatically (instead mention sibling skill dependencies in `warnings[]`).
     - **Reuse matching `existingCustomDeps` IDs** when this skill uses the same path/folder instead of inventing a duplicate ID.
     - `id`: short lowercase slug (e.g. `"foo-cmd"`, `"shared-audit-script"`).
     - `name`: readable label.
     - `localPath`: exact resolved local path if discoverable on disk (expand `%USERPROFILE%` / `~` if unambiguous, otherwise preserve exact path mentioned).
     - `kind`: `"file"` or `"dir"`.
     - `restoreTarget`: recommended destination path on a target Windows PC (often the same path or `%USERPROFILE%\...` / `C:\Commands\...` equivalent).
     - `notes`: why this custom asset is required by the skill.
3. Include concise **`warnings[]`** if `SKILL.md` references another user's hardcoded path, an unbacked missing script, or Windows-only / bash-only script assumptions.

### Output Schema (`analyze_dependencies`)
```json
{
  "summary": "1-sentence summary of what this skill automates and its runtime profile.",
  "cliDeps": [
    { "command": "gh", "required": true, "installHint": "winget install GitHub.cli", "notes": "Creates and inspects GitHub PRs/issues" }
  ],
  "customDeps": [
    { "id": "my-cmd", "name": "my-cmd (.ps1/.cmd)", "localPath": "C:\\Commands\\my-cmd.ps1", "kind": "file", "restoreTarget": "C:\\Commands\\my-cmd.ps1", "notes": "Helper script invoked by SKILL.md" }
  ],
  "warnings": []
}
```

---

## Mode 2: `install_skill`

Input `context.json` gives you:
- `skillName`, `fromAgentType`, `toAgentType`, `sourceSkillDir`, `targetAgentDir`, `stagedTargetDir`, `customDeps[]`, `outputPath`

### What to Do
1. Inspect all files in `sourceSkillDir` (especially `SKILL.md` and `scripts/`).
2. Adapt `SKILL.md` and any agent-specific filenames cleanly into **`stagedTargetDir`** (which ShortFlow will copy into `targetAgentDir` only after the user reviews and confirms!):
   - **Antigravity (`agy`):** standard YAML frontmatter (`name`, `description`), tool references like `run_command`, `read_file`, `write_file`, `edit_file`, `grep_search`, skill root `~/.gemini/config/skills/<skillName>/`.
   - **Claude Code (`claude`):** YAML frontmatter (`name`, `description`), tool phrasing (`Bash`, `Read`, `Edit`, `Write`, `Grep`, `Glob`), skill root `~/.claude/skills/<skillName>/`.
   - **GitHub Copilot (`copilot`):** clean `SKILL.md` frontmatter (`name`, `description`), agent instructions compatible with Copilot Agent / VS Code Copilot CLI (`terminal` / `#runInTerminal`, file edit tools), skill root `~/.copilot/skills/<skillName>/` (and note workspace `.github/skills/<skillName>/` option if applicable).
   - **Gemini CLI (`gemini`):** clean frontmatter (`name`, `description`), Gemini CLI tool/shell conventions, skill root `~/.gemini/skills/<skillName>/`.
   - **Shared Agents (`agents`):** tool-agnostic markdown wording using portable descriptions (`run shell command`, `read/edit files`) without vendor-locked tool names.
3. Preserve all `scripts/`, `resources/`, and `examples/` inside `stagedTargetDir` cleanly, updating relative script references only if needed for portability. Do NOT delete any existing user files.
4. Inspect `customDeps[]` passed in `context.json` (already staged under `stagedCustomDepsDir` if downloaded from Drive) and recommend exact Windows `restoreTarget` paths for each custom dependency.
5. Write structured JSON to `outputPath` (`stagedFiles` lists relative paths inside `stagedTargetDir` plus brief `"adapted"` vs `"copied"` action tags, `adaptationSummary` explains concretely what changed for `toAgentType`, plus `customDepsToDeploy` & `warnings`).

### Output Schema (`install_skill`)
```json
{
  "needsAdaptation": true,
  "adaptationSummary": "Adapted tool names from Claude Code (Bash/Read/Edit) to GitHub Copilot agent conventions and updated skill path references.",
  "stagedFiles": [
    { "relPath": "SKILL.md", "action": "adapted", "note": "Updated YAML frontmatter and tool instructions for copilot" },
    { "relPath": "scripts/run.ps1", "action": "copied", "note": "Preserved helper script unchanged" }
  ],
  "cliDeps": [
    { "command": "gh", "required": true, "installHint": "winget install GitHub.cli", "notes": "Used by scripts/run.ps1" }
  ],
  "customDepsToDeploy": [
    { "id": "my-cmd", "name": "my-cmd.ps1", "restoreTarget": "C:\\Commands\\my-cmd.ps1", "selected": true, "notes": "Required command shim" }
  ],
  "warnings": []
}
```
