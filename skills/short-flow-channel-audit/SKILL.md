<!-- short-flow-channel-audit-skill-version: 1 -->
---
name: short-flow-channel-audit
description: >-
  Audits the client's YouTube channel via live YouTube Analytics tools (and
  existing ShortFlow Uploaded history / learnings) and writes a structured
  4-field Channel Profile JSON for ShortFlow's Settings -> Channel & AI tab.
---

# ShortFlow Channel Audit Skill (`short-flow-channel-audit`)

You are invoked by **ShortFlow** to inspect a creator's YouTube channel performance and automatically populate the 4 compact Channel DNA fields used for future YouTube Shorts packaging.

## Inputs Provided

`audit-context.json` contains:
- `outputPath`: Exact JSON file path where your result must be written.
- `channelHint`: Optional `@handle`, YouTube channel URL, or creator note entered by the user.
- `existingProfile`: Current saved `BrandProfile` (if any).
- `uploadedShorts`: Already-published Shorts tracked in ShortFlow (`shortId`, `title`, `youtubeUrl`, `publishedAt`).
- `learningsPath`: Path to append-only `learnings.jsonl` recording client title picks and edits.

## Procedure

1. **Check Live YouTube Analytics (Primary Source):**
   - If YouTube Analytics / YouTube Data MCP or local tools are available, query recent Shorts (last 20–50 Shorts) for:
     - Views, Viewed vs. Swiped Away %, and Average Percentage Viewed.
     - Which **title hooks, word counts, and phrasing** drove above-average Viewed% and retention.
     - Which patterns consistently underperformed or triggered early swipes.
     - Description / hashtag patterns used by the channel (no fake URL promises since Shorts descriptions strip link clickability).
2. **Inspect Local History (`uploadedShorts` + `learnings.jsonl`):**
   - Review titles the client actually selected/edited in `learningsPath` and published Shorts in `uploadedShorts`.
   - Use `channelHint` if provided.
3. **Write Strict Output JSON to `outputPath`:**
   Write valid JSON to `outputPath` (and return the same JSON object in your final response) with **exactly these fields**:
   - `nicheAndAudience`: 1–2 concise sentences describing channel niche, core viewer, and voice/tone (e.g., *"Developers building local desktop apps; direct, practical engineering tone, zero hype."*).
   - `winningExamples`: array of 3–6 crisp Shorts titles (`<=60` chars ideal) grounded in actual top performers on the channel (or best local history if YT Analytics is unavailable).
   - `avoidAndCta`: 1–3 concise lines listing words/clichés/clickbait patterns to avoid PLUS standard Shorts description/hashtag rules (e.g., *"Avoid 'INSANE', clickbait caps, and unclickable links. End descriptions with 1 keyword line + #Shorts."*).
   - `analyticsNotes`: 2–4 crisp sentences summarizing concrete retention, swipe-away, and title-length insights from YouTube Analytics.
   - `titleTargetChars`: recommended target title character limit for mobile feed visibility (default `60`).
   - `includeShortsTag`: boolean (`true` unless channel avoids `#Shorts`).

## Rules

- **Never fabricate metrics:** If YouTube Analytics tools are unavailable or unauthenticated in this session, explicitly state *"Live YouTube Analytics tools were unavailable during this audit."* inside `analyticsNotes` and infer strictly from `uploadedShorts`, `learningsPath`, and `channelHint`.
- Keep all 4 fields tight, scannable, and Shorts-focused.
- Only write `outputPath`; never modify video files or `learnings.jsonl`.
