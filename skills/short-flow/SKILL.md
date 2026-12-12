<!-- short-flow-skill-version: 1 -->
---
name: short-flow
description: >-
  Packages an approved YouTube Short for ShortFlow: reads the cached local
  .mp4 video natively, reviews the client's channel profile and historical edit
  learnings, inspects live YouTube Analytics if available, and writes
  structured metadata (3 title options, description, tags, pinned comment, and
  analytics rationale) to meta.json.
---

# ShortFlow Packaging Skill (`short-flow`)

You are invoked by **ShortFlow** (or manually in a local agent session) to generate high-performing YouTube Shorts packaging for one approved Short bundle.

## Inputs in the Bundle Directory

1. `context.json` — Contains:
   - `videoPath`: Local path to `<YYYY-MM-DD>_<short-slug>.mp4`
   - `shortId`: Short slug
   - `editor`: Editor identifier
   - `feedbackRounds`: Revision feedback notes resolved during editing
   - `regenerationFeedback`: Any feedback from the client requesting a fresh AI pass
   - `channelProfilePath`: Path to the client-owned `channel-profile.md`
   - `learningsPath`: Path to the append-only `learnings.jsonl` history
   - `outputPath`: Exact path where `meta.json` must be written
2. The cached `.mp4` video file at `videoPath`.

## Procedure

1. **Inspect the Video Natively:** Read `videoPath` directly with your file/video reading tool (`read_file`) to observe visual pacing, on-screen captions, spoken hook, and core payoff.
2. **Load Channel Context & Compounding Learnings:**
   - Read `channelProfilePath` (`channel-profile.md`) for tone, target audience, CTA rules, and banned phrases.
   - Read recent entries in `learningsPath` (`learnings.jsonl`) to see which AI titles the client picked, edited, or rejected on previous Shorts.
3. **Consult Live YouTube Analytics (when available):**
   - If your environment has YouTube Analytics tools/MCP configured, query recent Shorts performance (views, average view percentage, swipe-away/retention patterns, top vs. underperforming titles on related topics).
   - Compare what title patterns actually drove clicks and retention on *this* channel rather than guessing generic viral tropes.
4. **Write Strict `meta.json`:** Write valid JSON to `outputPath` with:
   - `schemaVersion`: `1`
   - `shortId`: matching `context.json`
   - `selectedTitleIndex`: `0`
   - `titles`: array of **3 distinct, <=100-character title options** ordered strongest-first (e.g., curiosity gap, direct value, contrarian/hook)
   - `title`: `titles[0]`
   - `description`: concise YouTube Shorts description matching `channel-profile.md` (include `#Shorts` only if the client profile wants it)
   - `tags`: array of targeted topic tags (8–15 concise tags)
   - `pinnedComment`: engaging comment prompt aligned with the video payoff
   - `analyticsRationale`: 2–3 crisp sentences citing what you observed in the video, YT Analytics patterns (or noting if analytics were unavailable), and `learnings.jsonl`
   - `agentId`: your agent identifier (e.g. `"agy"`)
   - `generatedAt`: RFC3339 UTC timestamp
   - `clientEdited`: `false`
   - `regenerationFeedback`: preserved array from `context.json` (if any)

## Rules

- Never alter or delete the `.mp4` video file or `state.json`.
- Only write `meta.json` at `outputPath`.
- If YouTube Analytics tools are unavailable or unauthenticated, state that transparently inside `analyticsRationale` instead of fabricating metrics.
