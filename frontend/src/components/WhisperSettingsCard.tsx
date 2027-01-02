import { useEffect, useState } from 'react';
import { CheckCircle2, Download, Loader2, Mic, Square } from 'lucide-react';
import { api } from '../api';
import type { ClipToolPaths, TaskItem, WhisperStatus } from '../types';

interface WhisperSettingsCardProps {
  tasks: TaskItem[];
  onCancelTask: (taskId: string) => void;
}

export function WhisperSettingsCard({ tasks, onCancelTask }: WhisperSettingsCardProps) {
  const [status, setStatus] = useState<WhisperStatus | null>(null);
  const [tools, setTools] = useState<ClipToolPaths | null>(null);
  const [busyMsg, setBusyMsg] = useState('');
  const [errMsg, setErrMsg] = useState('');

  const runningWhisperTask = (tasks ?? []).find(
    (t) => t.status === 'running' && t.stage === 'whisper'
  );

  const load = async () => {
    try {
      const [ws, tp] = await Promise.all([api.getWhisperStatus(), api.getClipMediaTools()]);
      setStatus(ws);
      setTools(tp);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    }
  };

  useEffect(() => {
    load();
  }, [runningWhisperTask?.id]);

  const handleInstallBinary = async () => {
    setBusyMsg('Installing whisper.cpp...');
    setErrMsg('');
    try {
      const ws = await api.installWhisperBinary();
      setStatus(ws);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  const handleDownloadModel = async (name: string) => {
    setBusyMsg(`Downloading ${name}...`);
    setErrMsg('');
    try {
      const ws = await api.downloadWhisperModel(name);
      setStatus(ws);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  const handleSavePrefs = async (activeModel: string, captionMode: string) => {
    setErrMsg('');
    try {
      const ws = await api.saveWhisperSettings(
        activeModel,
        captionMode,
        status?.binaryPath || ''
      );
      setStatus(ws);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    }
  };

  return (
    <div
      className="rounded-xl border p-3 space-y-2.5"
      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 font-semibold">
          <Mic size={13} style={{ color: 'var(--accent)' }} />
          <span>Clips Studio · Media Tools &amp; Local Whisper</span>
        </div>
        <div className="flex flex-wrap items-center gap-1.5 text-[10px]">
          <span
            className={`px-1.5 py-0.5 rounded border ${
              tools?.ytDlp
                ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300'
                : 'border-amber-500/40 bg-amber-500/10 text-amber-300'
            }`}
            title={tools?.ytDlp || 'Install via: winget install yt-dlp.yt-dlp'}
          >
            yt-dlp {tools?.ytDlp ? '✓' : 'missing'}
          </span>
          <span
            className={`px-1.5 py-0.5 rounded border ${
              tools?.ffmpeg
                ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300'
                : 'border-amber-500/40 bg-amber-500/10 text-amber-300'
            }`}
            title={tools?.ffmpeg || 'Install via: winget install Gyan.FFmpeg'}
          >
            ffmpeg {tools?.ffmpeg ? '✓' : 'missing'}
          </span>
          <span
            className={`px-1.5 py-0.5 rounded border ${
              tools?.jsRuntime
                ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300'
                : 'border-amber-500/40 bg-amber-500/10 text-amber-300'
            }`}
            title={tools?.jsRuntimePath || 'Install Deno (winget install DenoLand.Deno) or Node.js for yt-dlp EJS'}
          >
            JS {tools?.jsRuntime ? `(${tools.jsRuntime}) ✓` : 'missing'}
          </span>
        </div>
      </div>

      <p className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
        Optional standalone <code>whisper.cpp</code> runs locally for $0 / 0 tokens to generate
        timestamped drafts before AI speaker labeling &amp; emoji recommendations.
      </p>

      {status && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
            <div className="flex items-center gap-1.5 min-w-0">
              {status.installed ? (
                <>
                  <CheckCircle2 size={12} className="text-emerald-400 shrink-0" />
                  <span className="truncate" title={status.binaryPath}>
                    Whisper ready ({status.source}): <code>{status.binaryPath}</code>
                  </span>
                </>
              ) : (
                <span className="text-amber-300">whisper.cpp binary not installed yet</span>
              )}
            </div>

            {runningWhisperTask ? (
              <button
                type="button"
                onClick={() => onCancelTask(runningWhisperTask.id)}
                className="px-2 py-1 rounded border border-rose-500/40 bg-rose-500/15 text-rose-200 text-[10px] flex items-center gap-1 cursor-pointer"
              >
                <Square size={9} /> Cancel
              </button>
            ) : (
              <button
                type="button"
                disabled={Boolean(busyMsg)}
                onClick={handleInstallBinary}
                className="px-2.5 py-1 rounded-lg border text-[10px] font-medium flex items-center gap-1 hover:opacity-85 disabled:opacity-45 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
              >
                {busyMsg.includes('whisper.cpp') ? (
                  <Loader2 size={10} className="animate-spin" />
                ) : (
                  <Download size={10} />
                )}
                <span>{status.installed ? 'Update whisper.cpp' : 'Install whisper.cpp'}</span>
              </button>
            )}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5 text-[11px]">
            <label className="space-y-1">
              <span className="block font-medium">Caption Engine Mode</span>
              <select
                value={status.captionMode}
                onChange={(e) => handleSavePrefs(status.activeModel, e.target.value)}
                className="w-full px-2 py-1.5 rounded-lg border outline-none text-[11px]"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                <option value="whisper_ai">Local Whisper → AI Cleanup (Saves tokens)</option>
                <option value="whisper_only">Local Whisper Only (0 AI tokens)</option>
                <option value="ai_only">AI Only (No local Whisper)</option>
              </select>
            </label>
            <label className="space-y-1">
              <span className="block font-medium">Active Whisper Model</span>
              <select
                value={status.activeModel}
                onChange={(e) => handleSavePrefs(e.target.value, status.captionMode)}
                className="w-full px-2 py-1.5 rounded-lg border outline-none text-[11px]"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                {status.catalog.map((m) => {
                  const has = status.installedModels.includes(m.name);
                  return (
                    <option key={m.name} value={m.name}>
                      {m.label} ({m.sizeLabel}){has ? ' · Installed' : ''}
                    </option>
                  );
                })}
              </select>
            </label>
          </div>

          <div className="flex flex-wrap gap-1.5 pt-0.5">
            {status.catalog.map((m) => {
              const has = status.installedModels.includes(m.name);
              return (
                <button
                  key={m.name}
                  type="button"
                  disabled={has || Boolean(busyMsg) || Boolean(runningWhisperTask)}
                  onClick={() => handleDownloadModel(m.name)}
                  className={`px-2 py-1 rounded-lg border text-[10px] flex items-center gap-1 cursor-pointer disabled:opacity-55 ${
                    has ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300' : 'hover:opacity-85'
                  }`}
                  style={!has ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                  title={m.notes}
                >
                  {has ? <CheckCircle2 size={10} /> : <Download size={10} />}
                  <span>
                    {m.name} ({m.sizeLabel})
                  </span>
                </button>
              );
            })}
          </div>
        </>
      )}

      {runningWhisperTask && (
        <div className="text-[10px] text-sky-300">{runningWhisperTask.detail}</div>
      )}
      {busyMsg && !runningWhisperTask && (
        <div className="text-[10px] text-sky-300">{busyMsg}</div>
      )}
      {errMsg && <div className="text-[10px] text-rose-300">{errMsg}</div>}
    </div>
  );
}
