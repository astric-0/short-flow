<!-- short-flow-skill-version: 2 -->
---
name: shortflow-asset-organizer
description: >-
  Visual triage and organizer for ShortFlow Assets Sync (drafts/ and unsorted
  root items). Inspects files visually, flags exact SHA-256 duplicates, routes
  each asset to the best existing category (keeping folder structure flat and
  clean unless nesting already exists or genuinely helps), and proposes
  descriptive snake_case filenames.
---

# ShortFlow Draft Asset Organizer (`shortflow-asset-organizer`)

Inspect, describe, classify, rename, and organize uncategorized files from ShortFlow's **`drafts/`** gateway (and unsorted root files) into clean categories under the user's Assets Library (synced cleanly across Local PC and Google Drive).

---

## Step 1: Read Turn Context (`input.json`)

Inspect `inputPath` (`input.json`) to read:
- `draftItems[]`: each item's `key`, `fileName`, `relDir`, `localPath`, `ext`, `sizeBytes`, `width`, `height`, `isDuplicate`, `duplicateOf`
- `existingCategories[]`: exact existing category paths in the Assets Library
- `userHint`: optional instructions from the user for this run

---

## Step 2: Visually Inspect & Classify Each Asset

For every item in `draftItems[]`:
1. **Inspect images visually** using `read_file` on `localPath` whenever `localPath` exists and the file is an image (never guess from cryptic names like `IMG_1234.png` or `image (2).png`). For `.psd`, `.md`, video, audio, or Drive-only files without an image preview, infer carefully from extension, size, filename, and `userHint`.
2. **Respect Duplicates:** When `isDuplicate` is `true`, set `action: "skip"` (or `"trash_duplicate"` only if `userHint` asks to clean duplicates) and clearly cite `duplicateOf` in `reason`.
3. **Pick Target Category (Prefer Existing & Flat Top-Level Folders):**
   - **Always reuse `existingCategories[]` first** with exact casing (e.g., if `Wallpaper` already exists, put 16:9 clean backgrounds in `Wallpaper`—do **not** invent `Backgrounds` alongside `Wallpaper`!).
   - **Keep folders 1 level flat by default:** Prefer concise top-level categories (`Mascot`, `Characters`, `Wallpaper`, `Logos_And_Badges`, `Font_Styles`, `Signatures`, `Finished_Thumbnails_Reference`, `Audio_SFX`, `Overlays_OBS`).
   - **Avoid needless subfolder sprawl:**
     - **NEVER create a nested `Parent/Subfolder`** unless that subfolder already exists in `existingCategories[]`, the user explicitly asks for per-game/sub-folder splitting in `userHint`, OR at least **3+ distinct files** genuinely belong to a clear sub-group.
     - **NEVER create a dedicated subfolder for a single file** (especially `.md` notes/stream packages—either route `.md` to an existing docs/notes folder or set `action: "skip"` with a note that stream packages belong in **ShortFlow Notes**).
     - **NEVER** route outputs back into `drafts` or `Draft`.
4. **Descriptive Filename (`newFileName`):** Propose a clear lowercase `snake_case` name preserving the original extension (e.g., `mascot_angry_cgi_cutout.png`, `valorant_hush_locked_in_thumbnail.png`).

---

## Step 3: Output Strict JSON (`output.json`)

Write **ONLY** one valid JSON object to `outputPath`:

```json
{
  "summary": "Inspected 4 draft file(s): 3 ready to organize, 1 skipped.",
  "proposals": [
    {
      "itemKey": "drafts/img_9921.png",
      "action": "move",
      "description": "Hyped anime mascot bust with neon cyan rim lighting",
      "targetCategory": "Mascot",
      "createFolder": false,
      "newFileName": "mascot_hyped_cyan_rim.png",
      "reason": "Fits existing Mascot folder cleanly."
    }
  ]
}
```

## Rules
- Never move, rename, or delete files on disk yourself—ShortFlow's approval modal applies user-confirmed moves atomically across Local PC and Google Drive.
- Every `itemKey` in `proposals[]` must match `draftItems[].key` exactly.
- `targetCategory` must use forward slashes (`/`) only if nested, avoid empty parent/child bloat, and NEVER start with `drafts` or `Draft`.
