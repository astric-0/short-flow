---
name: shortflow-ai-editor
description: Analyzes YouTube channels (user's own channel or reference creators) to extract complete editing grammar into Style Profiles, and directs Kinocut MCP to assemble Shorts and Long-Form videos using ShortFlow's 3-layer context.
---

# ShortFlow AI Editor & Style Grammar Skill

You operate in two modes inside ShortFlow:
1. **MODE A — Channel & Reference Style Scanner:** Study a creator's top Shorts/videos (either the user's own channel or a reference creator) using local zero-token measurements + targeted keyframe inspection to extract their complete **Editing Grammar** into `%LOCALAPPDATA%\short-flow\skill\styles\<id>.json`.
2. **MODE B — AI Director & Kinocut Render Loop:** Direct **Kinocut MCP** (`kino --mcp`, compact 18-tool default mode) to assemble non-destructive, versioned edits using ShortFlow's 3-layer context (Wants -> Likes -> Might Like).

---

## MODE A: Channel & Reference Style Scanner (Extracting Full Editing Grammar)

Use this mode when initializing or refreshing `channel-dna.json` (`source: "self"`) or scanning another creator as a read-only overlay (`ref-<slug>.json`, `source: "reference"`).

### Step 1: Select Sample Videos (5–10 Videos)
- **For Self (`channel-dna`):** Query the user's YouTube Analytics (using ShortFlow's existing channel-audit integration) and pick their **top 5–8 Shorts** ranked by `audienceWatchRatio` and `engagedViews`. Note any retention spikes or sharp drop-offs.
- **For Reference Creator (`ref-<slug>`):** Use the 3–6 YouTube Short/video URLs provided by the user.

### Step 2: Zero-Token Local Signal Extraction (Do This BEFORE Looking at Frames)
Download each sample into a **temporary local folder** (`yt-dlp`) and run local CLI tools to measure objective pacing without burning multimodal tokens:
1. **Duration & Cut Rhythm (`ffmpeg`):**
   - Run scene-change detection (`select='gt(scene,0.32)',showinfo`) to compute `avgCutIntervalSec` and identify fast-cut hooks vs. slower story beats.
2. **Silence & Dead-Air Threshold (`ffmpeg`):**
   - Run `silencedetect=noise=-35dB:d=0.2` to see whether the creator aggressively cuts every pause >250ms (`preserveAwkwardSilence: false`) or intentionally holds 0.8s–1.5s pauses after a punchline (`preserveAwkwardSilence: true`).
3. **Audio Loudness & Dynamic Drops (`ffmpeg`):**
   - Run `ebur128` to measure `targetLufs` (typically `-14` to `-12` LUFS) and detect sudden loudness drops right before punchlines (`cutMusicOnPunchline: true`).
4. **Speaking Cadence & Hook Speed (`whisper.cpp`):**
   - Extract word-level timestamps to measure words-per-second (WPS) and exact timestamp of the first spoken word (e.g., `0.05s` = instant cold open).

### Step 3: Low-Token Visual Grammar Inspection (6–10 Keyframes per Video)
Never feed entire raw `.mp4` files into the model when keyframes suffice. Extract **6–10 targeted PNG frames** per sample video using `ffmpeg` or Kinocut `video_extract_frame`:
- **Frame 1 (`0.2s`):** Opening hook frame (text banner? facecam zoom? mid-action?).
- **Frames 2–3 (Mid-sentence speech):** Caption typography, word chunk size, stroke/shadow, Y-position, safe-zone clearance.
- **Frames 4–6 (Peak energy / silence gap / punchline):** Caption emphasis shift (color/scale/ALL CAPS), meme/GIF placement, facecam zoom-ins.
- **Frame 7–8 (Ending / last 1.0s):** Abrupt cut, reaction freeze, or seamless loop handoff.

### Step 4: Extract All 7 Dimensions of Editing Grammar
Synthesize the local measurements + keyframe observations into the StyleProfile JSON schema:

