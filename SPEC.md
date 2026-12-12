# ShortFlow (`SHOW`) — Architectural Specification & Implementation Blueprint

> This specification captures the complete product, architecture, data contracts, Drive layout, agent-agnostic skill protocol, and phased implementation roadmap for **ShortFlow**, designed so an engineer or AI coding agent can implement it cleanly in **Go + Wails v2 + React + TypeScript + Tailwind CSS**.

---

## 1. Product Goal

**ShortFlow** is a standalone Windows desktop workflow cockpit for content creators and channel owners who delegate video editing to external editors and want a low-friction, token-efficient pipeline from **Google Drive drafts** to **YouTube Shorts**:

- **Zero-chaos single source of truth:** Google Drive holds all canonical media and Short bundle state (`state.json`, `feedback.md`, `meta.json`, `metadata.txt`)—no Notion, no separate cloud database, no dual-truth sync drift.
- **Minimal one-time client setup:** Packaged as a standalone Windows `.exe` (`Go + Wails v2` + WebView2) with guided `client_secret.json` Drive OAuth onboarding and a built-in GitHub Releases self-updater for seamless feature updates.
- **Zero tokens wasted on housekeeping:** Deterministic Go code handles Google Drive sync, loose-file normalization, on-demand video caching, `127.0.0.1` HTTP `206` playback, timestamped revision feedback, folder promotion to `ToBeUploaded/`, and upload tracking.
- **Agent-agnostic creative AI (`agy` first, swappable):** An external file contract (`bundle/` -> `meta.json`) paired with a configurable CLI/ACP runner (defaulting to the client's existing `agy` setup with **YouTube Analytics** access) and a two-layer Skill (`//go:embed` updatable core `SKILL.md` + preserved client `channel-profile.md` & `learnings.jsonl`) that improves over time from historical titles, edits, and analytics.
- **Zero YouTube API audit hassle:** Publishing stays manual inside YouTube Studio with 1-click **Copy Title / Description / Tags** and local file access—no `youtube.upload` scope, no `private`-upload lock, and no compliance audit required.

---

## 2. Prompt / Reference Blueprint

If assigning an implementation slice or recreating from scratch, follow:

> Build **ShortFlow** in **Go + Wails v2 + React + TypeScript + Tailwind CSS** adhering strictly to the Google Drive layout, file-ownership rules, schemas, loopback HTTP Range media streaming, agent-agnostic file/ACP contract, two-layer embedded Skill, UI screens, and self-updater defined in Sections 3–9 of `SPEC.md`. Verify with `npm.cmd run build`, `go test -count=1 ./...`, and `wails build -s`.

---

## 3. Google Drive Source-of-Truth Layout & Ownership Rules

All pipeline state lives under one chosen Drive root folder (default name: `ShortFlow/`, selectable/created during onboarding):

```text
<DriveRoot>/
├── dump/                                 # Drive-only raw footage / clip drop (not managed in app UI)
├── drafts/
│   └── <editor>/                         # Per-editor lane (starts with 1 editor; scales via per-folder Drive sharing)
│       └── <short-slug>/                 # One folder per Short
│           ├── v1.mp4                    # Editor-owned immutable video versions
│           ├── v2.mp4
│           ├── feedback.md               # App-owned human-readable latest + historical revision notes
│           └── state.json                # App-owned canonical draft lifecycle state
├── ToBeUploaded/
│   └── <short-slug>/                     # Promoted winning cut + AI packaging
│       ├── <YYYY-MM-DD>_<short-slug>.mp4 # Winning cut renamed cleanly on approval
│       ├── state.json                    # App-owned packaging/AI/publish status
│       ├── meta.json                     # Agent-generated (and client-edited) structured YouTube metadata
│       └── metadata.txt                  # App-generated human-readable copy of title/desc/tags/pinned comment
├── _archive/
│   └── drafts/
│       └── <editor>/<short-slug>/        # Older rejected cuts (v1, etc.) archived on promotion
└── Uploaded/
    └── <short-slug>/                     # Final archive after user clicks "Mark as Uploaded"
        ├── <YYYY-MM-DD>_<short-slug>.mp4
        ├── state.json                    # Includes publishedAt & optional youtubeUrl
        ├── meta.json
        └── metadata.txt
```

### Strict File-Ownership & Anti-Chaos Rules
1. **Editor writes only video files:** Editors drop `v1.mp4`, `v2.mp4`, etc. inside `drafts/<editor>/<short-slug>/` and never touch `state.json` or `feedback.md`.
2. **Loose `.mp4` auto-wrapping:** If an editor drops a standalone `.mp4` directly inside `drafts/<editor>/` (without creating `<short-slug>/`), ShortFlow detects it during sync and either offers/performs automatic wrapping into `<short-slug>/v1.mp4` or lets the reviewer attach it as the next version (`vN.mp4`) of an existing Short.
3. **App owns JSON & Markdown state:** Only the `.exe` creates/updates `state.json`, `feedback.md`, and `metadata.txt`, preventing concurrent edit conflicts.
4. **Atomic promotion:** Approving version `vK` in `drafts/<editor>/<short-slug>/`:
   - Copies/moves `vK.mp4` into `ToBeUploaded/<short-slug>/<YYYY-MM-DD>_<short-slug>.mp4`.
   - Moves remaining old draft files (`v1..vK-1`, draft `feedback.md`) into `_archive/drafts/<editor>/<short-slug>/` (keeping revision history intact without cluttering `drafts/` or `ToBeUploaded/`).
   - Sets `ToBeUploaded/<short-slug>/state.json` with `stage: "to_be_uploaded"` and `aiStatus: "pending"`.

---

## 4. State Machine & Data Schemas

### Short Lifecycle Stages (`stage` & `aiStatus`)
1. `draft_needs_review` — New `v1` or new `vN` detected in `drafts/<editor>/<short>/`.
2. `draft_changes_requested` — Reviewer submitted timestamped notes; `feedback.md` updated in Drive; waiting for next `v(N+1).mp4`.
3. `to_be_uploaded` with `aiStatus`:
   - `pending` — Promoted to `ToBeUploaded/`, awaiting AI agent run.
   - `running` — Local agent subprocess active (never re-triggered redundantly).
   - `done` — `meta.json` validated and synced to Drive; awaiting human review of AI work.
   - `failed` — Agent exited non-zero or produced invalid JSON; error surfaced with **Retry**.
   - `ready` — Client approved/edited AI metadata (`Copy Title / Desc / Tags` ready for YouTube Studio).
4. `uploaded` — Client marked as uploaded (optionally recording `youtubeUrl`) and bundle moved to `Uploaded/`.

### `state.json` (in Drive bundle + local cache)
```json
{
  "schemaVersion": 1,
  "shortId": "morning-routine-hook",
  "editor": "editor-1",
  "stage": "draft_needs_review",
  "aiStatus": "none",
  "latestVersion": 2,
  "approvedVersion": 0,
  "versions": [
    {
      "version": 1,
      "fileName": "v1.mp4",
      "driveFileId": "1abc...",
      "sizeBytes": 18421000,
      "uploadedAt": "2026-12-12T10:15:00Z"
    },
    {
      "version": 2,
      "fileName": "v2.mp4",
      "driveFileId": "1def...",
      "sizeBytes": 17910000,
      "uploadedAt": "2026-12-12T15:40:00Z"
    }
  ],
  "feedbackRounds": [
    {
      "version": 1,
      "createdAt": "2026-12-12T11:02:00Z",
      "summary": "Tighten the hook pause and brighten captions.",
      "notes": [
        { "timestampSec": 3, "timestampLabel": "0:03", "text": "Cut dead air before first word" },
        { "timestampSec": 14, "timestampLabel": "0:14", "text": "Enlarge subtitle contrast" }
      ]
    }
  ],
  "youtubeUrl": "",
  "publishedAt": "",
  "updatedAt": "2026-12-12T15:40:00Z"
}
```

### `meta.json` (Agent output + Client edits)
```json
{
  "schemaVersion": 1,
  "shortId": "morning-routine-hook",
  "selectedTitleIndex": 0,
  "titles": [
    "Why Most Morning Routines Fail Before 7 AM",
    "Stop Doing This First Thing Every Morning",
    "The 30-Second Habit Shift That Changed My Mornings"
  ],
  "title": "Why Most Morning Routines Fail Before 7 AM",
  "description": "...\n\n#Shorts",
  "tags": ["morning routine", "productivity", "habits", "shorts"],
  "pinnedComment": "Which habit are you fixing first this week?",
  "analyticsRationale": "Compared against top 30-day channel Shorts: curiosity-gap 'Why Most X Fail' titles held higher 3s retention than generic 'Top 5' framing.",
  "agentId": "agy",
  "generatedAt": "2026-12-12T16:05:00Z",
  "clientEdited": false,
  "regenerationFeedback": []
}
```

### Local App Persistence (`%LOCALAPPDATA%\short-flow\`)
All JSON writes use `writeAtomic` (`<file>.tmp` + `os.Rename`). Never store Google OAuth tokens inside Google Drive.
- `settings.json`: Drive root folder ID, cache path, cache max GB, active agent ID, selected model/effort, theme (`dark` | `black` | `purple` | `light`), auto-update preference.
- `oauth/client_secret.json` & `oauth/token.json`: Client-imported Google OAuth Desktop credentials and local refresh token.
- `agents.json`: Configurable local agent presets (`agy`, `claude`, `gemini`, `custom`) using `prof`-style command + ACP/one-shot settings.
- `skill/channel-profile.md`: Client-editable channel voice, niche rules, CTA conventions, and forbidden terms (**never overwritten on update**).
- `skill/learnings.jsonl`: Append-only record of `(aiTitles, chosenOrEditedTitle, regenerationFeedback, analyticsSummary)` feeding future Skill runs (**never overwritten on update**).
- `cache/<short-slug>/`: On-demand downloaded `.mp4` files, `context.json`, `meta.json`, and `state.json`.
- `logs/short-flow-YYYY-MM-DD.log`: Daily diagnostic logs.

---

## 5. Google Drive Connection & Loopback Media Streaming

### Onboarding & Google OAuth (`internal/drive/`)
- Guided 3-step onboarding wizard inside the `.exe`:
  1. **Import `client_secret.json`:** Drag-and-drop or browse for a Desktop App OAuth JSON from the client's Google Cloud Console (with inline reminder: enable **Google Drive API** and set OAuth consent publishing status to **In production** or **Internal** so refresh tokens do not expire after 7 days in *Testing* mode).
  2. **Connect Google Drive:** Loopback OAuth 2.0 (`127.0.0.1:<port>/callback` + PKCE) requesting `https://www.googleapis.com/auth/drive` scope (required instead of `drive.file` so the client's token can see `.mp4` files uploaded by editors).
  3. **Pick or Create Root Folder:** Select an existing Drive folder or create `ShortFlow/` (`dump/`, `drafts/<initial-editor>/`, `ToBeUploaded/`, `Uploaded/`, `_archive/`).

### On-Demand Caching & Playback (`internal/cache/` + `internal/media/`)
- Videos are **not** bulk-downloaded on startup.
- Clicking a Short in `Drafts` or `ToBeUploaded` triggers on-demand download (with live byte progress bar and cancel support) into `cache/<short-slug>/`, keying cache validity on `(driveFileId, modifiedTime, sizeBytes)`.
- Clicking **Run Agent** on an uncached `ToBeUploaded` Short automatically downloads the video into cache before launching the agent.
- **Internal Go HTTP Range Server:** Listens on `127.0.0.1:0` with a per-launch random session token in the URL path (`/media/<token>/<short-slug>/<filename>`), serving local files via `http.ServeContent` so WebView2's `<video>` receives native `Accept-Ranges: bytes` and `206 Partial Content` for instantaneous hook scrubbing.
- **Fallback:** Provide an `"Open in Explorer"` button on the player bar if an editor ever uploads an exotic codec that WebView2 cannot decode natively.
- **Cache Cleanup:** Provide a configurable cache cap (default `10 GB`, LRU cleanup) and auto-purge cached `.mp4` files once a Short is marked `Uploaded` (keeping tiny JSON/text logs).

---

## 6. Agent-Agnostic Runner & Two-Layer Skill (`internal/ai/` + `skills/`)

### File-Based Handoff Contract (Token-Minimal)
When triggering AI on `ToBeUploaded/<short-slug>/`:
1. Go ensures `<YYYY-MM-DD>_<short-slug>.mp4` is cached locally and writes `context.json` in `cache/<short-slug>/` containing:
   - `videoPath`, `shortId`, `editor`, `feedbackRounds` (what needed fixing during editing), optional `regenerationFeedback`, paths to `channel-profile.md` & `learnings.jsonl`, and exact `outputPath` (`meta.json`).
2. **Configurable Execution (`agents.json`):**
   - **Primary (`agy`):** Invokes configured `agy` CLI/ACP runner (reusing `prof`'s `internal/ai/` engine abstraction, Windows `CREATE_NO_WINDOW` (`0x08000000`), `KILL_ON_JOB_CLOSE` Job Object, and `taskkill /T /F /PID` cancellation) with workspace/directory access granted to `cache/<short-slug>/` and `%LOCALAPPDATA%\short-flow\skill\`. Rich prompt payloads go over **`stdin`** (never long Windows CLI args).
   - **Agent-Agnostic Portability:** Any local CLI agent (`claude`, `gemini`, custom script) can be configured in `agents.json` with a command template or ACP config; if a user prefers running their agent inside an existing terminal session, a **Copy Agent Prompt** button + passive folder watcher detects when `meta.json` is written and automatically promotes the card to `aiStatus: "done"`.
3. **Strict Validation:** Go validates `meta.json` (non-empty `titles` or `title`, `description`, `tags` array), generates `metadata.txt`, syncs `meta.json` + `metadata.txt` + `state.json` to Drive `ToBeUploaded/<short-slug>/`, and updates UI status.

### Two-Layer Embedded Skill (`skills/embed.go`)
1. **Core Engine (`skills/short-flow/SKILL.md` — `//go:embed`):**
   - Installed/updated automatically into the client's `~/.gemini/config/skills/short-flow/SKILL.md` (with 1-click install/sync in Settings and version header check).
   - Instructs the agent to:
     1. Inspect the cached `.mp4` natively via `read_file` (visuals, hook, pacing, captions, spoken audio).
     2. Read `context.json`, `channel-profile.md`, and recent entries in `learnings.jsonl` (avoiding repeated mistakes and matching client preferences).
     3. Query the client's available **YouTube Analytics** tools/MCP (if present in their agent environment) for recent top vs. underperforming Shorts on related topics, comparing title styles, lengths, and retention hooks.
     4. Produce **3 distinct alternate titles**, `description`, `tags`, `pinnedComment`, and a concise `analyticsRationale`, writing strict JSON to `meta.json`.
2. **Preserved Client Memory (`channel-profile.md` + `learnings.jsonl`):**
   - Seeded once if missing; **never overwritten** by app or Skill updates.
   - Whenever the client picks an alternate title, edits the AI title/description/tags, or clicks **Regenerate with feedback**, ShortFlow appends a compact delta record to `learnings.jsonl`.

---

## 7. Desktop UI Architecture (`frontend/` + `app.go`)

Clean, uncluttered landscape-first workspace (`1180×760`, min `900×600`, `Frameless: true` with native Windows resize edges/Snap, `SingleInstanceLock`, themeable Slate Dark / Pure Black OLED / Cosmic Purple / Warm Light):

1. **Row 1 — Seamless Hybrid Title Bar (`drag-region`, `42px`):**
   - **Left (`no-drag`):** `ShortFlow` emblem + Drive readiness pill (`Setup needed` / `Connected`).
   - **Center (clickable `Live Activity Pill`, `no-drag` inside `drag-region`):**
     - Surfaces real-time background task status without eating workspace height: `Syncing Drive`, `⬇ Caching <short> (64%)` (whether triggered on-click or by AI pre-cache), or `✦ agy packaging <short>...`.
     - Clicking the pill opens a compact **Background Tasks Popover** listing active and recent tasks (`running` / `done` / `failed` / `canceled`) with per-task **Cancel** / **Jump to Short** controls.
   - **Right (`no-drag`):** `Upload` (modal targeting `dump/`, `drafts/<editor>/` new Short or `vN+1`, `ToBeUploaded/`, `Uploaded/`, or browsing/creating any folder in Google Drive), `Sync Drive`, active Agent status pill (`agy` + `PATH` availability), `Update available` pill (when applicable), Theme cycle, and native `Minimize / Maximize / Close` window controls (while `Setup & Drive` and `Settings` live in the bottom-left sidebar).
2. **Left Navigation Rail (Queue Stages with live counts, collapsible to icon-only `56px` rail via `sidebarCollapsed`):**
   - `Drafts` (filterable by editor / `Needs Review` / `Changes Requested`; shows loose `.mp4` intake banner if any exist)
   - `To Be Uploaded` (grouped/filterable by `Needs AI`, `AI Done — Review`, `Ready to Publish`)
   - `Uploaded` (searchable archive with YT link & date)
3. **Center + Right Split Workspace:**
   - **In `Drafts`:**
     - Left/Center: HTML5 `<video>` player streamed from `127.0.0.1` with Play/Pause, keyboard shortcuts (`Space`, `J/L` or `←/→`), current timestamp display, and **`+ Add Note at <MM:SS>`** button.
     - Right Panel: Version switcher (`v1`, `v2`, ...), latest + previous `feedbackRounds`, structured feedback composer, **`Request Changes`** (writes Drive `feedback.md` + `state.json`, exposes **1-click `Copy Feedback Message`** formatted with timestamps + Drive folder link), and **`Approve vN & Move to ToBeUploaded`**.
   - **In `ToBeUploaded`:**
     - Video preview + **`Run Agent`** / **`Copy Prompt`** trigger (with live spinner & **Stop** button wired to subprocess tree kill).
     - **Review AI Output Panel:** 3 clickable title radio cards (with `100`-char counter), editable Title/Description/Tags/Pinned Comment, collapsible **Analytics Rationale**, **`Regenerate with feedback`** inline prompt, and **`Mark Ready`**.
     - **Publish Helper Bar:** 1-click **`Copy Title`**, **`Copy Description`**, **`Copy Tags`**, **`Copy Pinned Comment`**, **`Open Local File Folder`**, and **`Mark as Uploaded`** (optional YouTube Shorts URL input -> moves Drive bundle to `Uploaded/` and frees local `.mp4` cache).

---

## 8. Packaging, Updates & Testing (`internal/updater/`, `main.go`)

- **Build Pipeline:** `cd frontend && npm.cmd run build` -> `go test -count=1 ./...` -> `wails build -s`.
- **Self-Updater (`internal/updater/`):** Checks public GitHub Releases (`github.com/astric-0/short-flow/releases/latest`), compares semantic versions, lets the client click **Update & Restart** to swap `short-flow.exe` cleanly and refresh the embedded core `SKILL.md` while keeping `channel-profile.md`, `learnings.jsonl`, `settings.json`, and `oauth/` untouched.
- **Testability (`app_test.go` & package tests):**
  - Mock Drive interface (`DriveClient` interface), mock Agent runner, real temporary filesystem + `httptest` Range checks so state machine transitions, loose-file wrapping, `meta.json` validation, `learnings.jsonl` append logic, HTTP `206` seeking, and subprocess cancellation run without needing live Google Drive or WebView2.

---

## 9. Phased Implementation Roadmap (For `SHOW-*` Issues)

1. **`SHOW-1` — Go + Wails + React Scaffold & Local Store:** `go.mod`, `wails.json`, `main.go`, `internal/store/` (`settings`, `agents`, `atomic`), daily logs, React shell + theming.
2. **`SHOW-2` — Google Drive OAuth (`client_secret.json`) & Folder Layout Sync:** Loopback PKCE OAuth, Drive v3 client, Root folder bootstrap (`dump/`, `drafts/<editor>/`, `ToBeUploaded/`, `Uploaded/`, `_archive/`), loose `.mp4` wrapping, `state.json` + `feedback.md` sync.
3. **`SHOW-3` — On-Demand Video Cache & Loopback HTTP `206` Player:** `internal/cache/`, `internal/media/` (`127.0.0.1` Range server), React `<video>` review player + timestamp notes + `Request Changes` (Copy Feedback) + `Approve` promotion.
4. **`SHOW-4` — Agent-Agnostic Runner, Embedded Two-Layer Skill & `ToBeUploaded` Review UI:** `internal/ai/` (ACP/CLI + `stdin` + Job Object + watcher fallback), `skills/short-flow/SKILL.md` (`//go:embed`), `channel-profile.md` + `learnings.jsonl`, `ToBeUploaded` AI review & Studio Copy/Upload flow.
5. **`SHOW-5` — GitHub Releases Self-Updater & Client Polish:** `internal/updater/`, skill version refresh without clobbering `channel-profile.md`, end-to-end release build.
