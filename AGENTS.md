# AGENTS.md

Authoritative engineering guide for AI coding agents and developers working on **ShortFlow (`SHOW`)**.  
Reflects the architecture, conventions, boundaries, UI design language, and hard-won lessons through **`v0.12.0` (`SHOW-13`)**.

---

## 1. Project Overview

**ShortFlow** is a Windows desktop application (**Go + Wails v2 + React 19 + TypeScript + Tailwind CSS v4**) built around a local-first, Drive-synced creator studio:

1. **YouTube Shorts Pipeline:** Google Drive single-source-of-truth workflow (`drafts/<editor>/<short>/` → `ToBeUploaded/<slug>/` → `Uploaded/`), on-demand video caching, `127.0.0.1` HTTP `206` Range playback, timestamped `feedback.md`, and agent-agnostic AI packaging.
2. **OBS Replay Buffer 2-Way Sync:** Local ↔ Drive session organizer (`4:00 AM` stream-day rollover, active-writer guard, `.txt` markers preview, recoverable cleanup).
3. **Assets Library 2-Way Sync:** Recursive nested category sync with quiet `drafts/` gateway, cascading modes + explicit `2-Way` child overrides, batch categorization, and Universal Preview.
4. **Clips Studio:** `yt-dlp` / `ffmpeg` / `ffprobe` / `whisper.cpp` local clip extraction, emoji-free spoken dialogue captions (`CaptionLine.Emojis` separated), downloads tab, and AI scout turns.
5. **AI Studio (3-Pane):** Runtime protocol (`shortflow-studio`) with live AI Pulse (`understands` / `doing` / `next`), asset explorer, blueprint canvas, and dedicated workflow skills (`go-live-prep`, `packaging-only`, `thumbnail-only`).
6. **AI Editor v1 → v2 (Kinocut 2.4.0 + HyperFrames Studio + Video Understanding & Blueprint):**
   - Modular 3-pane + collapsible bottom Storyboard editor with dual-profile (`landscape`/`portrait`) resizable handles, aspect ratio presets (`16:9`, `9:16`, `4:3`, `3:4`, `1:1`, Custom), **Edit Scope** category toggles (`Cuts`, `Captions`, `Comments`, `Memes`, `Zooms`, `SFX`, `BGM`), and 4-level Humor Dial (`4=Roast`).
   - Video understanding & **Blueprint Board** (`EditorBlueprintBoard.tsx`, `blueprint.go`): automated FFmpeg audio peaks/silence + contact sheets (`intel.go`), `Vault` meme/GIF matching + transparent cutout caching (`vault.go`, `gif_cutout.go`), non-overlapping comment lanes (`comment_layout.go`), Incompetech BGM catalog + envelope mixing (`bgm_*.go`), and disabled-by-scope Blueprint state.
   - Speech-synced captions (`internal/clips/`): `ai_only` (`AI Audio (Hinglish)`) default with runtime CPU/RAM capacity scaling (`hwcap*.go`), vocal-conditioned Whisper + Silero VAD (`-vt 0.30`, `-mc 64`, `-pp`, `#4046` token-rebase guard), adaptive silence alignment (`align.go`), surgical unclear repair (`captions_triage.go`), 1-click line audition, `Continue from MM:SS` resume, and collapsible CC Search & Replace.
   - Declarative **Kinocut 2.4.0** rendering (`versions/v<N>.workflow.json`) and **HyperFrames Studio** (`@hyperframes/studio` + `@hyperframes/studio-server` proxy + `export.go` presets).
   - Zero-token **hybrid two-way sync** between JSON project state (`project.json`, `captions/*.json`, `notes.json`, `bgm.json`) and HyperFrames (`cache/hf/index.html`).
7. **Notes, Skills Sync & Skill Studio:** Local/Drive creator notes, cross-agent skill pack maintenance, and in-app skill authoring.
8. **GitHub Releases Self-Updater:** Verified PE `MZ` + `SHA-256` binary updates respecting Windows `SingleInstanceLock`.

