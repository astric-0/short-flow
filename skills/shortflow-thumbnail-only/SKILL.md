<!-- short-flow-skill-version: 2 -->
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

Follow **`shortflow-studio`** for all UI formatting, `live.jsonl` streaming, and `output.json` turn envelopes. Focus strictly on **thumbnail creation** using `youtube-thumbnail-packaging` and `photopea-cookbook` craft.

---

## Workflow

1. **Direction & Asset Selection (`phase-1` / Discovery):**
   - Respect `input.json -> attachments[]` (honoring direct role tags `hero`, `background`, `font_style`, `badge`, `signature` vs `*_reference` inspiration tags like `background_reference` or `reference`) and inspect `input.json -> recentNotes[]` if attaching to an existing `streams` note.
   - Check `<assetsRootDir>\Draft` once per session (`draftChecked`) if pre-existing unreviewed files exist.
   - Ask focused setup questions: Production Mode (`Photopea Layered Mix (.psd + .png)` vs `AI Full-Blend (.png)`), Thumbnail Hook Text (2–4 punchy words), Mixed-Font Mood Style (`Anton-Regular` + `PermanentMarker-Regular` / `Pacifico-Regular` / `CinzelRoman-Bold`, never a dark box behind headlines), and Kept Hero/Signature assets.

2. **Visual Blueprint & Approval (`phase-2` / Blueprint):**
   - Populate `rightPane.selectedAssets[]` with exact `localPath`, `role`, and clear `purpose`.
   - Populate `rightPane.blueprintLayers[]` bottom-to-top with **`text`** (exact headline words written on text layers so ShortFlow renders live font previews with the actual thumbnail text), exact `sourcePath` (so ShortFlow renders layer thumbnails + Open button), and verified Photopea PostScript `fontSpec`.
   - Pause at **Blueprint Approval Gate** before calling `photopea_*` or `image-generator`.

3. **Build, Preview & Export (`phase-2` / Build & Export):**
   - **Important Photopea Rule:** Always attempt `photopea_create_document` / `photopea_*` directly when Photopea Layered Mix is chosen (do not halt just because `photopea_get_document_info` has no open doc yet—`photopea_create_document` opens the bridge and document!).
   - Follow `photopea-cookbook.md` (`(b[0] * 1)` coercion, `photopea_set_layer_style`, no raw `DrSh`/`OrGl` ActionDescriptors, keep document open).
   - Export `.psd` + `1920×1080` `.png` to `<assetsRootDir>\Draft` **without calling `photopea_close_document`**, verify all 4 edges, emit the PNG preview (`id: "p2-thumb-png"`, `kind: "image"`) and PSD (`id: "p2-thumb-psd"`) + actions (`Open PNG`, `Open / Focus Photopea`) to `rightPane`, and stop at the **Preview / Tweak / Save to Notes** gate. On tweak turns (`lockedContext.psdPath`), check `photopea_get_document_info` and run `photopea_open_file` on `psdPath` if the canvas isn't loaded yet, respecting `userRemovals[]` strictly.
   - If the user wants to attach or save a note under `<notesRootDir>\streams\...`, copy the `.png` into that note folder, set `coverImage` in `note.md`, use dedicated `##` sections (`## Thumbnail Text` in a fenced ```` ```text ```` code block + `## Thumbnail Concept` visual notes), and never touch unrelated notes.
