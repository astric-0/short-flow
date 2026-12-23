# AGENTS.md

Instructions for AI coding agents and developers working on **ShortFlow (`SHOW`)**.

## 1. Project Overview

**ShortFlow** is a Windows desktop application (**Go + Wails v2 + React + TypeScript + Tailwind CSS**) combining:
1. **YouTube Shorts Pipeline:** Google Drive single-source-of-truth workflow (`drafts/<editor>/<short>/` → `ToBeUploaded/<slug>/` → `Uploaded/`), on-demand video caching + `127.0.0.1` HTTP `206` Range playback, timestamped `feedback.md`, and agent-agnostic AI packaging (`agy` / CLI / ACP + YouTube Analytics skills).
2. **OBS Replay Buffer 2-Way Sync:** Local ↔ Drive session organizer (`4:00 AM` stream-day rollover, active-writer guard, `.txt` markers preview, recoverable cleanup).
3. **Assets Library 2-Way Sync:** Recursive nested category sync with quiet `drafts/` gateway, cascading modes + explicit `2-Way` child overrides, batch categorization, and Universal Preview.
4. **GitHub Releases Self-Updater:** Verified PE/SHA-256 binary updates cleanly respecting Windows `SingleInstanceLock`.

## 2. Repository Layout

| Path | Purpose |
|---|---|
| `main.go` | Wails v2 frameless window (`1180x760`, min `900x600`), `SingleInstanceLock` (`short-flow-astric-0-single-instance`), `//go:embed all:frontend/dist` (`var assets embed.FS`) |
| `app.go` | `var AppVersion = "0.4.0"` + Wails-bound `App` methods (`GetBootstrapState`, Shorts pipeline, `OBS`, `Assets` using import alias `assetsync`, `CheckForUpdates`, `GetUpdateState`, `ApplySelfUpdate`, window controls) |
| `app_test.go` | End-to-end mocked Drive + temporary filesystem round-trip tests (Pipeline, OBS, Assets) |
| `internal/drive/` | `Client` interface, Google Drive v3 client, loopback PKCE OAuth (`client_secret.json`) |
| `internal/pipeline/` | Shorts folder bootstrap, loose `.mp4` wrapping, promotion to `ToBeUploaded/`, Send Back to Drafts, renaming, resumable uploads, AI orchestration |
| `internal/obs/` | Date-grouped OBS session scan (`4:00 AM` rollover), active writer lock checks, 2-way rename/trash, `FreeUpSyncedLocal`, `TrashSyncedDrive`, flat date pins |
| `internal/assets/` | Recursive Assets scan, `drafts/` inbox, cascading pins + `PinTwoWay` (`"2way"`) child overrides, `MoveItemsToCategory`, `PreparePreview` |
| `internal/sync2way/` | Shared OS/Drive helpers (`IsFileWriteLocked`, `MoveToRecycleBin` / `SHFileOperationW`, `ValidateFilename`, `ValidateCategoryRelPath`, `PinKey`, `DetectMimeType`, `CopyFileAtomic`, `DownloadToDirAtomic`, text previews) |
| `internal/cache/` | Bounded LRU cache (`cache/<short-slug>/` & `cache/assets_preview/`) keyed on `(fileId, modTime, sizeBytes)` |
| `internal/media/` | Loopback `127.0.0.1:0` HTTP `206` Range server (`http.ServeContent`) gated by per-launch session token; MIME fallbacks for images/fonts/audio/PDF |
| `internal/ai/` | Agent-agnostic runner (`stdin` prompt/ACP, `CREATE_NO_WINDOW`, Job Object / `taskkill /T /F /PID`, live NDJSON step events, passive watcher) |
| `internal/store/` | `WriteAtomic` stores: `settings.json`, `agents.json`, `oauth/`, `brand-brain.json`, `presets.json`, `channel-profile.md`, `learnings.jsonl` |
| `internal/updater/` | GitHub Releases `/latest` check (`astric-0/short-flow`), PE `MZ` + `SHA-256` verification, detached PowerShell PID-wait binary swap & relaunch |
| `internal/tasks/` | Thread-safe background task tracker emitting `shortflow:tasks` events (title-bar Activity Pill & cancellation) |
| `internal/logs/` & `internal/window/` | Daily file logger & Win32 helpers (`ShellExecuteW` foreground open, startup error dialogs) |
| `skills/` | `//go:embed` updater-managed `short-flow/SKILL.md` + `short-flow-channel-audit/SKILL.md` and seed-once `channel-profile.md` |
| `frontend/src/` | React views (`DraftsView`, `ToBeUploadedView`, `StagePreviewView`, `OBSSyncView`, `AssetsSyncView`, `OnboardingView`), shared sync widgets (`FolderMappingCard`, `FolderPinPill`, `OBSModals`, `DriveFolderBrowser`), modals (`AssetsModals`, `UploadModal`, `RenameModal`, `SettingsModal`, `UpdateModal`), and Wails API bindings (`api.ts`, `types.ts`, `wailsjs/`) |
| `SPEC.md` | Authoritative technical architecture & persistence specification |

