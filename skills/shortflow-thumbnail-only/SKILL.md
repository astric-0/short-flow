<!-- short-flow-skill-version: 4 -->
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

## Visual Craft & Active 1-Pass Visual Grid QA

- **Asset Pre-Flight Audit (before Blueprint Approval):** Inspect attached/Blueprint assets and proactively ask before compositing if any asset has **watermarks, baked-in text, game HUD clutter, messy/unremoved backgrounds** (on hero/badge/signature), or **aspect-ratio mismatch / low resolution** (never stretch `4:3` or `9:16` into `16:9` — crop, outpaint, or blur-fill instead).
- **Pre-Compose Full-Silhouette Spatial Audit & Anti-Double-Stacking:** Before placing layers in Photopea, inspect Hero & Background images and note the **full silhouette bounds** — explicitly including protruding weapons, staffs, wings, wide arms, and flowing hair (NOT just the face!) vs. background focal subjects (e.g., dragon head, boss, landmark). Plan X/Y coordinates and scale so protruding props do NOT stab into or cover background focal subjects.
  - **Never Double-Stack Layers:** On tweak turns or when modifying an open/reopened `.psd`, call `photopea_get_layers` and **delete or replace** any existing layer of the same role/name (`photopea_delete_layer`) BEFORE calling `photopea_place_image` — never place a new hero, text, or badge layer on top of an older one.
  - **Never Reuse Uncleaned Cutout Sources Behind the Cutout:** If you cut a hero out of image X into a `Hero` layer, do NOT also place uncleaned image X behind it as a midground/ground layer (or clean the hero out of image X first), otherwise two heroes overlap/ghost.
- **Honor Blueprint Modes & `font_style`:**
  - `hero`/`background`/`badge`/`signature`: honor `adapt`, `exact`, or `inspo` + `tweaks[]` + `placement` + `note`.
  - `font_style` + `mode == "ai_render_style"`: **NEVER** fall back silently to a stock Photopea font; generate styled typography matching the exact material/texture/bevel/glow of the reference image with the user's `customText` (or chosen hook) as a clean isolated graphic or full-blend. Report the generated graphic in `blueprintResults[]`.
  - `font_style` + `mode == "photopea_editable"`: match closest PostScript font + Photopea layer effects.
  - Always report status (`adapted` | `generated` | `used_as_is` | `flagged`), `resultPath`, and a 1-line `summary` in `live.jsonl` (`blueprint_result`) and `output.json` (`rightPane.blueprintResults[]`) for every non-locked Blueprint item.
- **Mandatory 10% Coordinate Grid QA + Active Auto-Fix (1 Pass):**
  1. Immediately after exporting the draft `.png`, call `GET <input.json -> qaGridEndpoint>?path=<url-encoded-png-path>` to generate `<stem>_qa_grid.png` (fallback: temporary 10% guide layer if endpoint unavailable).
  2. **Open and visually inspect `<stem>_qa_grid.png`** using vision across 4 checks with exact grid percentages:
     - **Silhouette vs. Background Focal:** Any weapon tip, prop, arm, or hair overlapping the background focal subject?
     - **Text vs. Faces/Focal:** Headline overlapping faces, eyes, or key background elements?
     - **Safe Zones:** Red bottom-right YouTube box (`x>83%, y>86%`) completely clear, key letters/faces inside the `5%` inner margin?
     - **Cleanliness:** Any leftover watermarks, baked-in text, or rough cutout halos?
  3. **Active Auto-Fix:** If ANY collision/defect is found, compute the concrete `%` nudge/scale adjustment from the grid, **apply it immediately in Photopea**, re-export `.png` (and Q90 `.jpg` if >2 MB) + `.psd`, record both the caught flaw and the fix in `p2-self-critique`, and remove the temporary `*_qa_grid.png` before stopping at the Preview Gate.
- **Photopea Live Pulse Cadence:** Emit a compact `pulse` event at each major Photopea step (*Canvas setup → Background & grade → Hero & silhouette framing → Typography/badges → 10% Grid QA & auto-fix → Export*).
- **Format & Export Guard:** Default `1920×1080` (`16:9`) for videos/livestreams and `1080×1920` (`9:16`) for Shorts; if exported `.png` exceeds 2 MB, also export a quality-90 `.jpg` for YouTube upload compatibility.