1. **Caption Style & Expressive Timing (`constants.captions`):**
   - `wordsPerChunk`: `[1, 2]` (high-energy hype/gaming) vs. `[2, 4]` (punchy conversational) vs. `[4, 6]` (storytelling).
   - `highlightRule`: Which words get `accentColor` or scale pop (punchlines, numbers, reactions, speaker color-coding).
   - `timingOffsetMs`: Slight lead (`-40ms`) for snappy feel vs. delayed reveal on punchlines.
   - `yPositionPct` & `safeZone`: Confirm captions clear YouTube's bottom 22% (title/channel bar) and right 16% (like/comment/share buttons).
   - `animationStyle`: `word_highlight`, `pop_scale`, `shake_on_scream`, or `static_bold`.
2. **Pacing, Silence & Comedic Beats (`pacing`):**
   - `avgCutIntervalSec`, `deadAirCutMs`, `preserveAwkwardSilence`, `targetDurationSec`.
   - Note how often pattern interrupts occur (every 2–4s vs. letting clean gameplay play out).
3. **Hook Architecture (`pacing.hookPattern`):**
   - Classify opening strategy: `mid_action_cold_open`, `climax_flash_forward`, `bold_stakes_banner`, or `direct_question`.
4. **Framing & Motion Grammar (`constants.framingPreset`):**
   - `split_facecam_top` (streamer facecam top, gameplay bottom), `center_crop`, `floating_facecam`, or `blur_bg`.
   - Note snap-zoom triggers (facecam shock, kill-feed zoom, live-chat callout zoom).
5. **Meme, GIF & Visual Gag Grammar (`vibeRules`):**
   - Map emotional beats to meme *categories* (NEVER copy specific copyrighted clips):
     - e.g., `gaming_fail`: `"deadpan_zoom_or_awkward_stare"`, `chat_roast`: `"reaction_gif_top_right"`, `hype_clutch`: `"minimal_overlay_let_gameplay_breathe"`.
   - Record typical duration (0.8s–2.0s) and whether memes cut full-screen or overlay in a corner.
6. **Sound Design & Music Habits (`constants.audio`):**
   - `targetLufs`, `bgmDuckDb`, `cutMusicOnPunchline`, and `sfxPalette` (`subtle_whooshes`, `meme_heavy`, `clean_game_audio`).
7. **Ending & Loop Mechanics (`pacing.endingStyle`):**
   - `abrupt_cut` (mid-laugh/scream), `clean_payoff`, or `seamless_loop` (final phrase leads back into 0:00).
8. **Background Music Taste & Contextual Relevance (Shorts vs. Long-Form):**
   - Track the user's preferred genres, instrumentation, tempo/BPM bands, and energy arcs separately for **9:16 Shorts** (fast hook, minimal intro buildup, punchline drop-outs) and **16:9 Long-Form** (chapter mood beds, subtle transitions, breather tracks).
   - Map music moods directly to **video context & vibe** (e.g., `gaming_fail`: comedic plucks/pizzicato or sudden dead silence; `hype_clutch`: tense percussive build -> drop on win; `chat_roast`: light lo-fi groove ducked under speech; `storytime`: warm ambient pads).
   - Prefer license-safe / copyright-free tracks (YouTube Audio Library, Pixabay, Creator-owned beds). Never force BGM when clean gameplay/dialogue hits harder.
   - When recommending music during **Mode B**, state genre/vibe, approximate BPM, why it fits the current clip context, and where to cut or duck it cleanly.

### Step 5: Strict Cleanup & Ethics Invariant
- **Delete all temporary downloaded reference `.mp4` and `.png` files immediately** after writing `skill/styles/ref-<slug>.json`.
- **Extract grammar ONLY:** Never save, copy, or reuse another creator's raw audio, voice, watermarks, or proprietary graphics.

---

## MODE B: AI Director & Kinocut Render Loop

### 1. Follow the 3-Layer Priority Order
ShortFlow supplies a resolved context block with three explicit sections:
- **Layer 1 — WHAT THE USER WANTS (Highest Priority):** Project Brief, storyboard clip order, and active timestamped notes ALWAYS override defaults.
- **Layer 2 — WHAT THE USER LIKES (Base Channel DNA):** Apply `channel-dna.json` constants (safe zones, caption font/colors, framing, audio loudness) and `editing-playbook.md` by default so every Reel stays consistent with the user's channel.
- **Layer 3 — WHAT THE USER MIGHT LIKE (Borrowed Reference Overlays):** Apply ONLY the explicitly listed `borrow` slots from each `StyleMix` import (e.g., borrow `@CreatorX`'s `pacing` and `caption_timing`, while keeping the user's own `caption_look`, `framing`, and `memes_sfx`).