## 3. Build, Bindings, Test, and Release Commands

- **Regenerate Wails Go ↔ TS bindings whenever exported `App` methods or structs change:**
  ```powershell
  wails generate module
  ```
- **Frontend build (use `npm.cmd` in PowerShell; must pass `tsc && vite build` before `wails build`):**
  ```powershell
  cd frontend; npm.cmd run build
  ```
- **Go tests (must pass cleanly offline using mocks & `t.TempDir()`):**
  ```powershell
  go test -count=1 ./...
  ```
- **Release Windows executable (`vX.Y.Z`):**
  ```powershell
  wails build -trimpath -ldflags "-X main.AppVersion=0.4.0"
  ```

## 4. Non-Negotiable Engineering Invariants

1. **Avoid Package Collision in `main`:** `main.go` declares `var assets embed.FS`. Always import `short-flow/internal/assets` under alias `assetsync` in package `main`.
2. **Drive Ownership & Destructive Safety:** Editors own only immutable video versions in Shorts drafts; ShortFlow owns JSON/Markdown state. In OBS/Assets sync, never hard-delete user files — route removals through `sync2way.MoveToRecycleBin` or Drive Trash, enforce `sync2way.IsFileWriteLocked`, and roll back local changes if remote rename/move fails.
3. **Never Store Secrets in Drive:** Keep `client_secret.json` and `token.json` strictly under `%LOCALAPPDATA%\short-flow\oauth\`.
4. **Loopback Media & Safe SVG Previews:** Always stream video/audio/fonts/PDFs through `internal/media` HTTP `127.0.0.1` URLs (never pass media blobs over Wails IPC). Render `.svg` assets exclusively inside `<img src={...} />`, never via `dangerouslySetInnerHTML`.
5. **AI Subprocess Hygiene & Skill Preservation:** Pass prompts over `stdin` with `HideWindow: true` + `CREATE_NO_WINDOW` (`0x08000000`) + process-tree termination. Updates may overwrite bundled `SKILL.md` files only — never overwrite `channel-profile.md`, `brand-brain.json`, `presets.json`, `learnings.jsonl`, `settings.json`, or `oauth/`.
6. **Self-Update Restart Discipline:** Any self-update helper (`apply-update.ps1`) MUST wait for the running PID and Wails `SingleInstanceLock` mutex (`short-flow-astric-0-single-instance`) to exit completely before swapping and relaunching `short-flow.exe`.
7. **Reuse Shared Sync Components (DRY):** Extend `internal/sync2way`, `FolderMappingCard.tsx`, `FolderPinPill.tsx`, and `OBSModals.tsx` rather than duplicating mapping cards, pin pills, file validation, or collision/trash modals between OBS Clips and Assets.
8. **PowerShell Commands:** Always use `npm.cmd` (not `npm`) and `;` instead of `&&` when writing PowerShell examples/commands for Windows.
9. **Clips Studio Pure Dialogue & Cache Exclusion:** Keep spoken dialogue strictly free of emojis (`clips.SanitizeCaptionLines` / `StripEmojisFromDialogue`); store recommended emojis separately in `CaptionLine.Emojis`. Never sync `<project>/cache/` to Google Drive. Optional CLIs: `yt-dlp`, `ffmpeg`, `ffprobe`, and `whisper.cpp` (`whisper-cli.exe` + GGML model in `tools/whisper/`).