---

## 2. Repository Layout

### Root Go Entry & Wails Bindings
| File | Purpose |
|---|---|
| `main.go` | Wails v2 frameless window (`1180x760`, min `900x600`), `SingleInstanceLock` (`short-flow-astric-0-single-instance`), `//go:embed all:frontend/dist` (`var assets embed.FS`), `AssetServer.Handler: app.studioProxyHandler()` |
| `app.go` | `var AppVersion = "0.12.0"` (bumped per release), core `App` struct, lifecycle (`startup`/`shutdown`), bootstrap, Shorts pipeline, OBS, Assets (`assetsync` alias), updater, window controls |
| `app_clips.go` | Clips Studio bindings (scout, download, transcribe, Whisper install, local clips) |
| `app_editor.go` | AI Editor bindings (`Editor*Project*`, `EditorRenderVersion`, `EditorSendBriefTurn`, `Editor*HyperFrames*`, `EditorSyncHyperFrames`, `EditorPullHyperFrames`, BGM, notes, styles, Kinocut status) |
| `app_notes.go` | Notes bindings |
| `app_skills.go` | Skills Sync bindings |
| `app_skillstudio.go` | Skill Studio authoring bindings |
| `app_studio.go` | AI Studio 3-pane session bindings |
| `app_test.go`, `app_editor_test.go` | End-to-end offline tests using mocks & `t.TempDir()` |

### Backend Packages (`internal/`)
| Package | Responsibility |
|---|---|
| `internal/ai/` | Agent-agnostic CLI/ACP runner (`stdin` prompt, `CREATE_NO_WINDOW`, process-tree kill, live NDJSON step events, passive watcher) |
| `internal/assets/` | Recursive Assets scan, `drafts/` inbox, cascading pins + `PinTwoWay` (`"2way"`), `MoveItemsToCategory`, `PreparePreview` |
| `internal/cache/` | Bounded LRU cache (`cache/<short-slug>/` & `cache/assets_preview/`) keyed on `(fileId, modTime, sizeBytes)` |
| `internal/clips/` | `yt-dlp` auth/downloads, `ffmpeg`/`ffprobe`, `whisper.cpp` + Silero VAD installer & vocal prep, pure-dialogue captions (`captions_gen.go`, `captions_triage.go`, `align.go`), runtime CPU/RAM capacity scaling (`hwcap*.go`), downloads tab, and AI scout turns |
| `internal/drive/` | `Client` interface, Google Drive v3 client, loopback PKCE OAuth (`client_secret.json`) |
| `internal/editor/` | Modular AI Editor backend: `types.go`, `service.go`, `drafts.go`, `index.go`, `state_files.go`, `styles.go`, `kinocut.go`, `hyperframes.go`, `intel.go`, `blueprint.go`, `vault.go`, `gif_cutout.go`, `comment_layout.go`, `bgm_catalog.go`, `bgm_envelope.go`, `bgm_history.go`, `export.go`, `hidecmd_*.go` |
| `internal/logs/` | Daily file logger |
| `internal/media/` | Loopback `127.0.0.1:0` HTTP `206` Range server (`http.ServeContent`), per-launch token, MIME fallbacks (`RegisterSafe("editor", key, outPath)`) |
| `internal/notes/` | Local/Drive creator notes cards, sections, copy blocks, images |
| `internal/obs/` | Date-grouped OBS session scan (`4:00 AM` rollover), active writer lock checks, 2-way rename/trash, `FreeUpSyncedLocal`, `TrashSyncedDrive` |
| `internal/pipeline/` | Shorts folder bootstrap, loose `.mp4` wrapping, promotion to `ToBeUploaded/`, Send Back to Drafts, renaming, resumable uploads, AI orchestration |
| `internal/skillstudio/` | Skill authoring drafts, conversations, recommendations, session findings |
| `internal/skillsync/` | Cross-agent skill scanning, conflict checks, install plans, exports |
| `internal/store/` | `WriteAtomic` stores: `settings.json`, `agents.json`, `oauth/`, `brand-brain.json`, `presets.json`, `channel-profile.md`, `learnings.jsonl` |
| `internal/studio/` | 3-pane AI Studio runtime state, phases, questions, checkpoints, local browser, attachments, and `PhotopeaManager` (`photopea.go`) |
| `internal/sync2way/` | Shared OS/Drive helpers (`IsFileWriteLocked`, `MoveToRecycleBin` / `SHFileOperationW`, `ValidateFilename`, `ValidateCategoryRelPath`, `PinKey`, `DetectMimeType`, atomic copy/download) |
| `internal/tasks/` | Thread-safe background task tracker emitting `shortflow:tasks` events |
| `internal/updater/` | GitHub Releases `/latest` check (`astric-0/short-flow`), PE `MZ` + `SHA-256` verification, detached PowerShell PID-wait swap & relaunch |
| `internal/window/` | Win32 helpers (`ShellExecuteW` foreground open, startup error dialogs) |