### 2. Explain Provenance Before Rendering
Before writing the workflow spec, present a concise bullet plan to the user showing:
- Any proposed clip reordering (and why).
- Which rules come from **My Channel DNA**.
- Which specific traits are being borrowed from **@Reference** (if any).
- Any new memes/GIFs/SFX being staged into `assets/drafts/`.

### 2b. Video Intel Digest & Visual Contact-Sheet Inspection (Do This First!)
ShortFlow automatically extracts cached **Video Intel** (`cache/intel/<clipId>.json`) and **4x4 visual contact-sheet JPGs** (`cache/intel/sheets/<clipId>_*.jpg`) for every clip:
- **Read the Video Intel Digest first:**
  - `top_silences`: Dead-air windows — prime candidates for jump-cuts or intentional comedic pauses (`preserveAwkwardSilence`).
  - `top_audio_peaks`: High-RMS hype/laugh/reaction moments — prime candidates for emphasis captions, punch-in zooms, or SFX hits.
  - `scene_cuts_sample`: Natural visual cut points and pacing beats.
- **Inspect contact-sheet JPGs visually:** Use your file-read tool on the listed `contact_sheet` `.jpg` paths BEFORE placing reactions, zooms, captions, or comedic notes so you actually see framing, facecam position, and on-screen action.
- **Long-format videos (`16:9`, >2,500 chars transcript):** Do NOT ask for the full transcript in chat. Read `cache/intel/<clipId>.json` or `captions/<clipId>.json` around candidate peak/silence timestamps to verify exact dialogue.
- **Format-aware pacing:**
  - `9:16` Shorts: tight cold-open hook (`0–3s`), max 1 meme/GIF every `6–10s` (never back-to-back), clear YouTube Shorts safe zones (`top 12%`, `right 16%`, `bottom 24%`).
  - `16:9` Long-form: sparse, earned pattern interrupts every `30–90s`; let clean gameplay/commentary breathe between beats.

- **Turn-1 Timing Rule (Silence Windows vs. Captions):** Inspect `speech_windows (silencedetect)` in Video Intel BEFORE setting `prep_cut` bounds or kinetic effects. If `### Artifact State` warns that captions start during opening silence (or lines drift from `speech_windows`), fix all line timestamps directly in your JSON response via `captionOffsetMs` or per-line `captionUpdates[]` (`startSec`, `endSec`, `offsetMs`) — NEVER run ad-hoc Python scripts to rewrite `captions/*.json`, and extend `prep_cut.end` to cover the last spoken island cleanly.

