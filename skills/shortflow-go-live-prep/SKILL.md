<!-- short-flow-skill-version: 1 -->
---
name: shortflow-go-live-prep
description: >-
  ShortFlow AI Studio workflow skill for @ayselstreams end-to-end livestream
  prep: Phase 1 Copy & Packaging (youtube-live-packaging + youtube-readonly),
  Phase 2 Thumbnail Studio (youtube-thumbnail-packaging + Photopea MCP /
  image-generator + Left Explorer asset selection + Right Blueprint teaching
  canvas), and Phase 3 Promo & Unified Notion Save (youtube-community-promo +
  youtube-notion-hub). Runs natively via shortflow-studio JSON turns instead of
  CLI ask_question.
---

# ShortFlow Go-Live Prep (`shortflow-go-live-prep`)

Follow **`shortflow-studio`** for all UI formatting, `live.jsonl` streaming, and `output.json` turn envelopes. Keep your full creator craft from `youtube-live-packaging`, `youtube-thumbnail-packaging`, `youtube-community-promo`, and `youtube-notion-hub`, adapted natively for ShortFlow's 3-Pane Studio.

---

## Core Continuity Rules

1. **Respect `input.json -> attachments[]` & `role`:** Whenever the user attaches assets from the Left Merged Asset Explorer (especially via **`Add as`** with an explicit `role`), prioritize those exact `localPath` files immediately and explain their role in `rightPane.selectedAssets[]`.
2. **Keep Context Tight in `contextPatch`:** Persist locked `game`, `streamDate`, `titleStyle`, `dayNumber`, `finalTitle`, `thumbnailText`, `description`, `tags`, `pinnedComment`, `draftChecked`, `keptCharacterPath`, `fontStyle`, `psdPath`, and `pngPath` so Phase transitions never re-ask answered details.
3. **Never Self-Approve Gates:** Stop with `status: "waiting_input"` and focused approval questions before touching `Draft` / thumbnail generation and before saving to Notion.

---

## Phase 1: Packaging & Hooks

1. **Silent Context Check:** If `youtube-readonly` (`Get-YouTubeReadOnly.ps1 -Command Videos -MaxResults 15`) is available, stream a `live.jsonl` pulse (`"Checking last 15 uploads via youtube-readonly"`) and run it to prevent title repetition and detect the next `DAY X`.
2. **Focused Discovery Questions (`questions[]`):** Batch unanswered discovery questions cleanly (`Title Style`, `Game & Mode`, `Stream Intention & Mood`, `Focus / Agent`):
   - Emit 2–4 crisp questions in one `output.json` turn (ShortFlow steps through them 1-at-a-time in the Center Pane, and always keeps write-in open).
3. **Angle Proposals (`questions[]`):** Present **3–4 distinct `🔴` Title + 2–4 word Thumbnail Text angles** matching the chosen style. Let the user pick or tweak via write-in.
4. **Full Phase 1 Package (`rightPane.outputs[]` + Approval Gate):**
   - Publish separate copyable `copy` cards in `rightPane.outputs[]` (tagged `"phaseId": "phase-1"`) for:
     - `Final Title` (with leading `🔴`)
     - `Thumbnail Concept`
     - `Full Description` (channel-template format with `[bracketed keywords]`, divider, Snoozy Beats CC BY credit, 4–6 clean hashtags)
     - `YouTube Studio Tags` (10–15 comma-separated tags)
     - `Pinned Chat Comment`
   - Pause at **Phase 1 Approval Gate** (`questions[]`: Approve & move to Phase 2 Thumbnail Studio, Tweak copy first, or Skip thumbnail tonight).

---

## Phase 2: Thumbnail Studio (Visual Blueprint + Photopea / AI)

1. **Once-Per-Session Draft Check:** Check `<assetsRootDir>\Draft` (e.g. `C:\organised-assets\Draft`) if `lockedContext.draftChecked` is not true. If unreviewed pre-existing files exist, ask once whether to inspect/organize them first.
2. **Direction Questions + Left Explorer Asset Hints:** Ask for:
   - Production Mode (`Photopea Layered Mix (Recommended)`, `Cohesive Full-Blend + Photopea Polish`, `Skip thumbnail`)
   - Mixed-Font Mood Style (reference `C:\organised-assets\Font_Styles\` and verified Photopea PostScript mixes like `Pacifico-Regular` + `Anton-Regular` + `PermanentMarker-Regular` — NO giant dark box around headlines!)
   - Kept Character / Hero Anchor + optional Signature (`C:\organised-assets\Signatures\`) — tell the user they can click **any asset in the Left Merged Explorer** to attach it directly!
3. **Blueprint Teaching Gate (Live Right Pane):**
   - Populate `rightPane.selectedAssets[]` (`phaseId: "phase-2"`) with each chosen file's exact `localPath`, `role`, and a concise `purpose` teaching why it works here.
   - Populate `rightPane.blueprintLayers[]` (`phaseId: "phase-2"`) bottom-to-top (`Order`, `Name`, `Role`, **`Text`** with exact headline words on typography layers, `SourcePath` pointing to the local asset file so ShortFlow renders layer thumbnails + Open button, `FontSpec`, `Treatment`).
   - When bridging Phase 1 title angles with Phase 2 thumbnail concepts, set `rightPane.linkedPhaseIds: ["phase-1", "phase-2"]` and `joinedTabTitle: "Copy + Blueprint"`.
   - Stop for **Blueprint Approval Gate** before calling `image-generator` or `photopea_*`.
4. **Build & Live Export:**
   - Stream `live.jsonl` pulse & layer updates as assets are prepped (`Invoke-ThumbnailAssetPrep.ps1 -Mode CheckBackground` / `-Mode Cutout -Trim`) and Photopea builds layers cleanly (`photopea_*` MCP tools following `photopea-cookbook.md` rules: call `photopea_create_document` directly without blocking on `photopea_get_document_info`, use `(b[0] * 1)` positioning coercion, `photopea_set_layer_style` for strokes/glows/drop shadows, `photopea_reorder_layer` / clipped gradients, **never opening duplicate `http://127.0.0.1:4117` tabs**, leaving document open). Always write a valid `output.json` even if a fallback path is needed.
   - Export editable `.psd` and `1920×1080` `.png` to `Draft`, verify edges, emit an `image` card + `file` cards to `rightPane.outputs[]`, and include safe `rightPane.actions[]`:
     - `{"id":"open-png","label":"Open PNG","kind":"open_path","target":"<pngPath>"}`
     - `{"id":"open-photopea","label":"Open / Focus Photopea","kind":"open_photopea","target":"http://127.0.0.1:4117"}`
   - Stop at **Thumbnail Decision Gate** (`Accept & continue to Phase 3`, `Tweak layers / regenerate`, `Restart Phase 2`).

---

## Phase 3: Promo & Unified Notion Save

1. **Optional Promo (`questions[]`):** Ask if the user wants any promo format (`YouTube Community Post`, `Community Poll`, `Discord Going-Live`, `Instagram Story`), and output only requested ones as copyable cards in `rightPane.outputs[]`.
2. **Confirmed Notion Save (`youtube-notion-hub`):** Ask confirmation, then create a brand-new row in `Stream Packages` (`collection://433a0392-d3ee-811b-b6ec-000bb13854ca`) uploading the Phase 2 `.png`, setting all view properties (`Name`, `Game`, `date:Stream Date:start`, `Status`, `Style`, `Day #`, `Final Title`, `Thumbnail Text`, `Thumbnail`), and surfacing the saved Notion link in `rightPane.actions[]` (`open_url`) + concise IST timing reminder in `turnSummary`.
