<!-- short-flow-skill-version: 4 -->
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

1. **Respect `input.json -> attachments[]`, `blueprintInput`, `creativeBrief` & `userLockedItems[]`:** Honor direct asset roles (`hero`, `background`, `font_style`, `badge`, `signature`) vs `*_reference` and `layout_reference` (composition/spacing sketch ONLY, never copy pixels). Honor `creativeBrief` (`energy`, `thumbText`) and `blueprintInput` (`mode: "strict"` vs `"explore"`, filled zone slots) without re-asking answered fields. Strictly preserve any Right Pane item with `locked: true` (`userLockedItems[]`) and never reuse `userRemovals[]`.
2. **Use `recentNotes` + `youtube-readonly` Together:** Check `input.json -> recentNotes[]` (saved in `<notesRootDir>\streams\`) alongside recent YouTube uploads so you never repeat hooks and can continue from existing `draft`/`ready` Notes if requested.
3. **Keep Context Tight in `contextPatch`:** Persist locked `game`, `streamDate`, `titleStyle`, `dayNumber`, `finalTitle`, `thumbnailText`, `thumbnailConcept`, `description`, `tags`, `pinnedComment`, `promoText`, `draftChecked`, `keptCharacterPath`, `fontStyle`, `psdPath`, and `pngPath` so Phase transitions never re-ask answered details.
4. **Never Self-Approve Gates:** Stop with `status: "waiting_input"` and focused approval questions before touching `Draft` / thumbnail generation and before writing the final package to ShortFlow Notes.

---

## Visual Craft & Active 1-Pass Visual Grid QA

- **Asset Pre-Flight Audit (before Blueprint Approval):** Inspect attached/Blueprint assets and proactively ask before compositing if any asset has **watermarks, baked-in text, game HUD clutter, messy/unremoved backgrounds** (on hero/badge/signature), or **aspect-ratio mismatch / low resolution** (never stretch `4:3` or `9:16` into `16:9` — crop, outpaint, or blur-fill instead).
- **Pre-Compose Full-Silhouette Spatial Audit & Anti-Double-Stacking:** Before placing layers in Photopea, inspect Hero & Background images and note the **full silhouette bounds** — explicitly including protruding weapons, staffs, wings, wide arms, and flowing hair (NOT just the face!) vs. background focal subjects (e.g., dragon head, boss, landmark). Plan X/Y coordinates and scale so protruding props do NOT stab into or cover background focal subjects.
  - **Never Double-Stack Layers:** On tweak turns or when modifying an open/reopened `.psd`, call `photopea_get_layers` and **delete or replace** any existing layer of the same role/name (`photopea_delete_layer`) BEFORE calling `photopea_place_image` — never place a new hero, text, or badge layer on top of an older one.
  - **Never Reuse Uncleaned Cutout Sources Behind the Cutout:** If you cut a hero out of image X into a `Hero` layer, do NOT also place uncleaned image X behind it as a midground/ground layer (or clean the hero out of image X first), otherwise two heroes overlap/ghost.
- **Honor Blueprint Modes & `font_style`:**
  - `hero`/`background`/`badge`/`signature`: honor `adapt`, `exact`, or `inspo` + `tweaks[]` + `placement` + `note`.
  - `font_style` + `mode == "ai_render_style"`: **NEVER** fall back silently to a stock Photopea font; generate styled typography matching the exact material/texture/bevel/glow of the reference image with `customText` (or chosen hook). Report in `blueprintResults[]`.
  - `font_style` + `mode == "photopea_editable"`: match closest PostScript font + Photopea layer effects.
  - Emit `blueprint_result` / `rightPane.blueprintResults[]` (`adapted` | `generated` | `used_as_is` | `flagged`, `resultPath`, 1-line `summary`) for every non-locked Blueprint item.
- **Mandatory 10% Coordinate Grid QA + Active Auto-Fix (1 Pass):**
  1. After exporting the draft `.png`, call `GET <input.json -> qaGridEndpoint>?path=<url-encoded-png-path>` to generate `<stem>_qa_grid.png`.
  2. Visually inspect `<stem>_qa_grid.png` for: silhouette vs. background focal collisions, text vs. faces/focal, red bottom-right YouTube box (`x>83%, y>86%`) + `5%` margins, and watermarks/cutout halos.
  3. If ANY collision/defect is found, apply the concrete `%` nudge/scale fix immediately in Photopea, re-export `.png` (+ Q90 `.jpg` if >2 MB) + `.psd`, log flaw + fix in `p2-self-critique`, and remove temporary `*_qa_grid.png` before the Preview Gate.
- **Photopea Live Pulse Cadence:** Emit a compact `pulse` event at each major Photopea step (*Canvas setup → Background & grade → Hero & silhouette framing → Typography/badges → 10% Grid QA & auto-fix → Export*).
- **Opt-Out Compliance:** Never ask for thumbnail text if `creativeBrief.thumbText == "none"` or if `font_style.customText` is set. Always include *"No text"* / *"No badges"* options on optional layers and honor `__none__` strictly.
- **Format & Export Guard:** Default `1920×1080` (`16:9`) for videos/livestreams and `1080×1920` (`9:16`) for Shorts; export Q90 `.jpg` alongside `.png` when `.png` > 2 MB.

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
2. **Direction Questions + Missing Elements Check:** Skip Production Mode or slots already specified in `input.json -> answers[]` / `blueprintInput`. Even when the user attaches Blueprint items, check what standard thumbnail elements are missing (**top-left `LIVE` pill**, **top-right game badge**, **`AYSELSTREAMS` bottom signature bar**, and **hook text** if `thumbText != "none"` and no hook is set). Unless opted out (`__none__`), **proactively ask** which missing branding/text elements to include before building in Photopea. Only set `blueprintResults[].resultPath` when a newly adapted/generated file exists (or `status == "used_as_is"`).
3. **Blueprint Teaching Gate:** Populate `rightPane.selectedAssets[]` (preserving `*_reference` and `layout_reference`) and `rightPane.blueprintLayers[]` (setting `text` on typography layers and `sourcePath` on asset layers). Run the Asset Pre-Flight Audit and stop for approval before calling `image-generator` or `photopea_*`.
4. **Build & Live Export:** When Photopea Layered Mix is chosen, attempt `photopea_create_document` / `photopea_*` directly (do not halt just because `photopea_get_document_info` has no open doc yet). Export editable `.psd` and `1920×1080` `.png` to `Draft`, **never call `photopea_close_document`** before final approval (so tweaks reuse the open canvas / `.psd` via `photopea_open_file` if reconnected), reuse stable output IDs (`p2-thumb-png`, `p2-thumb-psd`) when regenerating unlocked previews, run the Post-Export Visual Self-Critique, emit `open_path` / `open_photopea` actions, and stop at **Thumbnail Decision Gate**. On Turn 2+ tweak turns, preserve every item with `locked: true` (`userLockedItems[]`) verbatim.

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