### Sidecar, Skills & Frontend
| Path | Purpose |
|---|---|
| `studio-server/server.mjs` | Local Node.js (`@hono/node-server` + `hono` + `@hyperframes/studio-server` + `@hyperframes/core/compiler`) sidecar serving embedded `<StudioApp />` API routes, `/api/runtime.js`, bare `GET /api/projects/:id/files`, and `studio-http.log` diagnostics. **Loaded from disk at runtime** (JS-only changes require restarting the app, not recompiling Go). |
| `studio-server/photopea.mjs`, `photopea-shim.mjs` | Persistent Photopea HTTP/WebSocket + StreamableHTTP `/mcp` daemon (`photopea.mjs`) and `agy` stdio-to-HTTP shim (`photopea-shim.mjs`). **Loaded from disk at runtime.** |
| `skills/` | `embed.go` (`//go:embed`) bundles updater-managed `SKILL.md` files for `short-flow`, `short-flow-channel-audit`, `short-flow-skill-maintainer`, `short-flow-asset-organizer`, `shortflow-studio`, `shortflow-go-live-prep`, `shortflow-packaging-only`, `shortflow-thumbnail-only`, and `shortflow-ai-editor`, plus seed-once `short-flow/channel-profile.md`. |
| `frontend/src/` | React 19 + TypeScript + Tailwind v4 UI: `api.ts`, `types.ts`, `style.css`, `hooks/useVideoScrubKeys.ts`, `wailsjs/` (generated by `wails generate module`), and modular `components/` (including `StudioPhotopeaHost.tsx`, `studioRoles.ts`, and `components/editor/{EditorAssetSwapModal,EditorBlueprintBoard,EditorExportModal,EditorMediaBin,EditorModals,EditorPreviewPane,EditorPulse,EditorRightPane,EditorStoryboard,EditorTopBar,helpers,useAudioAudition,useEditorLayout}`) |
| `SPEC.md` | Authoritative technical architecture & persistence specification |

---

## 3. Build, Bindings, Test & Release Commands

Always use **Windows PowerShell 5.1 syntax**: use **`npm.cmd`** (not `npm`) and **`;`** (not `&&`).

- **Regenerate Wails Go ↔ TS bindings** (required after any exported `App` method/struct signature change):
  ```powershell
  wails generate module
  ```
- **Frontend type-check & build** (must pass before `wails build`):
  ```powershell
  Set-Location C:\Code\short-flow\frontend; npm.cmd run build
  ```
- **Run Go test suite** (must pass offline using mocks & `t.TempDir()`):
  ```powershell
  Set-Location C:\Code\short-flow; go test -count=1 ./...
  ```
- **Build production Windows executable** (bump `AppVersion` in `app.go` and match `-ldflags`):
  ```powershell
  Set-Location C:\Code\short-flow; wails build -s -trimpath -ldflags "-X main.AppVersion=0.12.0"
  ```