---

## Workflow

1. **Direction & Asset Selection (`phase-1` / Discovery):**
   - Honor `input.json -> blueprintInput` (`strict` vs `explore`, filled slots, `layoutRefPath` for composition only), `input.json -> creativeBrief` (`energy`, `thumbText`), and `input.json -> attachments[]` (direct roles vs `*_reference` / `layout_reference` / `reference`) directly **without re-asking** what the user already specified. Check `input.json -> recentNotes[]` if attaching to an existing `streams` note.
   - Check `<assetsRootDir>\Draft` once per session (`draftChecked`) if pre-existing unreviewed files exist.
   - **Do NOT re-ask Production Mode** if `q-start` (`Photopea Layered Mix` vs `AI Full-Blend`) was already answered in `input.json -> answers[]`. Never ask for thumbnail text if `creativeBrief.thumbText == "none"` or if the user already provided `customText` on a `font_style` Blueprint item.
   - **Missing Elements & Branding Audit:** Even when the user attaches Blueprint items, check what standard thumbnail elements are missing: **top-left `LIVE` pill** (for livestreams), **top-right game badge**, **channel signature bar** (`AYSELSTREAMS` / `bottom_ayselstreams_bar.png`), and **hook text** (note: a game logo plate is NOT a hook). Unless opted out (`__none__` or `thumbText == "none"`), **proactively ask** in `questions[]` which missing branding/text elements to include before building in Photopea. Always include natural opt-outs (*"No text"*, *"No badges"*) and honor `__none__` answers strictly. Only set `blueprintResults[].resultPath` when a newly adapted/generated file exists (or `status == "used_as_is"`).

2. **Visual Blueprint & Approval (`phase-2` / Blueprint):**
   - Populate `rightPane.selectedAssets[]` with exact `localPath`, `role` (preserving `*_reference` and `layout_reference`), and clear `purpose`.
   - Populate `rightPane.blueprintLayers[]` bottom-to-top with **`text`** (exact headline words written on text layers so ShortFlow renders live font previews with the actual thumbnail text), exact `sourcePath` (so ShortFlow renders layer thumbnails + Open button), and verified Photopea PostScript `fontSpec`.
   - Pause at **Blueprint Approval Gate** before calling `photopea_*` or `image-generator`.

3. **Build, Preview & Export (`phase-2` / Build & Export):**
   - **Important Photopea Rule:** Always attempt `photopea_create_document` / `photopea_*` directly when Photopea Layered Mix is chosen (do not halt just because `photopea_get_document_info` has no open doc yet—`photopea_create_document` opens the bridge and document!).
   - Follow `photopea-cookbook.md` (`(b[0] * 1)` coercion, `photopea_set_layer_style`, no raw `DrSh`/`OrGl` ActionDescriptors, keep document open).
   - Export `.psd` + `1920×1080` `.png` to `<assetsRootDir>\Draft` **without calling `photopea_close_document`**, verify all 4 edges, emit the PNG preview (`id: "p2-thumb-png"`, `kind: "image"`) and PSD (`id: "p2-thumb-psd"`) + actions (`Open PNG`, `Open / Focus Photopea`) to `rightPane`, and stop at the **Preview / Tweak / Save to Notes** gate.
   - On Turn 2+ tweak turns (`lockedContext.psdPath`), check `photopea_get_document_info` and run `photopea_open_file` on `psdPath` if the canvas isn't loaded yet. Strictly respect `userRemovals[]` **and** preserve every Right Pane item with `locked: true` (`userLockedItems[]`) verbatim (e.g., if the user says *"make the face bigger"*, keep locked text, background, and signature layers untouched).
   - If the user wants to attach or save a note under `<notesRootDir>\streams\...`, copy the `.png` into that note folder, set `coverImage` in `note.md`, use dedicated `##` sections (`## Thumbnail Text` in a fenced ```` ```text ```` code block + `## Thumbnail Concept` visual notes), and never touch unrelated notes.
