# ShortFlow (`SHOW`) — Architectural Specification (`v0.4.0`)

> Authoritative as-built technical specification for **ShortFlow**, a Windows desktop application built with **Go + Wails v2 + React + TypeScript + Tailwind CSS**.

---

## 1. Product Scope

ShortFlow unifies three creator-and-editor Google Drive workflows inside a single standalone Windows executable (`short-flow.exe`):

1. **YouTube Shorts Pipeline (`internal/pipeline`, `internal/ai`):** Google Drive single-source-of-truth review (`Drafts` → `ToBeUploaded` → `Uploaded`), on-demand caching + `127.0.0.1` HTTP `206` Range playback, timestamped `feedback.md`, and agent-agnostic AI packaging (`meta.json`) backed by a two-layer Skill and YouTube Analytics (`short-flow-channel-audit`).
2. **OBS Replay Buffer 2-Way Sync (`internal/obs`, `internal/sync2way`):** Local ↔ Google Drive session organizer with `4:00 AM` stream-day rollover, active-writer protection, `.txt` time-range preview, recoverable Trash / Recycle Bin, **Free Up Local Space**, **Trash Drive Copies**, and per-folder sync modes.
3. **Assets Library 2-Way Sync (`internal/assets`, `internal/sync2way`, `internal/media`):** Arbitrary nested category tree sync with a quiet `drafts/` team review gateway, cascading folder modes with explicit `2-Way` child overrides, multi-select categorization, explicit Push/Pull controls, and a Universal Preview drawer.
4. **Built-In Self-Updater (`internal/updater`):** GitHub Releases checker & PE/SHA-256 verified atomic binary updater with automatic core Skill refresh across versions.

---

## 2. Google Drive Layout & Ownership Boundaries

### A. Shorts Pipeline Root (`<DriveRoot>/`)
Selectable or created cleanly via the Setup wizard (default: `ShortFlow/`):

```text
<DriveRoot>/
├── dump/                                 # Optional raw clip drop target (also default OBS Quick Pick)
├── drafts/
│   └── <editor>/
│       └── <short-slug>/
│           ├── v1.mp4, v2.mp4            # Editor-owned immutable cut versions
│           ├── feedback.md               # App-owned revision notes
│           └── state.json                # App-owned pipeline state
├── ToBeUploaded/
│   └── <short-slug>/
│       ├── <YYYY-MM-DD>_<short-slug>.mp4 # Winning cut renamed cleanly on approval
│       ├── state.json                    # Stage + aiStatus tracking
│       ├── meta.json                     # Agent-generated & client-edited metadata
│       └── metadata.txt                  # Human-readable title/desc/tags/pinned comment
├── _archive/
│   └── drafts/<editor>/<short-slug>/     # Archived non-winning draft versions + feedback
└── Uploaded/
    └── <short-slug>/                     # Final published archive (youtubeUrl + publishedAt)
```

- **Strict Ownership:** Editors upload only `.mp4` cuts (standalone drops in `drafts/<editor>/` wrap cleanly via `WrapLoose` or attach as `vN+1`). Only ShortFlow creates/updates `state.json`, `feedback.md`, and `metadata.txt`.
- **Stage Lifecycle (`stage` & `aiStatus`):** `draft_needs_review` ↔ `draft_changes_requested` → `to_be_uploaded` (`pending` → `running` → `done` | `failed` → `ready`) → `uploaded`, with reversible **Send Back to Drafts** and **Short/File Renaming**.

### B. OBS Replay Buffer Mapping (Independent Local ↔ Drive Pair)
- Maps user-chosen `obsLocalDir` ↔ `obsDriveFolderId` (Quick Pick: `<DriveRoot>/dump/`).
- Files use `4:00 AM` local rollover so late-night streams group under one `YYYY-MM-DD/` session folder.
- Open root videos settle into date folders when unlocked; today's active `.txt` marker file mirrors safely while OBS continues writing locally.

### C. Assets Library Mapping (Independent Local ↔ Drive Pair)
- Maps user-chosen `assetsLocalDir` ↔ `assetsDriveFolderId` using arbitrary nested folders:
  - `drafts/` acts as the shared team dropbox (synced files inside `drafts/` do **not** increment sidebar alerts; unsynced `Drive Only` drops surface `DraftsNewDriveCount`).
  - Loose files at `<assetsLocalDir>` root surface in **Unsorted Root Drops** for categorization.
  - Ignores hidden dotfiles (`.`), `~$*` Office/Adobe locks, `desktop.ini`, `Thumbs.db`, `*.tmp`, and Drive shortcuts; surfaces native Google Workspace docs (`application/vnd.google-apps.*`) as open-in-browser `google_doc` items.

---

## 3. Local App Persistence (`%LOCALAPPDATA%\short-flow\`)

All JSON/state writes use `store.WriteAtomic` (`*.tmp` + `os.Rename`). OAuth secrets never enter Google Drive.