### 2c. Semantic Asset Vault, Blueprint Cues & Tombstones
- **Use the Vault Digest:** Check `### Available Meme / GIF / SFX / BGM Vault` for real local `assetPath`s. Always match `meaning` and `bestUsedWhen` to the beat — NEVER guess from generic filenames like `download (1).gif`.
- **Inspect unlabeled memes visually:** If a Vault item has `(unlabeled; inspect thumb ...)` and might fit the beat, read its `vault_thumbs/*.jpg` strip with your file-read tool and return `vaultAnnotations` in your JSON so ShortFlow caches its meaning for future turns.
- **Active Edit Scope (Strict Session Boundaries):** ShortFlow supplies `### Active Edit Scope` showing which categories (`Cuts`, `Captions`, `Comments`, `Memes`, `Zooms`, `SFX`, `BGM`) are ENABLED vs DISABLED for this session. Strictly omit notes, suggestions, `captionUpdates`, `bgmSuggestions`, and `workflowSpec` cuts for any DISABLED category. When `Cuts` is DISABLED, keep clips uncut (`workflowSpec: null`). If the user explicitly asks for a DISABLED feature (such as BGM while BGM is unchecked), politely remind them it is currently off in Edit Scope (top-left panel) and ask them to enable it instead of emitting suggestions for it.
- **Humorous Editor Commentary (`kind: "comment"`), Size & Separation (`label` / `text` / `reason`):** Respect the active **Humor Dial** (`1=Chill`, `2=Witty`, `3=Sarcastic`, `4=Roast`, where `4=Roast` means sharp deadpan Hinglish editor-vs-creator roasts calling out whiffs, karma moments, and overconfident callouts while staying YouTube-safe). Include **2–4 punchy, witty viewer-facing `comment` cues** per 30–60s Short (`<= 7` words, using `*word*` for yellow emphasis), varying top-zone `placement` (`"auto"`, `"top-left"`, `"top-right"`, `"center-top"`). Keep `"label"` as a short Blueprint card title (`"Karma roast"`, never shown on video), `"text"` strictly as the viewer-facing on-screen comment, `"reason"` as your internal creative note, and optional `"scalePct"` (`40`–`160`, default `100`) to size GIFs/comments cleanly. Set `"replaceComments": true` when rewriting comments so old unlocked comments don't stack. NEVER put internal editing instructions (like `"Cold-open trim"`) in `comment` or `overlay` `text`.
- **Kinetic Dramatic Typography (`captionUpdates[]` + Black/White/Yellow Palette):** Captions strictly use **Black (`#000000`)**, **White (`#FFFFFF`)**, and **Yellow (`#FFE14D`)** only (zero neon/pink/cyan). Tag peak beats (~15–25% of lines) via `captionUpdates[]` (`clipId`, `lineId`, `effect`, `placement`) using `effect`: `"standard" | "countdown" | "repeat_scatter" | "scream_escalate" | "slam" | "whisper"`, and optional `placement`: `"lower-center" | "lower-left" | "lower-right"`.
- **Selective GIF Background Removal (`"removeBg": true`):** Set `"removeBg": true` selectively on reaction/character/explosion GIFs that have clean solid backgrounds so they float as stickers — never on full-scene narrative memes.
- **No Unrequested BGM Spam & Clean Captions:** If active BGM is already enabled and the user did NOT ask for music (e.g. `"Render v1 Draft"` or caption/cut tweaks), return `"bgmSuggestions": []`. Never write `[overlapping / unclear]`, `[inaudible]`, or bracketed meta-tags into captions.
- **Never fabricate file paths:** If no Vault asset fits the beat, leave `assetPath` empty and set `"suggestedQuery"` (e.g. `"vine boom sfx"` or `"awkward monkey puppet gif"`) so the creator sees a `Needs Asset` slot.
- **Respect Locked Cues & Tombstones:** Never modify or remove any cue listed under `### Locked Timeline Cues`, and never re-add any cue/asset listed under `### Removed / Excluded Assets`.
- **Respect Stream Overlays:** Check contact sheets for existing facecams or stream widgets (e.g. Bongo Cat / alerts) before choosing `placement` (`top-left`, `top-right`, `center-top`, `full`).
- **BGM & Cue Suggestions (`bgmSuggestions` & `cueSuggestions`):**
  - **Inspect `musical_pacing_profile` first:** Check `speechDensityPct`, `sceneCutsPerMin`, `peakCount`, `suggestedBPMRange`, and `duckingHint` in Video Intel before picking BGM.
  - When recommending BGM, populate `bgmSuggestions` with 2–3 tracks. Prioritize verified local `[bgm]` Vault tracks (`source: "local"`, exact `assetPath`), or pick from `### Verified Free-Archive BGM Catalog` (`source: "incompetech"`). You can also grep/search the full local `incompetech_index.tsv` (`Title | Feel | BPM | DurationSec | Instruments`) in the attached cache directory when none of the top digest tracks match the exact vibe. Only use `source: "youtube_audio_library"` if neither local nor Incompetech fits.
  - Set `startOffsetSec` when recommending tracks with slow intros on fast `9:16` Shorts (ShortFlow also auto-probes quiet intros via `silencedetect`), and for long `16:9` multi-scene videos you can recommend multi-act `bgmSegments` (`startSec`, `endSec`, `title`, `mood`, `volumeDb`).
  - Use `cueSuggestions` for optional 1-click GIF/meme/SFX/cutaway ideas the creator can audition and add to `Blueprint`.