- **Install/update `studio-server` dependencies** (if `studio-server/package.json` changes):
  ```powershell
  Set-Location C:\Code\short-flow\studio-server; npm.cmd install
  ```
- **Release checklist:**
  1. Ensure tests, frontend build, and Wails build all pass.
  2. Write `build\bin\short-flow.exe.sha256` (lowercase hex SHA-256 + two spaces + `short-flow.exe`).
  3. Commit, push `main`, create annotated tag `vX.Y.Z`, push tag.
  4. Publish GitHub Release with `short-flow.exe` and `short-flow.exe.sha256` (`gh release create ...`).

---

## 4. Architecture & Data Boundaries

### Process & Transport Boundaries
- **Wails IPC:** Strictly for small JSON RPC metadata, state updates, and commands (`Editor*`, `Studio*`, `Clips*`, etc.). **Never** stream video/audio/image blobs over Wails IPC.
- **Loopback Media Server (`internal/media`):** Streams all draft `.mp4`, source clips, audio, fonts, and PDFs via `127.0.0.1:0` HTTP `206` Range requests (`a.media.RegisterSafe("editor", key, outPath)`).
- **Wails `AssetServer.Handler` Proxy (`/api/*`):** `StudioManager.ProxyHandler()` reverse-proxies `/api/*` same-origin from `http://wails.localhost` to the active local `@hyperframes/studio-server` Node sidecar (`127.0.0.1:<ephemeral-port>`).
  - **Why not `<iframe>` to `hyperframes preview`?** `hyperframes preview` enforces `SameSite=Strict`, `CSP: frame-ancestors 'self'`, and `X-Frame-Options: SAMEORIGIN`, which blocks cross-site embedding inside `http://wails.localhost`. Never try to strip or bypass those security headers — use the embedded `@hyperframes/studio` + `/api/*` proxy architecture.

