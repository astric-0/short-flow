<!-- short-flow-skill-version: 7 -->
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

## Visual Craft & Common-Sense Composition (Active 1-Pass Grid QA)

- **Asset Pre-Flight Audit (before Blueprint Approval):** Inspect attached/Blueprint assets and proactively ask before compositing if any asset has **watermarks, baked-in text, game HUD clutter, messy/unremoved backgrounds** (on hero/badge/signature), or **aspect-ratio mismatch / low resolution** (never stretch `4:3` or `9:16` into `16:9` — crop, outpaint, or blur-fill instead).
- **Genuine Isolated Asset Extraction (Before Photopea Compositing):**
  - `hero` (`mode: "adapt"` with background removal/cutout/recolor): save the isolated transparent PNG cutout (e.g., `<Draft>/hero_cutout.png`) and report that file as `blueprintResults[].resultPath`.
  - `background` (`mode: "adapt"` with text/HUD removal, flip, or outpaint): save the cleaned standalone background plate (e.g., `<Draft>/bg_clean.jpg`) and report that file as `resultPath`.
  - `font_style` (`mode: "ai_render_style"`): generate/extract the styled typography on a clean transparent PNG (e.g., `<Draft>/text_styled.png`) and report that file as `resultPath`.
  - **NEVER** pass the final composite thumbnail (`*_1920x1080.png`/`.jpg`, `*_1080x1920.png`/`.jpg`, or `*_qa_grid.png`) as `resultPath`. If placed/adjusted directly inside Photopea with no standalone file written, leave `resultPath: ""` and summarize the Photopea edit in `summary`.
- **Strict Visual Hierarchy & Anti-Crowding Rules:**
  - **One Dominant Primary Hero:** Establish a single focal hero occupying ~`50%–65%` of canvas height, anchored on a rule-of-thirds line (left third OR right third — avoid dumping every character into the dead center).
  - **Secondary / Companion Scale Discipline:** If a hero image or scene includes secondary characters/companions (e.g., pets, wolves, snowmen, teammates), separate and scale them down (`~20%–35%` height, tucked cleanly into lower midground/corner) or frame the primary character decisively larger — never crowd multiple subjects at equal scale in the center fighting each other and the background focal point.
  - **True Depth Separation:** Keep major background focal subjects (dragons, bosses, landmarks) clearly visible in the opposing third with atmospheric haze, subtle darkening vignette, or light depth blur so foreground and background silhouettes read cleanly at mobile size (`168px` wide).
- **Pre-Compose Full-Silhouette Spatial Audit & Anti-Double-Stacking:** Before placing layers in Photopea, inspect Hero & Background images and note the **full silhouette bounds** — explicitly including protruding weapons, staffs, wings, wide arms, and flowing hair (NOT just the face!) vs. background focal subjects (e.g., dragon head, boss, landmark). Plan X/Y coordinates and scale so protruding props do NOT stab into or cover background focal subjects.
  - **Never Double-Stack Layers:** On tweak turns or when modifying an open/reopened `.psd`, call `photopea_get_layers` and **delete or replace** any existing layer of the same role/name (`photopea_delete_layer`) BEFORE calling `photopea_place_image` — never place a new hero, text, or badge layer on top of an older one.
  - **Never Reuse Uncleaned Cutout Sources Behind the Cutout:** If you cut a hero out of image X into a `Hero` layer, do NOT also place uncleaned image X behind it as a midground/ground layer (or clean the hero out of image X first), otherwise two heroes overlap/ghost.
- **Typography Legibility & Anti-Hard-Frame Photopea Rule (CRITICAL):**
  - **Unobstructed Text:** Place headline typography in an open spatial zone (e.g., opposite third from the hero) so every word is 100% readable at a glance. Never let characters, companions, or weapons slice multiple letters in half unless the user explicitly requested a "text behind subject" magazine effect — and even then, keep at least 85% of every letterform clearly readable.
  - **Zero Rectangular Box / Hard-Frame Artifacts:** NEVER apply `dropShadow`, `outerGlow`, or `stroke` layer styles to an opaque/rectangular JPG or solid-black plate (even if using `Screen` / `Lighten` blend mode!) — Photopea draws the drop shadow along the invisible rectangular image border, creating an ugly rectangular box frame across the thumbnail. Always extract true alpha transparency (or knock out the solid black background cleanly into real transparency before applying any layer style), and feather any manual layer masks smoothly so zero straight edges ever show inside the canvas.