| Path | Owner / Lifecycle | Contents |
|---|---|---|
| `settings.json` | User settings (`store.Settings`) | Theme (`dark`/`black`/`purple`/`light`), `sidebarCollapsed`, Drive root, cache config, active agent/effort/extra dirs, `obs*` & `assets*` mappings, `autoCheckUpdates` |
| `oauth/client_secret.json`, `token.json` | Google OAuth (`store.OAuthStore`) | Client Desktop OAuth credentials and PKCE refresh token (`drive` scope) |
| `agents.json` | Agent runner presets (`store.AgentStore`) | `agy` (default), `claude`, `gemini`, and custom CLI/ACP entries |
| `obs_sync_ledger.json` | OBS sync (`obs.Manager`) | Synced baselines (`LedgerEntry`) & date-folder `FolderPins` keyed by `PinKey(driveRootID, date)` |
| `assets_sync_ledger.json` | Assets sync (`assets.Manager`) | Synced baselines & nested `FolderPins` (`""`, `"2way"`, `"drive_only"`, `"local_only"`) keyed by `PinKey(driveRootID, normDir)` |
| `skill/SKILL.md` & `skill/channel-audit/SKILL.md` | **Overwritten on app update** (`//go:embed`) | Bundled packaging + channel-audit Skills (auto-refreshed in `~/.gemini/config/skills/` if installed) |
| `skill/brand-brain.json`, `channel-profile.md`, `presets.json`, `learnings.jsonl` | **Preserved across updates** | Compact 4-field Channel DNA, format presets, and append-only edit history |
| `cache/<short-slug>/` & `cache/assets_preview/` | Bounded LRU cache (`cache.Manager`) | Cached `.mp4` cuts, `context.json`, `meta.json`, and remote asset preview files |
| `updates/short-flow.exe.new`, `apply-update.ps1` | Self-updater (`updater.Manager`) | Downloaded candidate binary verified before relaunch + PowerShell PID-wait swap script |
| `logs/short-flow-YYYY-MM-DD.log` | Daily diagnostic logs (`logs.Logger`) | Runtime, sync, AI, and update events |

---

## 4. Shared Sync Core, OBS & Assets Architecture

### Shared Primitive (`internal/sync2way`)
Shared between `internal/obs` and `internal/assets` to eliminate duplicated OS/Drive primitives:
- `IsFileWriteLocked` (`fileops_windows.go` via exclusive Windows `CreateFile` share mode excluding write share) & `MoveToRecycleBin` (`SHFileOperationW` `FO_DELETE` + `FOF_ALLOWUNDO`, fallback trash on non-Windows).
- `ValidateFilename`, `ValidateCategoryRelPath`, `PinKey`, `NextAvailablePath`, `NextAvailableNameBoth`, `DetectMimeType`, `CopyFileAtomic`, `DownloadToDirAtomic` (with byte-count abort guard), `ReadLocalTextPreview`, `ReadRemoteTextPreview`, `ParseDriveTimeUnix`, `FormatBytesShort`.

### Unified Folder Pinning & Cascade (`FolderPinPill`)
- Both OBS Clips and Assets use a shared **`FolderPinPill`** (`[ 2-Way | Drive Only | Local Only ]`):
  - **`Drive Only` (`drive_only`):** Collapses folder, suppresses `OutOfSyncCount` / sidebar alerts, enables `Free Up Local` (and optionally recycles synced local files in one confirmation step), hides `Trash Drive`.
  - **`Local Only` (`local_only`):** Collapses folder, suppresses alerts, sets `CanUpload = false`, excludes from global `Free Up Local`, optionally trashes Drive copies in one confirmation step, and hides `Free Local`.
  - **Assets Nested Inheritance & Explicit `2-Way` Override (`PinTwoWay = "2way"`):** `resolveCascadingPin` walks child→parent segments (`effectivePin`, `inheritedFrom`). Setting a child under a pinned ancestor back to `2-Way` persists `PinTwoWay` to isolate that child subtree without clearing the parent pin; redundant `PinTwoWay` entries prune automatically when the ancestor returns to `2-Way`. `drafts/` and root `.` cannot be pinned single-sided.

### Universal Asset Preview & Loopback Server (`internal/assets/preview.go` + `internal/media`)
- `internal/media/Server` listens on `127.0.0.1:0`, serves registered local files over `/media/<token>/<key>/<filename>` with native HTTP `206` `http.ServeContent`, and includes MIME fallbacks for `.svg`, `.webp`, fonts (`.ttf`, `.otf`, `.woff2`), audio (`.mp3`, `.wav`, `.ogg`), and `.pdf`.
- `PreparePreview` resolves local files directly or downloads Drive-only assets into bounded `cache/assets_preview`:
  - Renders `image` (`.svg` safely inside `<img />` only), `video` (`<video>`), `audio` (`<audio>`), `font` (dynamic `@font-face` live tester), `text` (`<=64 KB` UTF-8), `pdf` (`<iframe>`), `zip` (Go `archive/zip` TOC list), and `google_doc` / `binary` with **Open in Default App** & **Open in Drive**.

---