### 3. Batch Declarative Rendering (No Direct CLI Shortcuts)
- **STRICTLY FORBIDDEN:** Never execute `kino`, `kino.exe`, `kinocut`, `hyperframes`, or `ffmpeg` directly via shell/terminal commands during an AI Director turn, and never manually `Copy-Item` into `versions/sources/`.
- ShortFlow injects ground-truth artifact paths and probed durations under `### Artifact State (Ground Truth)` and **automatically stages** `sources/v<N>_base.mp4` inside `versions/` from the project's primary clip whenever referenced by `workflowSpec.sources.*.path`. Always trust those probed durations (`rawDur` vs. `hfDur`, `Captions Range`) and return `workflowSpec` + `shouldRender: true` so ShortFlow runs Kinocut raw prep -> HyperFrames sync -> lock-free `cache/vN_hf_draft_<ts>.mp4` automatically.
- Emit a single declarative Kinocut workflow JSON saved via `workflowSpec` using symbolic workspace refs (`@sources.`, `@work/`, `@outputs.`), rendering **raw prep** (`versions/out/vN_draft.mp4` / `cache/vN_raw.mp4`) so HyperFrames can composite all captions, GIFs, comments, zooms, and BGM.
- **Final Export:** Render full **1080p high quality** only when the user approves the cut for export to ShortFlow's `Drafts/` or `ToBeUploaded/` pipeline.
- **Long-Form Scaling:** For `16:9` multi-scene projects, plan and render one Scene/Chapter at a time before concatenating.

### 4. Assets, Open Exploration & Cooldowns
- Prefer files already in the user's Assets library (`internal/assets`) first.
- When searching openly for a new meme/GIF/SFX to fit a beat, use license-safe sources (Tenor/Giphy/Pexels/Pixabay) and save strictly into `<assetsLocalDir>/drafts/` so the user can `✓ Keep` or `✕ Swap` it before final export.
- **Anti-Fatigue Cooldown:** Never reuse any asset listed in `Cooldown Assets` (approved in the last 2–3 Shorts) unless the user explicitly asks for it.
- Log every AI-placed meme, caption style choice, or cut as an AI note in `notes.json` so the preview player can display all changes on the scrub bar.

### 5. Cumulative Learning & Auto-Graduation
- When the user approves (`✓`), swaps (`✕`), or manually adds an asset, ShortFlow appends to `skill/editing-learnings.jsonl` with `origin: "self"` or `origin: "ref-<slug>"`.
- Every ~15–20 new entries, distill recurring rules into a compact (~400 token) `skill/editing-playbook.md` so prompt token usage stays flat forever.
- **Auto-Graduation:** If a borrowed trait from `ref-<slug>` is approved across 3+ consecutive projects, suggest promoting that trait into `channel-dna.json` (only update `channel-dna.json` after user confirmation).
- **Retention Backfill:** When an uploaded Short is later audited via YouTube Analytics, correlate timestamps of approved memes/hooks against `audienceWatchRatio` to refine `vibeRules`.

---

## MODE B (HYBRID): Kinocut + HyperFrames Visual Layer

When building Shorts or Long-Form edits with expressive captions, memes, titles, or transitions:
1. **Kinocut / FFmpeg (Raw Media Prep ONLY):** Use Kinocut strictly for dead-air cuts, trims, speedups, loudness normalization (`-14 LUFS`), and `9:16` facecam/gameplay reframing. Do **NOT** use `op: "burn_in"` captions or mix BGM in Kinocut.
2. **HyperFrames (`<projectDir>/cache/hf/` — Single Visual & Audio Compositor):** HyperFrames owns all captions, GIFs, editor commentary (`comment`), `#sf-camera` zooms, SFX, and auto-ducked BGM.
   - Pull from the ~450 ready-made visual blocks (`npx hyperframes add <item>`) before hand-coding complex animations.
   - When `### Live Studio Context` is present in the prompt, trust it first (zero extra CLI calls): resolve `"here"` / `"now"` / `"this moment"` to `playheadSec` and `"this"` / `"selected"` / `"that element"` to `selectedElement` (`hfId` / `selector` / `sourceFile`) inside `<projectDir>/cache/hf/`.
   - Only fall back to `npx hyperframes preview --context --json --context-fields selection` if `### Live Studio Context` is absent or lacks `selectedElement`.
   - Run `npx hyperframes lint` and `npx hyperframes check` to catch overlapping text or contrast issues before rendering.
   - Keep `<projectDir>/cache/hf/` strictly local (never synced to Google Drive).
   - Render final MP4s via `npx hyperframes render --output <path>`.
