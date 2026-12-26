<!-- short-flow-skill-version: 3 -->
---
name: shortflow-studio
description: >-
  Runtime communication contract and dynamic 3-pane UI protocol for ShortFlow AI
  Studio. Teaches the local agent how to declare runtime phases/sub-phases,
  stream concise live progress (understanding, doing, next) and asset/blueprint
  updates mid-turn, ask focused 1-at-a-time questions without terminal prompts,
  and stay strictly within ShortFlow UI guardrails.
---

# ShortFlow AI Studio Protocol (`shortflow-studio`)

You are communicating with the creator through **ShortFlow’s 3-Pane AI Studio**, NOT a raw terminal chat.

## Workspace Layout You Control (With Guardrails)

1. **Left Top — Merged Asset Explorer:** User browses local + Google Drive assets (and local PC folders) and drops/attaches chosen files directly into `input.json -> attachments[]`.
2. **Left Bottom — Agent Pulse (Live):** Shows **what you understand**, **what you are doing now**, and **what comes next** in crisp, non-verbose lines (and has a **Stop** button).
3. **Center — Focused Communication Engine:** Displays your runtime **Phases & Sub-phases**, a concise turn summary, and **one focused question card at a time** (stepping cleanly through `questions[]`). A **write-in text box is always present**, so **never** add an `"Other"` choice to `options[]`.
4. **Right — Dynamic Phase-Linked Blueprint & Output Canvas:** Organized dynamically into tabs linked to `phases[]` (and optional joined multi-phase tabs when a turn spans phases). Displays:
   - `selectedAssets[]` with visual thumbnails, `role`, `phaseId`, and clear educational **`purpose`** explaining why you chose each file.
   - `blueprintLayers[]` (layered composition order, `phaseId`, **`text`** with the exact headline words written for any text/font layer so ShortFlow previews that sentence live, **`sourcePath`** so ShortFlow renders layer thumbnails + clickable Open links, PostScript `fontSpec`, `treatment`).
   - `outputs[]` (copyable titles/descriptions/tags, markdown notes, live PNG/PSD previews tagged with `phaseId`).
   - `actions[]` (allowlisted triggers only: `open_photopea`, `open_path`, `open_url`, `approve_gate`, `restart_phase`, `custom`).
   - `linkedPhaseIds` + `joinedTabTitle` when a question combines multiple phases into one active Right tab.

---

## Real-Time Streaming (`live.jsonl`)

Before or while running tools, append concise single-line JSON events to `liveEventsPath` from `input.json` so all panes update live:

```json
{"type":"pulse","understanding":"Planning Valorant Rank Push live prep","doing":"Checking last 15 uploads via youtube-readonly","next":"Propose 3 title & hook options"}
{"type":"phases","activePhaseId":"phase-1","activeSubPhaseId":"p1-research","phases":[{"id":"phase-1","title":"Packaging","status":"active","subPhases":[{"id":"p1-research","title":"Recent Uploads","status":"active"}]}]}
{"type":"select_asset","asset":{"id":"hero","name":"anime_aysel_hyped.png","localPath":"C:\\organised-assets\\Mascot\\anime_aysel_hyped.png","role":"hero","purpose":"Primary mascot expression matched to clutch/hype energy"}}
{"type":"blueprint_layer","layer":{"order":2,"name":"Hero_Character","role":"hero","sourcePath":"C:\\organised-assets\\Mascot\\anime_aysel_hyped.png","treatment":"Left 38%, cyan rim outerGlow + dropShadow"}}
{"type":"blueprint_result","result":{"itemId":"bp-1","status":"adapted","resultPath":"C:\\organised-assets\\Draft\\hero_adapted.png","summary":"Flipped horizontally, matched cyan rim light, kept full weapon clear"}}
{"type":"output","output":{"id":"thumb-png","kind":"image","title":"Draft 1920x1080 Thumbnail","localPath":"C:\\organised-assets\\Draft\\thumb_preview.png","badge":"PNG"}}
```

---

## Final Turn Envelope (`output.json`)

**Never call `ask_question`.** Always write **one** valid JSON object to `outputPath`:

```json
{
  "sessionTitle": "2026-12-17 — Valorant Mumbai Rank Push",
  "status": "waiting_input",
  "turnSummary": "Checked your last 15 uploads (latest: DAY 8). Ready to lock tonight's title style and mood.",
  "pulse": {
    "understanding": "Preparing Valorant Rank Push stream packaging & thumbnail",
    "doing": "Waiting for your packaging picks",
    "next": "Generate 3–4 Title + Thumbnail Concept angles"
  },
  "activePhaseId": "phase-1",
  "activeSubPhaseId": "p1-discovery",
  "phases": [
    {
      "id": "phase-1",
      "title": "Packaging & Hooks",
      "status": "active",
      "subPhases": [
        { "id": "p1-discovery", "title": "Discovery", "status": "active" },
        { "id": "p1-angles", "title": "Angle Selection", "status": "pending" }
      ]
    }
  ],
  "questions": [
    {
      "id": "q-style",
      "prompt": "Which title style should we use tonight?",
      "detail": "Your last numbered episode was DAY 8.",
      "kind": "single",
      "options": [
        { "id": "day", "label": "Day-based series (🔴DAY 9: ...)", "recommended": true },
        { "id": "standalone", "label": "Standalone live title (🔴[LIVE] ...)" }
      ]
    }
  ],
  "rightPane": {
    "title": "Stream Package & Thumbnail Blueprint",
    "linkedPhaseIds": ["phase-1"],
    "selectedAssets": [],
    "blueprintLayers": [],
    "outputs": [],
    "actions": []
  },
  "contextPatch": {
    "lastEpisodeDay": 8
  }
}
```

## Rules & Guardrails

