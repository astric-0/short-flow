<!-- short-flow-skill-version: 7 -->
---
name: shortflow-thumbnail-only
description: >-
  Focused YouTube Thumbnail creation workflow inside ShortFlow AI Studio:
  concept, Left Explorer asset picking with composition roles, visual layer
  blueprint with PostScript font specs and source previews, Photopea Layered
  Mix (.psd + .png) or AI Full-Blend generation, and optional save to
  ShortFlow Notes—without running full title/description packaging unless asked.
---

# ShortFlow Thumbnail Studio (`shortflow-thumbnail-only`)

Follow **`shortflow-studio`** for all UI formatting, `live.jsonl` streaming, and `output.json` turn envelopes. Focus strictly on **thumbnail creation**.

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
  - `font_style` + `mode == "ai_render_style"`: **NEVER** fall back silently to a stock Photopea font; generate styled typography matching the exact material/texture/bevel/glow of the reference image with the user's `customText` (or chosen hook) as a clean isolated transparent PNG (`text_styled.png`). Report the generated graphic in `blueprintResults[]`.
  - `font_style` + `mode == "photopea_editable"`: match closest PostScript font + Photopea layer effects.
  - Always report status (`adapted` | `generated` | `used_as_is` | `flagged`), `resultPath` (isolated asset file ONLY, or `""` for in-canvas Photopea edits), and a 1-line `summary` in `live.jsonl` (`blueprint_result`) and `output.json` (`rightPane.blueprintResults[]`) for every non-locked Blueprint item.
- **Upgraded 10% Coordinate Grid QA & Mandatory Auto-Fix Pass:**
  1. Immediately after exporting the draft `.png`, call `GET <input.json -> qaGridEndpoint>?path=<url-encoded-png-path>` to generate `<stem>_qa_grid.png` (fallback: temporary 10% guide layer if endpoint unavailable).
  2. **Open and visually inspect `<stem>_qa_grid.png`** using vision across ALL FIVE failure modes before pausing at the Preview Gate:
     - **Rectangular Box / Hard-Edge Artifacts:** Any visible straight border, drop-shadow frame, or unfeathered cutout seam inside the canvas?
     - **Scale Hierarchy & Center Crowding:** Is one hero clearly dominant on a thirds line, or are subjects/companions cramped together in the center?
     - **Silhouette vs. Background Focal:** Does any weapon, prop, companion, or hair cover the main background subject (e.g., dragon head)?
     - **Text Readability:** Are any letters blocked, sliced in half, or low-contrast?
     - **Safe Zones:** Is the red bottom-right YouTube box (`x>83%, y>86%`) completely clear, and are key elements inside the `5%` inner margin?
  3. **Active Auto-Fix:** If ANY of these fail, fix the offending Photopea layer(s) immediately, re-export `.png` (and Q90 `.jpg` if >2 MB) + `.psd`, remove temporary `*_qa_grid.png`, and log both the detected defect and exact fix in `p2-self-critique` before pausing.
- **Photopea Live Pulse Cadence:** Emit a compact `pulse` event at each major Photopea step (*Canvas setup → Background & grade → Hero & silhouette framing → Typography/badges → 10% Grid QA & auto-fix → Export*).
- **Format & Export Guard:** Default `1920×1080` (`16:9`) for videos/livestreams and `1080×1920` (`9:16`) for Shorts; if exported `.png` exceeds 2 MB, also export a quality-90 `.jpg` for YouTube upload compatibility.

---

## Workflow

