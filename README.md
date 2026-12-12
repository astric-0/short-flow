# ShortFlow (`SHOW`)

A standalone Windows desktop workflow manager (**Go + Wails v2 + React**) built for creators working with external editors: turn **Google Drive** into a clean, single-source-of-truth pipeline from editor drafts to AI-packaged YouTube Shorts—with zero Notion sync drift and zero LLM tokens wasted on file housekeeping.

## Workflow

1. **Editor uploads** cuts (`v1.mp4`, `v2.mp4`) into Google Drive `drafts/<editor>/<short>/` (with `dump/` available for raw footage).
2. **Owner reviews** inside ShortFlow: on-demand local caching + `127.0.0.1` HTTP Range playback lets you scrub hooks cleanly, drop timestamped notes (`0:14`), hit **Request Changes** (saves `feedback.md` to Drive + 1-click **Copy Feedback Message** for WhatsApp/Discord/Slack), or **Approve**.
3. **Promotes cleanly** to `ToBeUploaded/<slug>/<YYYY-MM-DD>_<slug>.mp4` (archiving older draft cuts).
4. **Agent-agnostic AI packaging:** ShortFlow triggers your configured local agent (`agy` by default, or any CLI/ACP agent) with a bundled Skill against the cached `.mp4`. The Skill reads the video natively, checks your channel's **YouTube Analytics**, learns from past titles/edits (`learnings.jsonl`), and writes `meta.json` (`3` title choices, description, tags, pinned comment, analytics rationale).
5. **Review & Upload:** Edit or regenerate AI metadata inline, click **Copy Title / Description / Tags** into YouTube Studio, and click **Mark as Uploaded** to archive into `Uploaded/`.

## Tech Stack

- **Backend & Packaging:** Go + [Wails v2](https://wails.io/) (single `.exe` with WebView2)
- **Frontend:** React + TypeScript + Vite + Tailwind CSS
- **Cloud Storage:** Google Drive API v3 (client-imported `client_secret.json` OAuth)
- **AI Runtime:** Agent-agnostic ACP / CLI adapter (`agy`, `claude`, `gemini`, custom) + embedded two-layer Skill
- **Updates:** Built-in GitHub Releases self-updater

## First-Time Client Setup (Google Cloud OAuth)

ShortFlow uses the client's own Google Cloud Desktop OAuth `client_secret.json`:
1. Enable **Google Drive API** in Google Cloud Console.
2. Under **OAuth consent screen**, set publishing status to **In production** (personal Gmail) or **Internal** (Google Workspace) so refresh tokens do not expire every 7 days.
3. Create an **OAuth Client ID -> Desktop app**, download `client_secret.json`, and import it inside ShortFlow's onboarding wizard.

## Architecture & Spec

- Full architectural specification, JSON schemas, and `SHOW-1..SHOW-5` implementation roadmap: [`SPEC.md`](SPEC.md)
- Developer & AI agent guide: [`AGENTS.md`](AGENTS.md)
