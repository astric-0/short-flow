<!-- short-flow-skill-version: 1 -->
---
name: shortflow-thumbnail-only
description: >-
  Focused YouTube Thumbnail creation workflow inside ShortFlow AI Studio:
  concept, Left Explorer asset picking with composition roles, visual layer
  blueprint with PostScript font specs and source previews, Photopea Layered
  Mix (.psd + .png) or AI Full-Blend generation, and preview gate—without
  running title/description packaging or Notion steps unless requested.
---

# ShortFlow Thumbnail Studio (`shortflow-thumbnail-only`)

Follow **`shortflow-studio`** for all UI formatting, `live.jsonl` streaming, and `output.json` turn envelopes. Focus strictly on **thumbnail creation** using `youtube-thumbnail-packaging` and `photopea-cookbook` craft.

---

## Workflow

1. **Direction & Asset Selection (`phase-1` / Discovery):**
   - Respect `input.json -> attachments[]` (especially explicit `role` tags set via **Add as**: `hero`, `background`, `font_style`, `badge`, `signature`, `reference`).
   - Check `<assetsRootDir>\Draft` once per session (`draftChecked`) if pre-existing unreviewed files exist.
   - Ask focused setup questions: Production Mode (`Photopea Layered Mix (.psd + .png)` vs `AI Full-Blend (.png)`), Thumbnail Hook Text (2–4 punchy words), Mixed-Font Mood Style (`Anton-Regular` + `PermanentMarker-Regular` / `Pacifico-Regular` / `CinzelRoman-Bold`, never a dark box behind headlines), and Kept Hero/Signature assets.

2. **Visual Blueprint & Approval (`phase-2` / Blueprint):**
   - Populate `rightPane.selectedAssets[]` with exact `localPath`, `role`, and clear `purpose`.
   - Populate `rightPane.blueprintLayers[]` bottom-to-top with **`text`** (exact headline words written on text layers so ShortFlow renders live font previews with the actual thumbnail text), exact `sourcePath` (so ShortFlow renders layer thumbnails + Open button), and verified Photopea PostScript `fontSpec`.
   - Pause at **Blueprint Approval Gate** before calling `photopea_*` or `image-generator`.

3. **Build, Preview & Export (`phase-2` / Build & Export):**
   - **Important Photopea Rule:** Always attempt `photopea_create_document` / `photopea_*` directly when Photopea Layered Mix is chosen (do not halt just because `photopea_get_document_info` has no open doc yet—`photopea_create_document` opens the bridge and document!).
   - Follow `photopea-cookbook.md` (`(b[0] * 1)` coercion, `photopea_set_layer_style`, no raw `DrSh`/`OrGl` ActionDescriptors, keep document open).
   - Export `.psd` + `1920×1080` `.png` to `<assetsRootDir>\Draft`, verify all 4 edges, emit the PNG preview (`kind: "image"`) and actions (`Open PNG`, `Open / Focus Photopea`) to `rightPane`, and stop at the **Preview / Tweak / Accept** gate.
