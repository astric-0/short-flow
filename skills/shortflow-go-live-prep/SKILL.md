<!-- short-flow-skill-version: 2 -->
---
name: shortflow-go-live-prep
description: >-
  ShortFlow AI Studio workflow skill for @ayselstreams end-to-end livestream
  prep: Phase 1 Copy & Packaging (youtube-live-packaging + youtube-readonly),
  Phase 2 Thumbnail Studio (youtube-thumbnail-packaging + Photopea MCP /
  image-generator + Left Explorer asset selection + Right Blueprint teaching
  canvas), and Phase 3 Promo & Save to ShortFlow Notes (youtube-community-promo +
  standardized local/Drive Notes export). Runs natively via shortflow-studio
  JSON turns instead of CLI ask_question.
---

# ShortFlow Go-Live Prep (`shortflow-go-live-prep`)

Follow **`shortflow-studio`** for all UI formatting, `live.jsonl` streaming, and `output.json` turn envelopes. Keep your full creator craft from `youtube-live-packaging`, `youtube-thumbnail-packaging`, and `youtube-community-promo`, saving finalized stream packages cleanly into **ShortFlow Notes** (`notesRootDir`) rather than Notion.

---

## Core Continuity Rules

1. **Respect `input.json -> attachments[]` & `role`:** Whenever the user attaches assets from the Left Merged Asset Explorer (especially via **`Add as`** with an explicit `role`), honor exact direct roles (`hero`, `background`, `font_style`, `badge`, `signature`) vs `*_reference` roles (`background_reference` = inspiration only, do not composite directly), and explain every asset's role in `rightPane.selectedAssets[]`.
2. **Use `recentNotes` + `youtube-readonly` Together:** Check `input.json -> recentNotes[]` (saved in `<notesRootDir>\streams\`) alongside recent YouTube uploads so you never repeat hooks and can continue from existing `draft`/`ready` Notes if requested.
3. **Keep Context Tight in `contextPatch`:** Persist locked `game`, `streamDate`, `titleStyle`, `dayNumber`, `finalTitle`, `thumbnailText`, `thumbnailConcept`, `description`, `tags`, `pinnedComment`, `promoText`, `draftChecked`, `keptCharacterPath`, `fontStyle`, `psdPath`, and `pngPath` so Phase transitions never re-ask answered details.
4. **Never Self-Approve Gates:** Stop with `status: "waiting_input"` and focused approval questions before touching `Draft` / thumbnail generation and before writing the final package to ShortFlow Notes.

---

## Phase 1: Packaging & Hooks (`phase-1`)

1. **Silent Context Check:** Inspect `recentNotes[]` and run `youtube-readonly` (`Get-YouTubeReadOnly.ps1 -Command Videos -MaxResults 15`) if available to prevent title repetition and detect the next `DAY X`.
2. **Focused Discovery Questions (`questions[]`):** Batch unanswered discovery questions cleanly (`Title Style`, `Game & Mode`, `Stream Intention & Mood`, `Focus / Agent`) — 2–4 crisp questions in one turn.
3. **Angle Proposals (`questions[]`):** Present **3–4 distinct `🔴` Title + 2–4 word Thumbnail Text angles** matching the chosen style. Let the user pick or tweak via write-in.
4. **Full Phase 1 Package (`rightPane.outputs[]` + Approval Gate):**
   - Publish separate copyable `copy` cards in `rightPane.outputs[]` (`phaseId: "phase-1"`) for: `Final Title`, `Thumbnail Concept`, `Full Description`, `YouTube Studio Tags`, and `Pinned Chat Comment`.
   - Pause at **Phase 1 Approval Gate**.

---

## Phase 2: Thumbnail Studio (Visual Blueprint + Photopea / AI) (`phase-2`)

1. **Once-Per-Session Draft Check:** Check `<assetsRootDir>\Draft` once (`draftChecked`).
2. **Direction Questions + Left Explorer Asset Hints:** Ask Production Mode (`Photopea Layered Mix`, `AI Full-Blend`, `Skip`), Mixed-Font Mood Style (verified PostScript mixes — NO giant dark box behind headlines), and Kept Hero/Signature assets.
3. **Blueprint Teaching Gate:** Populate `rightPane.selectedAssets[]` and `rightPane.blueprintLayers[]` (setting `text` on typography layers and `sourcePath` on asset layers). Stop for approval before calling `image-generator` or `photopea_*`.
4. **Build & Live Export:** Export editable `.psd` and `1920×1080` `.png` to `Draft`, **never call `photopea_close_document`** before final approval (so tweaks reuse the open canvas / `.psd` via `photopea_open_file` if reconnected), reuse stable output IDs (`p2-thumb-png`, `p2-thumb-psd`) when regenerating previews, emit `open_path` / `open_photopea` actions, and stop at **Thumbnail Decision Gate**.

---

## Phase 3: Promo & Save to Notes (`phase-3`)

1. **Optional Promo (`questions[]`, multi-select):** Ask which promo format(s) are needed (`YouTube Community Post`, `Community Poll`, `Discord Going-Live`, `Instagram Story`) and emit **only** requested formats as `copy` cards (`phaseId: "phase-3"`).
2. **Confirmed Save to ShortFlow Notes (`<notesRootDir>\streams\`):**
   - Ask confirmation (`Save as Ready Note`, `Save as Draft Note`, or `Skip saving note`).
   - Create `<notesRootDir>\streams\<YYYY-MM-DD_HH-mm> - <safe-slug> - <game>\`:
     - Copy the exported `.png` thumbnail (if generated) directly into that folder (keep heavy `.psd` in `Draft`).
     - Write `note.md` with YAML frontmatter (`title`, `status`, `context`, `dateTime`, `coverImage`, `sessionId`) using **dedicated `##` sections** and **fenced ```` ```text ```` code blocks for every copyable item**:
       - `## Final Title` (fenced ```` ```text ```` block)
       - `## Thumbnail Concept` (concise visual notes + fenced ```` ```text ```` headline overlay text if applicable)
       - `## Description` (fenced ```` ```text ```` block)
       - `## Tags` (fenced ```` ```text ```` block)
       - `## Pinned Comment` (fenced ```` ```text ```` block)
       - **Separate `##` section per generated promo platform** (never combine promo platforms into one heading): e.g., `## YouTube Community Post`, `## YouTube Community Poll`, `## Discord Going-Live Promo`, `## Instagram Story Promo`, each wrapping its copyable text in its own fenced ```` ```text ```` code block!
   - Surface `{"id":"open-note-dir","label":"Open Note Folder","kind":"open_path","target":"<noteDir>"}` in `rightPane.actions[]`, mark `status: "completed"`, and include a concise IST readiness reminder in `turnSummary`.