- **Honor Blueprint Modes & `font_style`:**
  - `hero`/`background`/`badge`/`signature`: honor `adapt`, `exact`, or `inspo` + `tweaks[]` + `placement` + `note`.
  - `font_style` + `mode == "ai_render_style"`: **NEVER** fall back silently to a stock Photopea font; generate styled typography matching the exact material/texture/bevel/glow of the reference image with `customText` (or chosen hook) as an isolated transparent PNG (`text_styled.png`). Report in `blueprintResults[]`.
  - `font_style` + `mode == "photopea_editable"`: match closest PostScript font + Photopea layer effects.
  - Emit `blueprint_result` / `rightPane.blueprintResults[]` (`adapted` | `generated` | `used_as_is` | `flagged`, `resultPath` for isolated assets ONLY or `""` for in-canvas Photopea edits, 1-line `summary`) for every non-locked Blueprint item.
- **Upgraded 10% Coordinate Grid QA & Mandatory Auto-Fix Pass:**
  1. After exporting the draft `.png`, call `GET <input.json -> qaGridEndpoint>?path=<url-encoded-png-path>` to generate `<stem>_qa_grid.png`.
  2. Visually inspect `<stem>_qa_grid.png` across ALL FIVE failure modes before pausing at the Preview Gate:
     - **Rectangular Box / Hard-Edge Artifacts:** Any visible straight border, drop-shadow frame, or unfeathered cutout seam inside the canvas?
     - **Scale Hierarchy & Center Crowding:** Is one hero clearly dominant on a thirds line, or are subjects/companions cramped together in the center?
     - **Silhouette vs. Background Focal:** Does any weapon, prop, companion, or hair cover the main background subject (e.g., dragon head)?
     - **Text Readability:** Are any letters blocked, sliced in half, or low-contrast?
     - **Safe Zones:** Is the red bottom-right YouTube box (`x>83%, y>86%`) clear and are key elements inside the `5%` inner margin?
  3. If ANY of these fail, fix the offending Photopea layer(s) immediately, re-export `.png` (+ Q90 `.jpg` if >2 MB) + `.psd`, remove temporary `*_qa_grid.png`, and log both the detected defect and exact fix in `p2-self-critique` before pausing.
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
2. **Direction Questions + Missing Elements Check:** Skip Production Mode or slots already specified in `input.json -> answers[]` / `blueprintInput`. Even when the user attaches Blueprint items, check what standard thumbnail elements are missing (**top-left `LIVE` pill**, **top-right game badge**, **`AYSELSTREAMS` bottom signature bar**, and **hook text** if `thumbText != "none"` and no hook is set). Unless opted out (`__none__`), **proactively ask** which missing branding/text elements to include before building in Photopea. Only set `blueprintResults[].resultPath` when a newly isolated adapted/generated file exists (`hero_cutout.png`, `bg_clean.jpg`, `text_styled.png`).
3. **Blueprint Teaching Gate:** Report all chosen/adapted/AI-created assets through unified `rightPane.blueprintResults[]` (updating existing `itemId`s with isolated `resultPath` + canonical `role`, or adding brand-new AI assets with `origin: "ai"`, `sourcePath`, canonical `role`, and `purpose`) — do **NOT** duplicate entries into `rightPane.selectedAssets[]`. Populate `rightPane.blueprintLayers[]` (setting `text` on typography layers and `sourcePath` on asset layers). Run the Asset Pre-Flight Audit and stop for approval before calling `image-generator` or `photopea_*`.
4. **Build & Live Export:** When Photopea Layered Mix is chosen, always call `photopea_get_document_info` first (ShortFlow keeps one embedded Photopea canvas connected across turns): if this session's `lockedContext.psdPath` is already open, **edit the live canvas in-place** without calling `photopea_open_file` or re-importing assets; if no doc is open and `psdPath` exists on disk, call `photopea_open_file(psdPath)` in **1 step**; if a different session's doc is open, close it without overwriting before opening/creating this session's doc. Export editable `.psd` and `1920×1080` `.png` to `Draft`, **never call `photopea_close_document`** before final approval, reuse stable output IDs (`p2-thumb-png`, `p2-thumb-psd`) when regenerating unlocked previews, run the 5-gate 10% Grid QA self-fix pass, emit `open_path` / `open_photopea` actions (which focus ShortFlow's embedded `Photopea` tab), and stop at **Thumbnail Decision Gate**. On Turn 2+ tweak turns, preserve every item with `locked: true` (`userLockedItems[]`) verbatim.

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
