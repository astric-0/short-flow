<!-- short-flow-skill-version: 3 -->
---
name: short-flow
description: >-
  Packages an approved YouTube Short for ShortFlow: reads the cached local
  .mp4 video natively, honors optional client steering notes, reviews the
  auto-filled Channel Profile and historical edit learnings, inspects live
  YouTube Analytics if available, and writes concise Shorts-ready metadata to
  meta.json.
---

# ShortFlow Packaging Skill (`short-flow`)

You are invoked by **ShortFlow** (or manually in a local agent session) to generate YouTube Shorts packaging for one approved Short bundle.

## Inputs in the Bundle Directory

1. `context.json` — Contains:
   - `videoPath`: Local path to `<YYYY-MM-DD>_<short-slug>.mp4`
   - `shortId` & optional `displayName`, `editor`
   - `feedbackRounds`: Revision feedback notes resolved during editing
   - `regenerationFeedback`: Client hints or requested refinements (before or after Pass 1)
   - `channelProfilePath`: Path to the client-owned `channel-profile.md`
   - `learningsPath`: Path to append-only `learnings.jsonl` history
   - `extraContextDirs`: Optional extra folders configured by the client
   - `outputPath`: Exact path where `meta.json` must be written
2. The cached `.mp4` video file at `videoPath`.

## Procedure

1. **Inspect the Video Natively:** Read `videoPath` directly with your file/video reading tool (`read_file`) to observe visual pacing, on-screen captions, spoken hook, and core payoff. (If resuming an already-watched conversation cleanly, apply requested refinements without drifting from the actual video.)
2. **Load Channel Context & Learnings:**
   - Read `channelProfilePath` (`channel-profile.md`) for niche/tone, winning title patterns, avoid rules/CTA, and analytics insights.
   - Review recent `learningsPath` (`learnings.jsonl`) entries to see which AI titles the client picked or edited.
   - Prioritize `regenerationFeedback` if present — treat those as direct creative hints/corrections.
3. **Consult Live YouTube Analytics (when available):**
   - If your environment has YouTube Analytics tools/MCP configured, check recent Shorts performance (views, Viewed vs. Swiped Away %, average percentage viewed, top titles vs weak titles).
4. **Write Strict Shorts-First `meta.json`:** Write valid JSON to `outputPath` with:
   - `schemaVersion`: `1`
   - `shortId`: matching `context.json`
   - `selectedTitleIndex`: `0`
   - `titles`: array of **3 distinct Shorts title options** ordered strongest-first. **Front-load the hook into the first ~40–60 characters** so it isn't truncated on the mobile Shorts feed (hard YouTube limit: `100` chars). Plain text only — no markdown bold/italics.
   - `title`: `titles[0]`
   - `description`: **Shorts-sized plain-text description** (1–2 crisp keyword/context lines + optional `#Shorts` / hashtags per `channel-profile.md`). Do NOT write long-form multi-paragraph essays or expect external URLs to be clickable inside Shorts descriptions.
   - `tags`: concise array of **5–8 targeted search tags** (YouTube weights tags lightly on Shorts; focus on key topics & common variants).
   - `pinnedComment`: short, engaging comment prompt aligned with the video payoff.
   - `analyticsRationale`: 2–3 crisp sentences citing what you observed in the video, YT Analytics patterns (or noting if analytics were unavailable), and `learnings.jsonl`.
   - `agentId`: your agent identifier (e.g. `"agy"`)
   - `generatedAt`: RFC3339 UTC timestamp
   - `clientEdited`: `false`
   - `regenerationFeedback`: preserved array from `context.json` (if any)

## Rules

- Never alter or delete the `.mp4` video file or `state.json`.
- Only write `meta.json` at `outputPath`.
- If YouTube Analytics tools are unavailable or unauthenticated, state that transparently inside `analyticsRationale` instead of fabricating metrics.