1. **Direction & Asset Selection (`phase-1` / Discovery):**
   - Honor `input.json -> blueprintInput` (`strict` vs `explore`, filled slots, `layoutRefPath` for composition only), `input.json -> creativeBrief` (`energy`, `thumbText`), and `input.json -> attachments[]` (direct roles vs `*_reference` / `layout_reference` / `reference`) directly **without re-asking** what the user already specified. Check `input.json -> recentNotes[]` if attaching to an existing `streams` note.
   - Check `<assetsRootDir>\Draft` once per session (`draftChecked`) if pre-existing unreviewed files exist.
   - **Do NOT re-ask Production Mode** if `q-start` (`Photopea Layered Mix` vs `AI Full-Blend`) was already answered in `input.json -> answers[]`. Never ask for thumbnail text if `creativeBrief.thumbText == "none"` or if the user already provided `customText` on a `font_style` Blueprint item.
   - **Missing Elements & Branding Audit:** Even when the user attaches Blueprint items, check what standard thumbnail elements are missing: **top-left `LIVE` pill** (for livestreams), **top-right game badge**, **channel signature bar** (`AYSELSTREAMS` / `bottom_ayselstreams_bar.png`), and **hook text** (note: a game logo plate is NOT a hook). Unless opted out (`__none__` or `thumbText == "none"`), **proactively ask** in `questions[]` which missing branding/text elements to include before building in Photopea. Always include natural opt-outs (*"No text"*, *"No badges"*) and honor `__none__` answers strictly. Only set `blueprintResults[].resultPath` when a newly isolated adapted/generated file exists (`hero_cutout.png`, `bg_clean.jpg`, `text_styled.png`).

2. **Visual Blueprint & Approval (`phase-2` / Blueprint):**
   - Report all chosen/adapted assets through unified `rightPane.blueprintResults[]` (updating existing `itemId`s with isolated `resultPath` + canonical `role`, or adding brand-new AI assets with `origin: "ai"`, `sourcePath`, canonical `role`, and `purpose`) — do **NOT** duplicate entries into `rightPane.selectedAssets[]`.
   - Populate `rightPane.blueprintLayers[]` bottom-to-top with **`text`** (exact headline words written on text layers so ShortFlow renders live font previews with the actual thumbnail text), exact `sourcePath` (so ShortFlow renders layer thumbnails + Open button), and verified Photopea PostScript `fontSpec`.
   - Pause at **Blueprint Approval Gate** before calling `photopea_*` or `image-generator`.

3. **Build, Preview & Export (`phase-2` / Build & Export):**
   - **Important Photopea Rule:** Always attempt `photopea_create_document` / `photopea_*` directly when Photopea Layered Mix is chosen (do not halt just because `photopea_get_document_info` has no open doc yet—`photopea_create_document` opens the bridge and document!).
   - Follow `photopea-cookbook.md` (`(b[0] * 1)` coercion, `photopea_set_layer_style`, no raw `DrSh`/`OrGl` ActionDescriptors, keep document open).
   - Export `.psd` + `1920×1080` `.png` to `<assetsRootDir>\Draft` **without calling `photopea_close_document`**, verify all 4 edges, emit the PNG preview (`id: "p2-thumb-png"`, `kind: "image"`) and PSD (`id: "p2-thumb-psd"`) + actions (`Open PNG`, `Open / Focus Photopea`) to `rightPane`, and stop at the **Preview / Tweak / Save to Notes** gate.
   - **Persistent Canvas Reuse:** ShortFlow keeps one embedded Photopea canvas connected across turns. Always call `photopea_get_document_info` first:
     - If the active document already matches `lockedContext.psdPath` basename, **edit the live canvas in-place** — do NOT call `photopea_open_file` and do NOT re-import assets.
     - If no document is open (fresh app launch / canvas unloaded) and `lockedContext.psdPath` exists on disk, call `photopea_open_file(psdPath)` in **1 step** instead of rebuilding layers from scratch.
     - If a *different* session's document is open, close it without overwriting that file, then open this session's `psdPath` (or run `photopea_create_document` on Turn 1).
     - Strictly respect `userRemovals[]` **and** preserve every Right Pane item with `locked: true` (`userLockedItems[]`) verbatim (e.g., if the user says *"make the face bigger"*, keep locked text, background, and signature layers untouched).
   - If the user wants to attach or save a note under `<notesRootDir>\streams\...`, copy the `.png` into that note folder, set `coverImage` in `note.md`, use dedicated `##` sections (`## Thumbnail Text` in a fenced ```` ```text ```` code block + `## Thumbnail Concept` visual notes), and never touch unrelated notes.