## 5. Agent-Agnostic AI & Two-Layer Skill (`internal/ai/` + `skills/`)

- **Subprocess Safety:** Rich prompts flow over **`stdin`** (never long Windows CLI args) with `HideWindow: true`, `CREATE_NO_WINDOW` (`0x08000000`), Job Object `KILL_ON_JOB_CLOSE`, and `taskkill /T /F /PID` cancellation; supports live NDJSON activity streaming (`shortflow:agent-activity`) and passive `meta.json` detection.
- **Two Embedded Skills (`skills/embed.go`):**
  - `skills/short-flow/SKILL.md`: inspects cached `.mp4` natively, reads `context.json`, `channel-profile.md`, `presets.json`, and recent `learnings.jsonl`, optionally queries YouTube Analytics, and outputs 3 title options, description, tags, pinned comment, and rationale into `meta.json`.
  - `skills/short-flow-channel-audit/SKILL.md`: audits YouTube Analytics to populate the 4 structured `BrandProfile` fields inside Settings.

---

## 6. Self-Updater (`internal/updater/`)

- Queries `GET https://api.github.com/repos/astric-0/short-flow/releases/latest` (treating `404` when no releases exist gracefully).
- Compares semver cleanly (`0.4.0 > 0.3.0-dev`), locates `short-flow.exe` + optional `short-flow.exe.sha256`.
- **`DownloadAndApply`:** Streams download with tracked progress (`tasks.KindUpdate`), checks exact byte length, verifies Windows `MZ` PE header + `SHA-256` digest, writes `updates/apply-update.ps1`, launches it detached (`CREATE_NO_WINDOW | DETACHED_PROCESS`), and calls `runtime.Quit`.
- `apply-update.ps1` waits until the exiting PID releases `SingleInstanceLock` (`UniqueId: "short-flow-astric-0-single-instance"`), moves `short-flow.exe` → `short-flow.exe.prev` (`Move-Item -Force`), moves `short-flow.exe.new` → `short-flow.exe` with rollback on failure, and relaunches `short-flow.exe`.

---

## 7. Frontend Architecture (`frontend/src/`)

- **Shell:** `TitleBar.tsx` (status badge, clickable live Background Tasks popover, Upload modal trigger, Drive Sync, Agent pill, Update pill, Theme cycle, frameless window controls), collapsible `Sidebar.tsx` (`OBS Clips`, `Assets`, `Drafts`, `To Be Uploaded`, `Uploaded`, `Setup & Drive`, `Settings`), and `ErrorBoundary.tsx`.
- **Shared Sync UI:** `FolderMappingCard.tsx`, `FolderPinPill.tsx`, `DriveFolderBrowser.tsx`, `OBSModals.tsx` (`OBSRenameModal`, `OBSTrashModal` single + batch, `OBSConflictModal`, `OBSConfirmPromptModal`, `OBSMigrationModal`).
- **Feature Views & Modals:** `DraftsView.tsx`, `ToBeUploadedView.tsx`, `StagePreviewView.tsx`, `OBSSyncView.tsx`, `AssetsSyncView.tsx`, `AssetsModals.tsx`, `UploadModal.tsx`, `RenameModal.tsx`, `SettingsModal.tsx`, `OnboardingView.tsx`, `UpdateModal.tsx`.

---

## 8. Clips Studio & Optional Local Whisper (`internal/clips/`)

- **Self-contained project folders (`<ClipsLocalDir>/<YYYY-MM-DD> - <slug>/`):**
  - `session.json`: videos queue, clips, storyboard order, speaker aliases, comment verification verdicts, `headConversationId`, `chatLog[]`, and `pendingEvents[]`.
  - `videos/`: downloaded MP4 clips + optional `.srt` sidecars.
  - `captions/`: human-readable pure-dialogue Markdown (`01_<slug>.md`) with frontmatter, pure-text code block, and separate `Time | Speaker | Dialogue | Emojis` table (emojis are strictly excluded from dialogue text and `.srt`).
  - `cache/`: **local only** (excluded from Drive sync on both push and pull).
- **Optional dependencies:** `yt-dlp`, `ffmpeg`, `ffprobe` on `PATH`, and `whisper.cpp` (`whisper-cli.exe` + GGML `.bin` model managed in `baseDir/tools/whisper/` via Settings).

---

## 9. Build & Test Verification

- **Mocked Offline Testability (`go test -count=1 ./...`):** Covers `app_test.go` plus all unit/integration packages (`ai`, `assets`, `cache`, `media`, `obs`, `pipeline`, `store`, `sync2way`, `tasks`, `updater`) using `httptest` / mock `drive.Client` / `t.TempDir()`.
- **Release Pipeline:**
  1. `wails generate module` (whenever `App` methods or structs change)
  2. `cd frontend; npm.cmd run build` (`tsc && vite build`)
  3. `go test -count=1 ./...`
  4. `wails build -trimpath -ldflags "-X main.AppVersion=<semver>"` -> `build/bin/short-flow.exe` + `.sha256` sidecar uploaded to GitHub Releases.
