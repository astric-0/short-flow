# AGENTS.md

Instructions for AI coding agents and developers working on **ShortFlow (`SHOW`)**.

## 1. Project Overview

**ShortFlow** is a Windows desktop workflow manager built with **Go + Wails v2** and **React + TypeScript + Tailwind CSS**. It treats **Google Drive** as the single source of truth for an editor-to-owner YouTube Shorts pipeline (`dump/`, `drafts/<editor>/<short>/`, `ToBeUploaded/<slug>/`, `Uploaded/`), downloads active videos on demand into a local cache served over a loopback `127.0.0.1` HTTP `206` Range server for in-app playback, manages timestamped revision feedback (`feedback.md` + `state.json`), invokes any configured local AI agent (`agy` via ACP/CLI by default, or custom CLIs) with a two-layer Skill to analyze cached `.mp4`s + YouTube Analytics + historical edits, and prepares 1-click Copy buttons for manual YouTube Studio uploads.

## 2. Target Repository Layout (Blueprint)

> Note: Directories below outside `README.md`, `SPEC.md`, `AGENTS.md`, and `.gitignore` represent the planned module layout specified in `SPEC.md` and will be created across issues `SHOW-1` through `SHOW-5`.

| Path | Purpose |
|---|---|
| `main.go` | Wails v2 frameless window configuration (`1180x760`, min `900x600`), `SingleInstanceLock`, asset embedding, startup error dialog |
| `app.go` | Wails-bound backend methods (`GetBootstrapState`, `SaveSettings`, `ListAgents`, `ImportClientSecret`, `SyncDrive`, `SelectVideo`, `RequestChanges`, `ApproveDraft`, `RunAgent`, `CancelTask`, `SaveMetaEdits`, `MarkUploaded`, `CheckForUpdate`, etc.) |
| `internal/tasks/` | Thread-safe background task tracker emitting `shortflow:tasks` events to drive the seamless title-bar Activity Pill & cancellation |
| `internal/drive/` | `DriveClient` interface, Google Drive v3 API client, loopback PKCE OAuth using client-imported `client_secret.json`, folder bootstrap & promotion moves |
| `internal/cache/` | On-demand `.mp4` download manager, cache validity checks (`driveFileId`, `modifiedTime`, `sizeBytes`), LRU eviction |
| `internal/media/` | Local `127.0.0.1:0` HTTP `206 Partial Content` Range server (`http.ServeContent`) gated by per-launch session token |
| `internal/ai/` | Agent-agnostic runner (`ACP`, CLI subprocess via `stdin`, passive `meta.json` watcher), Windows `HideWindow` + `CREATE_NO_WINDOW` + `KILL_ON_JOB_CLOSE` cancellation |
| `internal/store/` | Atomic JSON persistence (`writeAtomic`) for `settings.json`, `agents.json`, `state.json`, `meta.json`, `channel-profile.md`, and `learnings.jsonl` |
| `internal/updater/` | GitHub Releases version check & safe `.exe` + core `SKILL.md` refresh (preserving client files) |
| `internal/logs/` | Daily diagnostic logger (`%LOCALAPPDATA%\short-flow\logs\`) |
| `skills/embed.go` & `skills/short-flow/` | Embedded updatable `SKILL.md` (`//go:embed`) + initial `channel-profile.md` template |
| `frontend/` | React + TypeScript + Vite + Tailwind CSS review cockpit, onboarding wizard, video player with timestamp notes, AI metadata editor & Studio copy helpers |
| `SPEC.md` | Authoritative architectural specification, JSON schemas, and `SHOW-1..SHOW-5` implementation roadmap |

## 3. Build, Test, and Conventions

- **Frontend build (must run before `wails build` whenever `frontend/` changes):**
  ```powershell
  cd frontend
  npm.cmd run build
  ```
- **Go unit tests (must pass without launching WebView or calling live Google APIs):**
  ```powershell
  go test -count=1 -v ./...
  ```
- **Desktop binary (`build/bin/short-flow.exe`):**
  ```powershell
  wails build -s
  ```

## 4. Non-Negotiable Engineering Invariants

1. **Drive Ownership Boundary:** Never assume editors touch `state.json` or `feedback.md`; treat editor `.mp4` files as immutable versions and isolate loose `.mp4` normalization cleanly.
2. **Never Store OAuth Secrets in Drive:** `client_secret.json` and `token.json` stay strictly under local AppData (`%LOCALAPPDATA%\short-flow\oauth\`).
3. **Never Stream Video Over Wails IPC:** Always serve cached `.mp4` files through the `127.0.0.1` HTTP `206` Range server (`http.ServeContent`) with a per-launch random token.
4. **Never Pass Rich Prompts via Windows CLI Flags:** Pipe long prompts/context via `stdin` (or ACP stdio) and enforce `HideWindow: true` + `CREATE_NO_WINDOW` (`0x08000000`) + `taskkill /T /F /PID` process-tree cleanup.
5. **Preserve Client Customizations on Updates:** App/Skill updates may refresh the embedded core `SKILL.md` only—never overwrite `channel-profile.md`, `learnings.jsonl`, `settings.json`, or `oauth/`.
6. **PowerShell `npm.cmd` Rule:** Always run `npm.cmd` (not `npm`) in PowerShell to avoid `.ps1` execution policy blocks.
