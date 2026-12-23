# ShortFlow (`SHOW`)

A standalone Windows desktop workflow cockpit (**Go + Wails v2 + React + TypeScript + Tailwind CSS**) built for creators working with external editors. It pairs a **Google Drive–backed YouTube Shorts review pipeline** with **2-way local ↔ Drive managers** for **OBS Replay Buffer clips** and **shared editing Assets**, plus **agent-agnostic AI packaging** that learns from your channel over time.

Download the latest signed/checksummed build from [**GitHub Releases**](https://github.com/astric-0/short-flow/releases/latest) (`short-flow.exe` + `short-flow.exe.sha256`).

---

## Key Features

### 1. Shorts Review & Packaging Pipeline (`Drafts` → `ToBeUploaded` → `Uploaded`)
- **Zero-chaos Google Drive Source of Truth:** App manages `state.json`, `feedback.md`, `meta.json`, and `metadata.txt` inside structured folders while editors drop immutable `v1.mp4`, `v2.mp4` cuts (loose root `.mp4` files auto-wrap cleanly).
- **In-app Hook Playback & Feedback:** On-demand local `.mp4` caching streamed through an authenticated `127.0.0.1` HTTP `206 Partial Content` Range server for instant scrubbing, timestamped feedback notes (`+ Add Note at <MM:SS>`), and 1-click **Copy Feedback Message** for WhatsApp/Discord/Slack.
- **Promotion & Reversibility:** Promote winning cuts to `ToBeUploaded/<slug>/<YYYY-MM-DD>_<slug>.mp4` (archiving older drafts), **Send Back to Drafts** anytime, rename Shorts + media files across Drive & local cache atomically, or upload via the multi-target **Upload Modal**.
- **Agent-Agnostic AI & Brand Brain:** Triggers `agy` (default) or any configured CLI/ACP agent using bundled two-layer Skills (`//go:embed`) against cached videos + your YouTube Analytics, with a compact 4-field Channel Profile (auto-fillable via `short-flow-channel-audit`), format presets, title/tag learnings (`learnings.jsonl`), live streaming step logs, and 1-click YouTube Studio copy helpers.

### 2. OBS Replay Buffer Sync (`OBS Clips`)
- **4:00 AM Stream Rollover & `.txt` Safety:** Maps your local OBS clip directory (`C:\obs-clips`) to Google Drive (e.g. `ShortFlow/dump/`), organizes settled videos/notes into `<YYYY-MM-DD>/` folders, keeps live same-day `.txt` time-range files safe from active-writer locks, and previews marker `.txt` files inline.
- **Manual Diff Control:** Shows `Synced`, `Local Only`, `Drive Only`, `Modified`, `Conflict`, and `OBS Writing` badges, atomic 2-way rename with rollback, recoverable Trash / Recycle Bin actions, **Free Up Local Space**, **Trash Drive Copies**, and a unified **`[ 2-Way | Drive Only | Local Only ]`** mode pill with one-step cleanup confirmation.

### 3. Assets Library Sync (`Assets`)
- **Nested Category Mirroring + Quiet `drafts/` Gateway:** Recursively mirrors local nested folders (`SFX/Transitions/Whooshes`, `Avatars`, `Fonts`, etc.) with Google Drive. Teams can drop new files into `drafts/` for review without triggering persistent sidebar noise once pulled/synced.
- **Cascading Modes & Organization:** Propagates `Drive Only` / `Local Only` modes down nested folders with support for **explicit `2-Way` child folder overrides**, **Move to Category** (existing pills or new nested paths), multi-select batch toolbar (`Move`, `Pull`, `Push`, `Trash`), and **Pull Drive** treating Drive as Source of Truth on overwrite confirmation.
- **Universal Asset Preview Drawer:** Inspect local or Drive-only assets inline: images (including `.svg`), video, audio, live `@font-face` font tester, monospace text/LUT (`.cube`/`.json`/`.txt`) reader, PDF viewer, `.zip` archive listing, and direct links for binaries / Google Workspace docs.

### 4. Themes, UX & Built-In Self-Updater
- **4 Themes & Compact Chrome:** Slate Dark, Pure Black OLED, Cosmic Purple, and Warm Light; collapsible icon-only sidebar; seamless frameless title bar with live Background Tasks pill.
- **GitHub Releases Self-Updater:** Startup and on-demand **Check Now** against `astric-0/short-flow` releases, verifying Windows PE headers + `SHA-256` before safely swapping the executable across restarts and refreshing bundled core Skills without overwriting your custom channel profile or learnings.

---

## Optional Dependencies (Clips Studio)

ShortFlow's **Clips Studio** (YouTube VOD Scout + Clip Captions) uses these optional external tools when installed:
- **`yt-dlp`** — Fetches YouTube metadata, auto/manual `.vtt` captions, comments, and downloads selected clip ranges (`winget install yt-dlp.yt-dlp`).
- **`ffmpeg` / `ffprobe`** — Cuts clip audio slices, detects silence/energy windows, and normalizes WAV files for Whisper (`winget install Gyan.FFmpeg`).
- **`whisper.cpp` (optional, saves AI tokens)** — Local offline speech-to-text with timestamps (`tiny.en`, `base.en`, `small.en`, `medium.en`). Install and manage models directly from **Settings → General & Agent → Local Whisper (Clips Studio)**.

---

## First-Time Client Setup (Google Cloud OAuth)

ShortFlow uses each creator's own Google Cloud Desktop OAuth `client_secret.json` (secrets stay strictly local in `%LOCALAPPDATA%\short-flow\oauth\`):
1. Enable **Google Drive API** in Google Cloud Console.
2. Under **OAuth consent screen**, set publishing status to **In production** (personal Gmail) or **Internal** (Google Workspace) so refresh tokens do not expire after 7 days.
3. Create an **OAuth Client ID → Desktop app**, download `client_secret.json`, and import it inside ShortFlow's **Setup & Drive** wizard.

---

## Development & Release Commands

```powershell
# 1. Regenerate Wails TypeScript bindings (when Go App methods change)
wails generate module

# 2. Build React frontend bundle (use npm.cmd in PowerShell)
cd frontend; npm.cmd run build; cd ..

# 3. Run full Go test suite
go test -count=1 ./...

# 4. Build standalone Windows binary (version-tagged)
wails build -trimpath -ldflags "-X main.AppVersion=0.4.0"
```

## Documentation

- Architecture, data contracts, Drive layout, and package internals: [`SPEC.md`](SPEC.md)
- Developer and AI coding agent instructions & invariants: [`AGENTS.md`](AGENTS.md)