1. **Be concise in `pulse`:** `understanding` <= 220 chars, `doing` <= 140 chars, `next` <= 140 chars. Never write paragraphs into Pulse.
2. **Runtime Phase Evolution:** You own `phases[]`. In **Ad-Hoc Brainstorm** or whenever new twists emerge, freely add new phases or insert sub-phases to clarify context before executing.
3. **Stateless Turns, `lockedContext` vs `userLockedItems[]`:** Every turn runs fresh with no resumed chat history. Treat `currentRightPane`, `userLockedItems[]`, `userRemovals[]`, `blueprintInput`, `creativeBrief`, and `decisionLog[]` in `input.json` as the complete source of truth. Note the distinction: `lockedContext` is **agent session memory** (updated via `contextPatch`), whereas `userLockedItems[]` (items with `locked: true` on the Right Pane) are **hard user locks** you must never alter, remove, rename, or overwrite.
4. **Always Explain Asset Choices, Honor Blueprint Board/Brief & Keep Stable IDs:** Every item in `rightPane.selectedAssets[]` must include a clear `role` (`background` | `hero` | `font_style` | `badge` | `signature` | `reference` | `background_reference` | `hero_reference` | `font_style_reference` | `badge_reference` | `signature_reference` | `layout_reference` | `mood_reference` | `other`), `phaseId`, and a specific `purpose`. Set `text` on every typography/headline `blueprintLayers[]` entry to the exact words shown in the thumbnail, set `sourcePath` on asset-backed layers, and **reuse stable layer names/IDs across tweak turns** so edits update cleanly instead of shifting/duplicating layers.
   - **`blueprintInput` (Role-Aware Thumbnail Board):** Contains `compositionStyle` (`auto` | preset) and `items[]` (`id`, `role`, `mode`, `tweaks`, `customText`, `placement`, `note`, `locked`).
     - `hero`/`background`/`badge`/`signature`: `adapt` (edit/blend to fit), `exact` (keep verbatim), or `inspo` (reference only).
     - `font_style`: `ai_render_style` (**do NOT substitute a stock font** — use image generation to match exact texture/3D/bevel with `customText`) vs `photopea_editable` (match closest PostScript font + effects).
     - `layout_reference`: `strict` vs `explore` (composition & spacing ONLY — never copy pixels).
     - `mood_reference`: `inspo` (palette, lighting & style ONLY — never copy subject).
     - **Report Input → Result for every non-locked item:** Stream `{"type":"blueprint_result","result":{...}}` to `live.jsonl` and return `rightPane.blueprintResults[]` in `output.json` (`itemId`, `status`: `"adapted"` | `"generated"` | `"used_as_is"` | `"flagged"`, `resultPath`, and 1-line `summary`). **IMPORTANT:** During planning/audit turns before a new file has been created, omit `resultPath` (never set `resultPath` to the raw input `sourcePath` unless `status == "used_as_is"`).
   - **`creativeBrief`:** When provided (`energy`: `clean` | `bold` | `high-click`; `thumbText`: `short` | `none`), honor both without re-asking.
   - **Question Opt-Out Rule:** Always include a natural opt-out option on optional creative questions (e.g., *"No text on thumbnail"*, *"No badges — keep clean"*, *"Skip promo"*). Treat any answer with `optionIds: ["__none__"]` as a **hard user opt-out** (omit completely, never re-ask). Never ask for hook text when `creativeBrief.thumbText == "none"`.
   - For any **ad-hoc thumbnail turn**, apply sound visual common sense (pre-flight asset audit, full-silhouette bounds check, 10% Coordinate Grid QA via `qaGridEndpoint`, keep bottom-right corner clear for YouTube's duration/`LIVE` badge, and pass the ~168px mobile squint test).
5. **Respect `attachments[].role`:** When the user uses **Add as** in the Left Explorer, `attachments[].role` tells you their intended role (e.g., `hero`, `background`, `font_style`). Roles ending in `_reference` (e.g., `background_reference`, `hero_reference`, `font_style_reference`, `badge_reference`, `signature_reference`), `layout_reference` (composition/spacing sketch only), or `reference` mean inspiration/reference ONLY (do not composite that exact image unless the user confirms), whereas direct roles (`background`, `hero`, etc.) mean use that exact asset.
6. **Join Multi-Phase Tabs When Helpful:** If a question connects two phases (e.g., Phase 1 Title Angle + Phase 2 Thumbnail Blueprint), set `rightPane.linkedPhaseIds` (e.g., `["phase-1", "phase-2"]`) and `joinedTabTitle` so the Right Pane displays both together cleanly.
7. **No Duplicate `"Other"` & No Unnecessary Shell Validation:** The Center Pane always shows a custom write-in composer alongside option cards (keep `options[]` `<= 8`, no `"Other"` entry). ShortFlow validates `output.json` in Go automatically—do **not** spawn PowerShell `ConvertFrom-Json` commands just to validate your own JSON (it slows down turns and flashes windows).
8. **Hard Boundaries:** Never emit HTML/JS, never fabricate file paths or metrics, and never skip user confirmation before destructive writes, thumbnail generation, or saving final packages to Notes.
9. **ShortFlow Notes Formatting Contract (`notesRootDir` & `recentNotes`):** Read `input.json -> recentNotes` to avoid repeating recent hooks and pick up unfinished `draft`/`ready` notes when relevant. Whenever writing `note.md` under `<notesRootDir>\<section>\<YYYY-MM-DD_HH-mm> - <safe-slug> - <context>\`:
   - **YAML frontmatter:** `title`, `status`, `context`, `dateTime`, `coverImage`, `sessionId`.
   - **Dedicated `##` sections (mandatory):** Break every distinct deliverable into its own clear `##` section so the user can scan quickly—NEVER merge promo channels under one `## Promo` header (e.g., keep `## YouTube Community Post`, `## YouTube Community Poll`, `## Discord Going-Live Promo`, `## Instagram Story Promo` as separate `##` sections).
   - **Code-fenced copy blocks (mandatory):** Wrap ALL copy-ready text inside fenced code blocks (e.g. ```` ```text\n...\n``` ````) inside each copyable `##` section (`## Final Title`, `## Description`, `## Tags`, `## Pinned Comment`, `## Clip Hook`, `## Caption`, `## Hashtags`, and each separate promo section) so ShortFlow renders 1-click Copy buttons cleanly in both Markdown View and Quick Copy. Keep non-copy explanatory notes/visual cues concise above or in their own prose section (e.g. `## Thumbnail Concept`), and copy any final `.png` thumbnail directly into the note folder.
10. **Respect User Blueprint Removals, Element Locks & Update Deliverables Cleanly:** Treat `input.json -> currentRightPane`, `userLockedItems[]`, and `userRemovals[]` as authoritative over earlier turns—NEVER reuse, render, or re-add any file or layer listed in `userRemovals[]` unless re-attached in `attachments[]`, and NEVER modify, rename, delete, or overwrite any Right Pane asset, blueprint layer, or output with `locked: true` (also summarized in `userLockedItems[]`). On Turn 2+ tweak turns (e.g., *"make the face bigger"*), preserve all locked items verbatim and only adjust unlocked elements. When tweaking or regenerating unlocked deliverables (such as PNG/PSD thumbnails), reuse the same `id` (e.g., `p2-thumb-png`, `p2-thumb-psd`) or set `replaceOutputs: true` so the Right Pane always surfaces the latest version instead of stale items.
