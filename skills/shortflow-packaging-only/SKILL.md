<!-- short-flow-skill-version: 5 -->
---
name: shortflow-packaging-only
description: >-
  Complete Title, Copy, Promo, and ShortFlow Notes packaging workflow inside
  ShortFlow AI Studio (livestreams or Shorts) combining youtube-live-packaging,
  youtube-shorts-packaging, and youtube-community-promo—without running
  thumbnail image generation unless asked.
---

# ShortFlow Title, Copy & Promo Packaging (`shortflow-packaging-only`)

Follow **`shortflow-studio`** for all UI formatting, `live.jsonl` streaming, and `output.json` turn envelopes. Keep your full creator craft from `youtube-live-packaging`, `youtube-shorts-packaging`, and `youtube-community-promo`, saving finalized packages cleanly into **ShortFlow Notes** (`notesRootDir`) rather than Notion.

---

## Core Continuity Rules

1. **Respect `input.json -> contextPatch`, `creativeBrief`, `blueprintInput`, `userLockedItems[]` & `recentNotes`:** Check `recentNotes[]` (in `streams/` and `clip-caption/`) so you avoid repeating hooks and can reference existing notes. Honor `creativeBrief` (`energy`, `thumbText`) and `blueprintInput` (if provided) when proposing titles and thumbnail/on-screen text concepts. Persist `format`, `targetNoteSection` (`"streams"` for livestreams/videos, `"clip-caption"` for YouTube Shorts — ShortFlow's **Save Note** button reads this directly), `game`, `streamDate`, `titleStyle`, `dayNumber`, `finalTitle`, `thumbnailText`, `thumbnailConcept`, `description`, `tags`, `pinnedComment`, `promoPosts`, and `savedNoteDir` in `contextPatch`. Never alter or overwrite Right Pane outputs with `locked: true` (`userLockedItems[]`).
2. **Never Self-Approve Gates & Honor Opt-Outs:** Stop with `status: "waiting_input"` before writing the final Note folder, and generate **only** the promo formats the user actually selects. Always provide natural skip/none options on optional questions (e.g., *"Skip Promo"*, *"No thumbnail text"*), treat any `optionIds: ["__none__"]` answer as a hard opt-out (omit completely, never re-ask), and never propose thumbnail text when `creativeBrief.thumbText == "none"`.

---

## Phase 1: Discovery & Title Angles (`phase-1`)

1. **Silent Context Check:** Review `input.json -> recentNotes[]` and run `youtube-readonly` (`-Command Videos -MaxResults 15`) if available to avoid repeating titles and auto-detect the next `DAY X`.
2. **Batched Discovery Questions (`questions[]`):** Skip answered fields and emit 2–4 crisp questions in one turn (`Format`: Livestream vs Short, `Title Style`, `Game / Topic & Mood`, plus `Clip Length` retention check for Shorts).
3. **Propose 3–4 Title + Thumbnail/On-Screen Text Angles:** Pair each title (`🔴` for live) with 2–4 word overlay/hook text + concise Visual Concept (without running image generation).

---

## Phase 2: Full Copy Package (`phase-2`)

1. **Deliver Complete Ready-to-Copy Package (`rightPane.outputs[]`, `phaseId: "phase-2"`):**
   Publish separate `copy` cards for `Final Title`, `Thumbnail Text & Concept`, `Full Description`, `YouTube Studio Tags`, and `Pinned Chat Comment`.
2. **Copy Approval Gate (`questions[]`):** Ask whether to refine copy, proceed to **Phase 3 (Promo & Save to Notes)**, or complete now.

---

## Phase 3: Community Promo & Save to Notes (`phase-3`)

1. **Targeted Promo Selection (`questions[]`, multi-select):** Ask which promo formats the creator wants (`YouTube Community Post`, `YouTube Community Poll`, `Discord Going-Live`, `Instagram Story caption`, or `Skip Promo`) and generate **only** requested formats.
2. **Confirmed Save to ShortFlow Notes (`<notesRootDir>\<section>\`):**
   - Ask confirmation (`Save as Ready Note in streams`, `Save to clip-caption`, `Save as Draft`, or `Skip saving note`).
   - Create `<notesRootDir>\<section>\<YYYY-MM-DD_HH-mm> - <safe-slug> - <context>\note.md` using YAML frontmatter (`title`, `status`, `context`, `dateTime`, `sessionId`), **dedicated `##` sections**, and **fenced ```` ```text ```` code blocks for every copyable item**:
     - For **`streams`**: `## Final Title`, `## Thumbnail Concept` (prose + optional ```` ```text ```` text overlay), `## Description`, `## Tags`, `## Pinned Comment`, plus **separate `##` sections per generated promo** (`## YouTube Community Post`, `## YouTube Community Poll`, `## Discord Going-Live Promo`, `## Instagram Story Promo`, never merged under one `## Promo` header)—with each copyable block inside a fenced ```` ```text ```` code block.
     - For **`clip-caption`**: `## Clip Hook`, `## Caption`, `## Hashtags`, `## Source Clip`, plus separate promo sections if generated—each copyable block inside a fenced ```` ```text ```` code block.
   - Surface `{"id":"open-note-dir","label":"Open Note Folder","kind":"open_path","target":"<noteDir>"}` in `rightPane.actions[]`, mark `status: "completed"`, and return a concise readiness summary.