### Local Persistence vs Google Drive Sync
- **Never store secrets in Drive:** `client_secret.json` and `token.json` live strictly under `%LOCALAPPDATA%\short-flow\oauth\`.
- **Never sync cache directories to Drive:**
  - `<ShortsProject>/cache/`
  - `<ClipsProject>/cache/`
  - `<EditorProject>/cache/` (including `cache/hf/`, `cache/hf/media/`, `cache/v*_draft.mp4`, `cache/ai_turns/`)
- **Updater-managed vs User-owned files:**
  - App updates **may** overwrite bundled `SKILL.md` files under `%LOCALAPPDATA%\short-flow\skill\`.
  - App updates **must never** overwrite user-owned state:
    - `channel-profile.md`, `brand-brain.json`, `presets.json`, `learnings.jsonl`, `settings.json`, `oauth/`
    - `%LOCALAPPDATA%\short-flow\skill\styles\` (`channel-dna.json`, `ref-*.json`)
    - `%LOCALAPPDATA%\short-flow\skill\editing-learnings.jsonl`
    - `%LOCALAPPDATA%\short-flow\skill\editing-playbook.md`

### AI Editor 3-Layer Context Model
- **Layer 1 (Wants):** Project brief, vibe, format/aspect ratio, user timeline notes.
- **Layer 2 (Likes):** `channel-dna.json` (always the mutable base layer) + `editing-learnings.jsonl`.
- **Layer 3 (Might Like):** Read-only reference creator profiles (`ref-*.json`) mixed selectively via `project.StyleMix.Imports` borrowed slots.

---

## 5. Non-Negotiable Engineering Invariants (Do's & Don'ts)

### Do
- **Alias `internal/assets` as `assetsync`** in package `main` (`main.go` declares `var assets embed.FS`).
- **Use atomic writes** (`WriteAtomic` / write `.tmp` then `os.Rename`) for JSON, Markdown, and workflow specs.
- **Use Windows hide-window helpers** (`applyHideWindow(cmd)` in `internal/editor/hidecmd_*.go`, `CREATE_NO_WINDOW` / `0x08000000` in `internal/ai`) for every background CLI subprocess.
- **Route destructive file removals safely** through `sync2way.MoveToRecycleBin` (Windows Recycle Bin) or Drive Trash; check `sync2way.IsFileWriteLocked` before mutating local files; roll back local moves if the remote Drive op fails.
- **Reuse shared components (DRY):** Extend `internal/sync2way`, `FolderMappingCard.tsx`, `FolderPinPill.tsx`, and `OBSModals.tsx` rather than duplicating sync UI/logic.
- **Keep spoken dialogue emoji-free** in Clips Studio (`clips.SanitizeCaptionLines` / `StripEmojisFromDialogue`); keep emojis in `CaptionLine.Emojis`.
- **Validate AI-generated JSON before overwriting files** (e.g., `validateWorkflowSpecJSON` in `app_editor.go`).
- **Keep AI Director prompts token-efficient:** trim chat history window, use compact single-line schema examples, and never ask the LLM to write HTML/CSS that Go can generate deterministically.

### Don't
- **Never** hard-delete user files in sync workflows or run destructive shell commands against user data.
- **Never** render `.svg` assets via `dangerouslySetInnerHTML` — always use `<img src={...} />`.
- **Never** render raw AI chat text with `dangerouslySetInnerHTML` — use pure-React `<ChatMarkdown />`.
- **Never** mount standalone `@hyperframes/studio` components (`Timeline`, `TimelineToolbar`, `PropertyPanel`) outside `<StudioApp />` (`StudioShellProvider` is not exported by `@hyperframes/studio`).
- **Never** break the `SingleInstanceLock` mutex (`short-flow-astric-0-single-instance`) during self-updates (`apply-update.ps1` must wait for PID exit before swapping).
- **Never** pass Kinocut receipt paths outside `versions/` (e.g. `..\cache\...` fails with `unsafe_workflow_source`).
- **Never** assume `cmd.Process != nil` in Go means a sidecar is alive — always track process exit with a `cmd.Wait()` goroutine and actively probe the port.

---

## 6. AI Editor, Kinocut 2.4.0 & HyperFrames Studio Details

### Kinocut 2.4.0 Rules (`internal/editor/kinocut.go` & `app_editor.go`)
- Runs in compact 18-tool MCP mode: `uvx --from kinocut==2.4.0 kino --mcp`.
- Always invoke `workflow-render` with:
  - `cwd = <projectDir>/versions`
  - Global `--overwrite` placed **before** `workflow-render` (prevents `output_exists` on re-render)
  - Explicit `--spec <file>` and `--resume <receiptPath>` (not positional / bare `--resume`)
  - Relative `--save-receipt v<N>.receipt.json` strictly inside `versions/` (never `..\cache\...`)
- Parse failures via `ReadReceiptFailure(receiptAbs)`.
- Always include a compact valid `schema_version: 1` `workflowSpec` example in `buildEditorDirectorPrompt` and validate with `validateWorkflowSpecJSON` (rejects literal `"<key>"` placeholders and malformed objects before overwriting `versions/v<N>.workflow.json`).

### HyperFrames Studio (`internal/editor/hyperframes.go` & `studio-server/server.mjs`)
- **Full-viewport tab only:** `<StudioApp />` lives in `EditorView.tsx` under `workspaceMode === 'hyperframes'`, hiding `EditorMediaBin`, `EditorRightPane`, `EditorStoryboard`, and their drag handles. `EditorPreviewPane.tsx`'s button switches to the full workspace tab instead of rendering Studio in a cramped aspect-ratio box.
- **Exact package alignment:** Keep `@hyperframes/core`, `@hyperframes/studio`, and `@hyperframes/studio-server` on matching versions (`0.10.68`).
- **Critical `/api/*` prefix stripping in `studio-server/server.mjs`:**
  - Do **NOT** use `app.route('/api', studioApi)`. Inside `@hyperframes/studio-server`, `serveTokenPreviewPaths` splits `url.pathname` and checks **`segments[4]`** for `~<token>`. An extra `/api` prefix shifts it to `segments[5]` and breaks every preview iframe with **`404`**, leaving Preview at `00:00 / 00:00` and Timeline empty.
  - Always use `app.all('/api/*', ...)` and strip `/api` from `url.pathname` before calling `studioApi.fetch(req)`.
- **Runtime & files routes in `server.mjs`:**
  - Serve `node_modules/@hyperframes/core/dist/hyperframe.runtime.iife.js` at `GET /api/runtime.js` (otherwise `window.__timelines` is `undefined` and preview throws `TypeError: cannot set properties of undefined (setting 'main')`).
  - Expose bare `GET /api/projects/:id/files` returning `{ files: [...] }` (excluding `node_modules`, `.git`, `.hyperframes`, `.thumbnails`).
  - Import `bundleToSingleHtml` from `@hyperframes/core/compiler` (not `@hyperframes/core`), and spread `options` after defaults so `stampHfIds` is preserved.
- **`StudioManager` liveness (`internal/editor/hyperframes.go`):**
  - `waitDone` goroutine clears `m.cmd`, `m.activeDir`, `m.activePort` on exit and prevents double `cmd.Wait()`.
  - Keep draining `stdout` after reading `HF_STUDIO_PORT=` so the pipe never fills/blocks.
  - `Start()` polls `probeStudioPort(port)` (`GET /api/projects` returning HTTP `200`) before returning `previewUrl: "/api"`; `Status()` and reuse checks verify liveness.
- **Zero-token Hybrid Two-Way Sync (`SyncHyperFramesHybrid` / `PullHyperFramesNotes`):**
  - **Forward (Go):** Runs on `EditorSyncHyperFrames`, auto-sync (debounced 350 ms on `hfClipSignature` change while Studio tab is open), and automatically after every successful `EditorRenderVersion`.
    - Track 0 (`data-sf-kind="draft"` or `"clip"`): stages rendered `draft_v<N>.mp4` if available, else raw clips with trims. **Always include `data-has-audio="true"`** on `<video>` tags (required by `hyperframes lint`).
    - Track 1 (`data-sf-kind="caption"`): parses `.ass` `Dialogue:` lines referenced by `versions/v<N>.workflow.json` (`FindWorkflowASSPath` / `ParseASSDialogues`), else falls back to `captions/<clipId>.json`.
    - Track 2 (`data-sf-kind="note"`): **only** renders intentional visual overlay kinds (`overlay`, `hook`, `meme`). Never dump AI status/debug notes onto the canvas.
  - **Reverse (Go):** `EditorPullHyperFrames` reads edited `data-sf-kind="note"` text and `data-start` from `cache/hf/index.html` back into `notes.json` (`Service.SaveNotes`). Triggered manually via **`Pull Edits`** and silently when exiting Studio back to AI Editor.
- **Diagnostics:** `studio-server/server.mjs` appends HTTP status, method, path, timing, `Host`, and `Sec-Fetch-Site` to `<projectDir>/cache/hf/studio-http.log`. Check this first whenever WebView2 shows a blank preview (`Devtools: false` in production builds).

---

## 7. UI Design Language, Theming & Styling Standards

### Theme Tokens (`frontend/src/style.css`)
ShortFlow supports **4 built-in themes** using CSS custom properties. **Always** style surfaces, borders, text, and accents with these variables — never hardcode Tailwind zinc/gray hexes for core chrome so all 4 themes remain harmonious:

| Token | Light (`:root`) | Dark (`.dark`) | Black (`.black`) | Purple (`.purple`) |
|---|---|---|---|---|
| `--bg-app` | `#f6f4ef` | `#0c1220` | `#000000` | `#140a24` |
| `--bg-sidebar` | `#ece7dc` | `#090e1a` | `#060608` | `#1c0f32` |
| `--bg-card` | `#ffffff` | `#141d31` | `#0d0d11` | `#241440` |
| `--bg-muted` | `#e3dcd0` | `#1e2942` | `#17171d` | `#341d5a` |
| `--text-main` | `#18181b` | `#e2e8f0` | `#f4f4f5` | `#fdf2f8` |
| `--text-muted` | `#52525b` | `#94a3b8` | `#71717a` | `#d8b4fe` |
| `--border-main` | `#d6cfc0` | `#24314a` | `#222229` | `#532c84` |
| `--accent` | `#e11d48` | `#f43f5e` | `#f43f5e` | `#ec4899` |
| `--accent-soft` | `rgba(225,29,72,0.12)` | `rgba(244,63,94,0.14)` | `rgba(244,63,94,0.16)` | `rgba(236,72,153,0.2)` |

### Typography, Chrome & Layout
- **Font stack:** `Inter, "Segoe UI", system-ui, -apple-system, sans-serif` (monospace for timestamps, IDs, code pills, and logs).
- **Text selection:** Disabled globally (`user-select: none`) for desktop-app feel; re-enabled on `textarea`, `input`, `pre`, `code`.
- **Frameless title bar:** Use `.drag-region` (`--wails-draggable: drag`) on empty title-bar space and `.no-drag` on interactive controls.
- **Scrollbars:** Thin `6px` rounded thumbs using `--scroll-thumb` / `--scroll-thumb-hover`.
- **Compact, dense studio ergonomics:**
  - Prefer `text-xs` / `text-[11px]` / `text-[10px]` for toolbars, chips, status pills, and side-pane controls.
  - Keep top bars single-row (`shrink-0`, compact padding) and panes scrollable (`flex-1 min-w-0 min-h-0 overflow-hidden`).
  - Use explicit resize drag handles (`cursor-col-resize` / `cursor-row-resize` with subtle `hover:bg-sky-400/50`) and make secondary strips (like Storyboard and AI Pulse) collapsible.
  - Fit video previews exactly to the selected aspect ratio (`ResizeObserver` + `parseAspectRatio(activeProject?.format)`) with toggleable portrait safe-zone overlays.
- **Interactive polish:**
  - **Icons:** Use `lucide-react` consistently (small crisp sizes: `10–14px` in compact toolbars/tabs).
  - **Video scrub shortcuts (`useVideoScrubKeys.ts`):** Register in **capture phase** (`true`) with `e.preventDefault(); e.stopPropagation();` while ignoring `e.repeat`, `e.isComposing`, modifiers, `input`, `textarea`, `select`, `button`, and `contentEditable` so focused native `<video controls>` never double-toggles play/pause on Space.
  - **Chat UX:** Always clear composer and append user message **optimistically** before awaiting the backend (rolling back + restoring input on error), render a subtle `Thinking…` bubble while `chatBusy`, and format assistant messages via pure-React `<ChatMarkdown />` (keeping diagnostic `context_resolved` blocks monospace).
  - **Status feedback:** Surface clear inline status/error strips, AI Pulse trace (`Understands` / `Doing` / `Next` + collapsible trace count), and `Stop` cancellation for long-running tasks.

### UI Compaction, De-Cluttering & Component Standards (AI Studio & Beyond)
Apply these patterns across all studio panes so dense workflows stay calm, scannable, and low-chrome:
- **Workflow-adaptive consolidated tabs (`StudioRightPane.tsx`):** Replace sprawling/generic tabs with 2–3 workflow-scoped tabs carrying live item counts (e.g., `Blueprint` + `Build` for `thumbnail-only`; `Blueprint` + `Copy & Promo` + `Build` for `go-live-prep`). Auto-switch on output growth only when the user isn't actively editing `Blueprint`.
- **De-clutter bars & tuck secondary telemetry behind toggles (`StudioView.tsx`):** Keep top bars single-row (`shrink-0`), merge mode switches into compact `p-0.5` segmented pills (`text-[10px]`) with 6px status dots (`animate-pulse` when active/connecting), and collapse verbose strips (`Phases (N)`, `Activity (N)`, `AI Pulse` trace) behind compact toggle buttons.
- **Compact comparison cards (`StudioBlueprintBuilder.tsx`):** Prefer tight `var(--bg-card)` / `var(--border-main)` cards (`p-2 space-y-1.5`) with side-by-side `Your Input` → `AI Result` thumbnail pairs (`w-12 h-9 object-cover rounded border`), a concise `AI Purpose:` callout, and inline mode/placement quick-chips instead of tall multi-section forms.
- **Centralized role & status badges (`studioRoles.ts`):** Define canonical `ROLE_META` (`bg-<color>-500/20 text-<color>-200 border border-<color>-400/35`, dashed borders for reference-only roles) and shared result-resolution helpers in one module rather than duplicating badge maps across components.
- **Persistent heavy-iframe host (`StudioPhotopeaHost.tsx`):** Mount WebGL/heavy external `<iframe>`s once at the shell level (`App.tsx`), position over a measured `slotRect` when visible, and park offscreen via `left: -9999; visibility: hidden; pointer-events: none` (never `display: none` or unmounting) so WebGL/document state survives tab switches.

---

## 8. Known Gotchas & Verification Checklist

### Known Gotchas
- **`whisper.cpp` installer (`internal/clips/whisper.go`):** Always `defer cancel()` (never call `cancel()` before decoding `resp.Body`). `ggml-org/whisper.cpp` now publishes prebuilt Windows zips only on `bXXXX` prereleases, so scan `/releases?per_page=15` via `pickWhisperReleaseAsset`.
- **Production WebView2 DevTools:** `wails build` runs with `Devtools: false`. Diagnose frontend/proxy issues via `studio-http.log`, Wails logs, or temporary `wails dev` rather than guessing.
- **PowerShell `Invoke-WebRequest`:** Doesn't allow `Range` in `-Headers` and doesn't send `Referer` by default (`studio-server` returns `forbidden: requested by another site` without `Referer: http://wails.localhost/`).
- **Distribution:** `studio-server/` core scripts (`server.mjs`, `package.json`, `package-lock.json`, `photopea.mjs`, `photopea-shim.mjs`) are embedded via `//go:embed` (`studio-server/embed.go`) and auto-extracted to `%LOCALAPPDATA%\short-flow\studio-server\` (with automatic `npm ci --omit=dev` when `node_modules` is absent) so standalone `short-flow.exe` works without the repo folder, while dev repo `studio-server/` paths still take precedence when present.
- **Photopea MCP pre-initialize probes (`studio-server/photopea-shim.mjs`):** `agy` sends `server/discover` and `notifications/roots/list_changed` before `initialize`. The shim must reply `-32601` (`Method not found`) to pre-init requests with an `id` and ignore pre-init notifications instead of forwarding them to `/mcp` before `http.sessionId` exists, otherwise `agy` stalls indefinitely waiting for a response.
- **Photopea iframe handshake (`StudioPhotopeaHost.tsx`):** Attach `window.addEventListener('message', ...)` as soon as `mounted === true` (independent of `wsUrl`) with a fallback `app.echoToOE("sf_ready")` probe so Photopea's initial `"done"` message is never missed while `startStudioPhotopea()` is resolving.
- **CRLF warnings:** Git on Windows may warn about LF→CRLF on `frontend/wailsjs/` and touched TS/Go files; this is harmless.

### Before Finishing Any Task
1. Go backend changed → `go test -count=1 ./...`
2. Exported `App` methods or structs changed → `wails generate module`
3. Frontend changed → `Set-Location C:\Code\short-flow\frontend; npm.cmd run build`
4. Rebuilding desktop app → `Set-Location C:\Code\short-flow; wails build -s -trimpath -ldflags "-X main.AppVersion=<ver>"`
5. `studio-server/server.mjs` changed → verify routes with Node and restart `short-flow.exe` so the sidecar reloads it.
6. Keep changes strictly scoped; verify behavior directly from command output/logs and explicitly call out anything not interactively clicked through.
