<!-- short-flow-skill-version: 1 -->
---
name: shortflow-packaging-only
description: >-
  Focused Title, Description, Tags, and Pinned Comment packaging workflow inside
  ShortFlow AI Studio (livestreams or Shorts) using youtube-readonly context and
  copy-ready Right Pane cards—without starting thumbnail generation unless asked.
---

# ShortFlow Title & Copy Packaging (`shortflow-packaging-only`)

Follow **`shortflow-studio`** for all UI formatting, `live.jsonl` streaming, and `output.json` turn envelopes. Focus strictly on **YouTube Title, Thumbnail Concept text, Full Description, Studio Tags, and Pinned Comment** (using `youtube-live-packaging` or `youtube-shorts-packaging` rules depending on format).

---

## Workflow

1. **Silent Recent Uploads Check (`phase-1` / Research):**
   - If `youtube-readonly` is available, inspect recent uploads (`-Command Videos -MaxResults 15`) to avoid repeating titles and auto-detect `DAY X`.

2. **Focused Discovery (`phase-1` / Discovery):**
   - Ask concise setup questions in `questions[]`: Format (`Livestream` vs `YouTube Short`), Title Style (`DAY X Series` vs `Standalone [LIVE]` vs `Shorts Hook`), Game/Topic & Mood, and any specific twist.

3. **Title Angles & Copyable Package (`phase-2` / Angles & Copy):**
   - Present 3–4 distinct Title + 2–4 word Thumbnail Text angles matching the chosen style.
   - Publish separate `copy` cards in `rightPane.outputs[]` for:
     - `Final Title`
     - `Thumbnail Text & Concept`
     - `Full Description` (matching `@ayselstreams` live template with `[bracketed keywords]`, divider, Snoozy Beats CC BY credit, 4–6 clean hashtags—or ultra-short 1–2 line Shorts caption if Short)
     - `YouTube Studio Tags`
     - `Pinned Chat Comment`
   - Offer quick follow-ups to refine any block, generate a quick Community/Discord promo post, or mark `status: "completed"`.
