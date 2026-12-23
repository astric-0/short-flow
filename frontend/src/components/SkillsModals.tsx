import { useEffect, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Copy,
  Download,
  ExternalLink,
  FolderOpen,
  PackageCheck,
  Sparkles,
  Terminal,
  Wrench,
  X,
} from 'lucide-react';
import type {
  AgentActivityEvent,
  SkillCustomDependency,
  SkillEntry,
  SkillExecuteInstallRequest,
  SkillInstallPlan,
  SkillInstallPlanRequest,
  SkillPreviewData,
  SkillSourceState,
  SkillsActionResult,
} from '../types';
import { formatBytes } from './OBSModals';
import { MarkdownPreviewPane } from './MarkdownRenderer';

export function formatCustomDepStatus(cd: SkillCustomDependency): { label: string; cls: string } {
  switch (cd.status) {
    case 'synced':
      return { label: 'Synced', cls: 'bg-emerald-500/15 text-emerald-300' };
    case 'local_only':
      return { label: 'PC only · Not backed up', cls: 'bg-amber-500/15 text-amber-300' };
    case 'drive_only':
      return { label: 'Drive only · Not on PC', cls: 'bg-sky-500/15 text-sky-300' };
    case 'modified':
      return { label: 'Modified · Needs sync', cls: 'bg-amber-500/15 text-amber-300' };
    case 'conflict':
      if (!cd.localExists && !cd.driveExists) {
        return { label: 'Missing on PC & Drive', cls: 'bg-rose-500/15 text-rose-300' };
      }
      return { label: 'Conflict', cls: 'bg-rose-500/15 text-rose-300' };
    default:
      return { label: cd.status, cls: 'bg-amber-500/15 text-amber-300' };
  }
}

interface SkillPreviewDrawerProps {
  preview: SkillPreviewData | null;
  onClose: () => void;
  onSelectFile: (skillKey: string, relFilePath: string) => void;
  skill?: SkillEntry;
  onOpenLocalPath: (target: string) => void;
  onOpenExternalUrl: (url: string) => void;
}

export function SkillPreviewDrawer({
  preview,
  onClose,
  onSelectFile,
  skill,
  onOpenLocalPath,
  onOpenExternalUrl,
}: SkillPreviewDrawerProps) {
  useEffect(() => {
    if (!preview) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [preview, onClose]);

  if (!preview) return null;

  return (
    <div
      className="fixed inset-0 z-50 bg-black/70 backdrop-blur-xs flex items-center justify-center p-4"
      onClick={onClose}
    >
      <div
        className="sf-modal-enter w-full max-w-4xl max-h-[88vh] rounded-2xl border shadow-2xl overflow-hidden flex flex-col text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div
          className="flex items-center justify-between gap-2 px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="min-w-0">
            <div className="flex items-center gap-2 font-semibold text-sm">
              <span className="truncate">{preview.skillName}</span>
              <span
                className="text-[10px] px-1.5 py-0.5 rounded font-normal"
                style={{ background: 'var(--bg-app)', color: 'var(--text-muted)' }}
              >
                {preview.sourceLabel || preview.agentType}
              </span>
            </div>
            {(preview.description || preview.summary) && (
              <div className="text-[11px] mt-0.5 line-clamp-2" style={{ color: 'var(--text-muted)' }}>
                {preview.summary || preview.description}
              </div>
            )}
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            {preview.localPath && (
              <button
                type="button"
                onClick={() => onOpenLocalPath(preview.localPath!)}
                className="px-2 py-1 rounded border flex items-center gap-1 hover:opacity-80"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                title="Open in Explorer"
              >
                <FolderOpen size={12} /> Local
              </button>
            )}
            {preview.driveUrl && (
              <button
                type="button"
                onClick={() => onOpenExternalUrl(preview.driveUrl!)}
                className="px-2 py-1 rounded border flex items-center gap-1 hover:opacity-80"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                title="Open in Google Drive"
              >
                <ExternalLink size={12} /> Drive
              </button>
            )}
            <button
              type="button"
              onClick={onClose}
              className="p-1.5 rounded-lg hover:bg-white/10 cursor-pointer"
              title="Close (Esc)"
            >
              <X size={15} />
            </button>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-4 space-y-3">
          {skill && skill.files.length > 1 && (
            <div className="flex flex-wrap gap-1.5">
              {skill.files.map((f) => {
                const active = f.relPath === preview.fileName;
                return (
                  <button
                    key={f.key}
                    type="button"
                    onClick={() => onSelectFile(skill.key, f.relPath)}
                    className="px-2 py-1 rounded-lg border text-[11px]"
                    style={{
                      background: active ? 'var(--accent-soft)' : 'var(--bg-app)',
                      borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                      color: active ? 'var(--accent)' : 'var(--text-main)',
                    }}
                  >
                    {f.relPath}
                  </button>
                );
              })}
            </div>
          )}

          {(preview.cliDeps.length > 0 || preview.customDeps.length > 0 || (preview.warnings?.length ?? 0) > 0) && (
            <div
              className="rounded-xl border p-3 space-y-2"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            >
              {preview.cliDeps.length > 0 && (
                <div className="space-y-1">
                  <div className="text-[11px] font-semibold">System CLI Dependencies</div>
                  <div className="flex flex-wrap gap-1.5">
                    {preview.cliDeps.map((d) => (
                      <span
                        key={d.command}
                        title={d.resolvedPath || d.installHint || d.notes}
                        className={`inline-flex items-center gap-1 px-2 py-0.5 rounded border text-[10px] ${
                          d.installed
                            ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300'
                            : 'border-amber-500/40 bg-amber-500/10 text-amber-300'
                        }`}
                      >
                        {d.installed ? <CheckCircle2 size={10} /> : <AlertTriangle size={10} />}
                        <code>{d.command}</code>
                        {!d.installed && d.installHint && (
                          <span className="opacity-80">· {d.installHint}</span>
                        )}
                      </span>
                    ))}
                  </div>
                </div>
              )}

              {preview.customDeps.length > 0 && (
                <div className="space-y-1">
                  <div className="text-[11px] font-semibold">Custom Local Dependencies</div>
                  <div className="space-y-1">
                    {preview.customDeps.map((cd) => {
                      const st = formatCustomDepStatus(cd);
                      return (
                        <div
                          key={cd.id}
                          className="flex items-center justify-between gap-2 text-[10px] px-2 py-1 rounded border"
                          style={{ borderColor: 'var(--border-main)' }}
                        >
                          <div className="min-w-0">
                            <span className="font-medium">{cd.name}</span>{' '}
                            <span className="font-mono truncate" style={{ color: 'var(--text-muted)' }}>
                              {cd.localPath || cd.restoreTarget}
                            </span>
                          </div>
                          <span className={`shrink-0 px-1.5 py-0.5 rounded ${st.cls}`}>{st.label}</span>
                        </div>
                      );
                    })}
                  </div>
                </div>
              )}

              {(preview.warnings?.length ?? 0) > 0 && (
                <div className="text-[10px] text-amber-300 space-y-0.5">
                  {preview.warnings!.map((w, i) => (
                    <div key={i}>• {w}</div>
                  ))}
                </div>
              )}
            </div>
          )}

          <div className="space-y-1">
            <div className="flex items-center justify-between text-[11px]" style={{ color: 'var(--text-muted)' }}>
              <span className="font-mono">{preview.fileName || 'No file selected'}</span>
              <span>{formatBytes(preview.sizeBytes)}</span>
            </div>
            {preview.text ? (
              <MarkdownPreviewPane
                content={preview.text}
                fileName={preview.fileName}
                frontmatterTitle="Skill Metadata (YAML Frontmatter)"
                maxHeightClass="max-h-[58vh]"
                onOpenExternalUrl={onOpenExternalUrl}
              />
            ) : (
              <div
                className="rounded-xl border p-4 text-center text-[11px]"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              >
                Binary or non-text file ({preview.previewKind}). Use Local / Drive buttons above to inspect.
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

interface SkillInstallModalProps {
  skill: SkillEntry | null;
  sources: SkillSourceState[];
  maintainerActivity?: AgentActivityEvent[];
  onClose: () => void;
  onPreparePlan: (req: SkillInstallPlanRequest) => Promise<SkillInstallPlan>;
  onExecutePlan: (req: SkillExecuteInstallRequest) => Promise<SkillsActionResult>;
  onBrowseDir: (title: string, defaultDir: string) => Promise<string>;
}

export function SkillInstallModal({
  skill,
  sources,
  maintainerActivity = [],
  onClose,
  onPreparePlan,
  onExecutePlan,
  onBrowseDir,
}: SkillInstallModalProps) {
  const installTargets = sources.filter(
    (s) => s.agentType !== 'brand' && Boolean(s.localDir)
  );
  const [targetSourceId, setTargetSourceId] = useState('');
  const [mode, setMode] = useState<'ai_port' | 'direct'>('ai_port');
  const [preparing, setPreparing] = useState(false);
  const [executing, setExecuting] = useState(false);
  const [plan, setPlan] = useState<SkillInstallPlan | null>(null);
  const [selectedDepIds, setSelectedDepIds] = useState<Record<string, boolean>>({});
  const [depTargets, setDepTargets] = useState<Record<string, string>>({});
  const [overwriteTarget, setOverwriteTarget] = useState(false);
  const [errMsg, setErrMsg] = useState('');
  const [copiedCmd, setCopiedCmd] = useState('');

  useEffect(() => {
    if (!skill) {
      setPlan(null);
      setErrMsg('');
      return;
    }
    const diffTarget = installTargets.find((s) => s.id !== skill.sourceId) ?? installTargets[0];
    const initTarget = diffTarget?.id || '';
    setTargetSourceId(initTarget);
    setMode(diffTarget && diffTarget.agentType === skill.agentType ? 'direct' : 'ai_port');
    setPlan(null);
    setOverwriteTarget(false);
    setErrMsg('');
  }, [skill?.key]);

  if (!skill) return null;

  const chosenTarget = installTargets.find((s) => s.id === targetSourceId);

  const handleSelectTarget = (id: string) => {
    setTargetSourceId(id);
    const t = installTargets.find((s) => s.id === id);
    if (t) {
      setMode(t.agentType === skill.agentType ? 'direct' : 'ai_port');
    }
    setPlan(null);
  };

  const handlePrepare = async () => {
    if (!targetSourceId) return;
    setPreparing(true);
    setErrMsg('');
    try {
      const prepared = await onPreparePlan({
        sourceSkillKey: skill.key,
        targetSourceId,
        mode,
      });
      setPlan(prepared);
      const sel: Record<string, boolean> = {};
      const targs: Record<string, string> = {};
      for (const cd of prepared.customDeps ?? []) {
        sel[cd.id] = cd.selected && cd.available;
        targs[cd.id] = cd.restoreTarget || '';
      }
      setSelectedDepIds(sel);
      setDepTargets(targs);
      setOverwriteTarget(false);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setPreparing(false);
    }
  };

  const handleConfirmInstall = async (forceOverwrite?: boolean) => {
    if (!plan) return;
    setExecuting(true);
    setErrMsg('');
    try {
      const checkedIds = Object.entries(selectedDepIds)
        .filter(([, v]) => v)
        .map(([k]) => k);
      const res = await onExecutePlan({
        planId: plan.planId,
        overwriteTarget: forceOverwrite ?? overwriteTarget,
        selectedCustomDepIds: checkedIds,
        customDepTargets: depTargets,
      });
      if (res.needsConfirm && !forceOverwrite) {
        setOverwriteTarget(true);
        setErrMsg(res.confirmReason || 'Target folder already exists — click Confirm & Replace to overwrite.');
        return;
      }
      onClose();
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setExecuting(false);
    }
  };

  const handleCopy = (txt: string) => {
    navigator.clipboard?.writeText(txt);
    setCopiedCmd(txt);
    setTimeout(() => setCopiedCmd(''), 1500);
  };

  return (
    <div
      className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4"
      onClick={onClose}
    >
      <div
        className="sf-modal-enter w-full max-w-2xl max-h-[90vh] flex flex-col rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div
          className="flex items-center justify-between px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="flex items-center gap-2 font-semibold text-sm">
            <PackageCheck size={16} style={{ color: 'var(--accent)' }} />
            <span>Install Skill: {skill.skillName}</span>
            <span
              className="text-[10px] px-1.5 py-0.5 rounded font-normal"
              style={{ background: 'var(--bg-app)', color: 'var(--text-muted)' }}
            >
              from {skill.sourceLabel || skill.agentType}
            </span>
          </div>
          <button
            type="button"
            disabled={preparing || executing}
            onClick={onClose}
            className="p-1 rounded hover:opacity-75 disabled:opacity-40"
          >
            <X size={15} />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-4 space-y-3">
          {/* Step 1: Choose Target Agent & Port Mode */}
          <div
            className="rounded-xl border p-3 space-y-2.5"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          >
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              <div>
                <label className="block text-[11px] font-medium mb-1">Target AI Agent / Folder</label>
                <select
                  value={targetSourceId}
                  onChange={(e) => handleSelectTarget(e.target.value)}
                  disabled={preparing || executing}
                  className="w-full px-2.5 py-1.5 rounded-lg border text-xs"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  {installTargets.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.label} ({s.agentType})
                    </option>
                  ))}
                </select>
                {chosenTarget && (
                  <div className="text-[10px] font-mono mt-1 truncate" style={{ color: 'var(--text-muted)' }}>
                    → {chosenTarget.localDir}\{skill.skillName}
                  </div>
                )}
              </div>

              <div>
                <label className="block text-[11px] font-medium mb-1">Install Mode</label>
                <div className="flex gap-1.5">
                  <button
                    type="button"
                    disabled={preparing || executing}
                    onClick={() => {
                      setMode('ai_port');
                      setPlan(null);
                    }}
                    className="flex-1 px-2.5 py-1.5 rounded-lg border flex items-center justify-center gap-1 font-medium"
                    style={{
                      background: mode === 'ai_port' ? 'var(--accent-soft)' : 'var(--bg-card)',
                      borderColor: mode === 'ai_port' ? 'var(--accent)' : 'var(--border-main)',
                      color: mode === 'ai_port' ? 'var(--accent)' : 'var(--text-main)',
                    }}
                  >
                    <Sparkles size={12} /> AI Smart Port
                  </button>
                  <button
                    type="button"
                    disabled={preparing || executing}
                    onClick={() => {
                      setMode('direct');
                      setPlan(null);
                    }}
                    className="flex-1 px-2.5 py-1.5 rounded-lg border flex items-center justify-center gap-1 font-medium"
                    style={{
                      background: mode === 'direct' ? 'var(--accent-soft)' : 'var(--bg-card)',
                      borderColor: mode === 'direct' ? 'var(--accent)' : 'var(--border-main)',
                      color: mode === 'direct' ? 'var(--accent)' : 'var(--text-main)',
                    }}
                  >
                    <Download size={12} /> Direct Copy
                  </button>
                </div>
                <div className="text-[10px] mt-1" style={{ color: 'var(--text-muted)' }}>
                  {mode === 'ai_port'
                    ? 'Maintainer AI adapts tool names, frontmatter, and paths cleanly in staging.'
                    : 'Copies files as-is with custom dependency staging.'}
                </div>
              </div>
            </div>

            {!plan && (
              <div className="space-y-2">
                {preparing && mode === 'ai_port' && maintainerActivity.length > 0 && (
                  <div
                    className="rounded-lg border px-2.5 py-1.5 text-[10px] font-mono truncate"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                  >
                    {maintainerActivity[maintainerActivity.length - 1].detail}
                  </div>
                )}
                <div className="flex justify-end">
                  <button
                    type="button"
                    disabled={!targetSourceId || preparing}
                    onClick={handlePrepare}
                    className="px-3 py-1.5 rounded-lg text-white font-semibold flex items-center gap-1.5 disabled:opacity-45"
                    style={{ background: 'var(--accent)' }}
                  >
                    <Wrench size={12} />
                    {preparing ? 'Preparing Install Plan...' : 'Prepare Install Plan'}
                  </button>
                </div>
              </div>
            )}
          </div>

          {/* Step 2: Review Staged Plan */}
          {plan && (
            <div className="space-y-3">
              <div
                className="rounded-xl border p-3 space-y-1.5"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold text-[11px]">
                    {plan.needsAdaptation ? 'AI Port Adaptation Summary' : 'Direct Copy Plan'}
                  </span>
                  <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    {plan.stagedFiles.length} staged file(s)
                  </span>
                </div>
                <div className="text-[11px]">{plan.adaptationSummary}</div>
                <div className="flex flex-wrap gap-1 pt-1">
                  {plan.stagedFiles.map((sf) => (
                    <span
                      key={sf.relPath}
                      className="text-[10px] px-1.5 py-0.5 rounded border font-mono"
                      style={{
                        borderColor: sf.action === 'adapted' ? 'var(--accent)' : 'var(--border-main)',
                        background: sf.action === 'adapted' ? 'var(--accent-soft)' : 'var(--bg-card)',
                      }}
                    >
                      {sf.relPath}
                      {sf.action === 'adapted' ? ' (adapted)' : ''}
                    </span>
                  ))}
                </div>
              </div>

              {plan.cliDeps.length > 0 && (
                <div
                  className="rounded-xl border p-3 space-y-1.5"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <div className="font-semibold text-[11px] flex items-center gap-1.5">
                    <Terminal size={12} /> System CLI Prerequisites
                  </div>
                  <div className="space-y-1">
                    {plan.cliDeps.map((d) => (
                      <div key={d.command} className="flex items-center justify-between gap-2 text-[11px]">
                        <div className="flex items-center gap-1.5 min-w-0">
                          {d.installed ? (
                            <CheckCircle2 size={12} className="text-emerald-400 shrink-0" />
                          ) : (
                            <AlertTriangle size={12} className="text-amber-400 shrink-0" />
                          )}
                          <code>{d.command}</code>
                          <span className="truncate" style={{ color: 'var(--text-muted)' }}>
                            {d.installed ? d.resolvedPath : d.notes || 'Not found on PATH'}
                          </span>
                        </div>
                        {!d.installed && d.installHint && (
                          <button
                            type="button"
                            onClick={() => handleCopy(d.installHint!)}
                            className="shrink-0 px-2 py-0.5 rounded border text-[10px] flex items-center gap-1 hover:opacity-80"
                            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                          >
                            <Copy size={10} />
                            {copiedCmd === d.installHint ? 'Copied' : d.installHint}
                          </button>
                        )}
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {plan.customDeps.length > 0 && (
                <div
                  className="rounded-xl border p-3 space-y-2"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <div className="font-semibold text-[11px]">Custom Dependencies to Restore</div>
                  {plan.customDeps.map((cd) => (
                    <div
                      key={cd.id}
                      className="rounded-lg border p-2 space-y-1.5"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                    >
                      <label className="flex items-center justify-between gap-2 cursor-pointer">
                        <span className="flex items-center gap-2 font-medium">
                          <input
                            type="checkbox"
                            disabled={!cd.available}
                            checked={Boolean(selectedDepIds[cd.id])}
                            onChange={(e) =>
                              setSelectedDepIds((prev) => ({ ...prev, [cd.id]: e.target.checked }))
                            }
                          />
                          {cd.name}
                          <span className="text-[10px] opacity-70">({cd.kind})</span>
                        </span>
                        {!cd.available && (
                          <span className="text-[10px] text-amber-400">Not backed up on Drive or Disk</span>
                        )}
                      </label>
                      {cd.available && (
                        <div className="flex items-center gap-1.5">
                          <input
                            type="text"
                            value={depTargets[cd.id] ?? ''}
                            onChange={(e) =>
                              setDepTargets((prev) => ({ ...prev, [cd.id]: e.target.value }))
                            }
                            placeholder="Destination path on this PC"
                            className="flex-1 px-2 py-1 rounded border text-[10px] font-mono"
                            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                          />
                          {cd.kind === 'dir' && (
                            <button
                              type="button"
                              onClick={async () => {
                                const p = await onBrowseDir(`Restore Folder for ${cd.name}`, depTargets[cd.id] || '');
                                if (p) setDepTargets((prev) => ({ ...prev, [cd.id]: p }));
                              }}
                              className="px-2 py-1 rounded border text-[10px]"
                              style={{ borderColor: 'var(--border-main)' }}
                            >
                              Browse
                            </button>
                          )}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              )}

              {plan.skillMdPreview && (
                <div className="space-y-1">
                  <div className="text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                    Staged <code>SKILL.md</code> Preview
                  </div>
                  <pre
                    className="rounded-xl border p-2.5 text-[10px] font-mono whitespace-pre-wrap break-words max-h-48 overflow-y-auto"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    {plan.skillMdPreview}
                  </pre>
                </div>
              )}

              {(plan.warnings?.length ?? 0) > 0 && (
                <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-2.5 text-[11px] text-amber-300 space-y-0.5">
                  {plan.warnings!.map((w, i) => (
                    <div key={i}>• {w}</div>
                  ))}
                </div>
              )}
            </div>
          )}

          {errMsg && (
            <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-[11px] text-rose-300">
              {errMsg}
            </div>
          )}
        </div>

        <div
          className="flex items-center justify-between gap-2 px-4 py-3 border-t"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <button
            type="button"
            disabled={preparing || executing}
            onClick={onClose}
            className="px-3 py-1.5 rounded-lg border hover:opacity-80"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <div className="flex items-center gap-2">
            {plan && (
              <>
                <button
                  type="button"
                  disabled={preparing || executing}
                  onClick={handlePrepare}
                  className="px-3 py-1.5 rounded-lg border hover:opacity-80"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  Re-prepare
                </button>
                <button
                  type="button"
                  disabled={executing}
                  onClick={() => handleConfirmInstall(overwriteTarget)}
                  className="px-4 py-1.5 rounded-lg text-white font-semibold disabled:opacity-45"
                  style={{ background: overwriteTarget ? '#d97706' : 'var(--accent)' }}
                >
                  {executing
                    ? 'Installing...'
                    : overwriteTarget
                      ? 'Confirm & Replace Target'
                      : 'Confirm & Install'}
                </button>
              </>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

interface LinkCustomDepModalProps {
  skill: SkillEntry | null;
  onClose: () => void;
  onPickPath: (mode: 'file' | 'dir', title: string, defaultDir: string) => Promise<string>;
  onLink: (
    skillKey: string,
    name: string,
    localPath: string,
    restoreTarget: string,
    notes: string
  ) => Promise<void>;
}

export function LinkCustomDepModal({
  skill,
  onClose,
  onPickPath,
  onLink,
}: LinkCustomDepModalProps) {
  const [name, setName] = useState('');
  const [localPath, setLocalPath] = useState('');
  const [restoreTarget, setRestoreTarget] = useState('');
  const [notes, setNotes] = useState('');
  const [saving, setSaving] = useState(false);
  const [errMsg, setErrMsg] = useState('');

  useEffect(() => {
    setName('');
    setLocalPath('');
    setRestoreTarget('');
    setNotes('');
    setErrMsg('');
  }, [skill?.key]);

  if (!skill) return null;

  const pick = async (mode: 'file' | 'dir') => {
    try {
      const p = await onPickPath(mode, `Select Custom Dependency (${mode})`, 'C:\\Commands');
      if (p) {
        setLocalPath(p);
        if (!restoreTarget) setRestoreTarget(p);
        if (!name) {
          const seg = p.split(/[/\\]/).pop() || '';
          setName(seg);
        }
      }
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    }
  };

  const handleSave = async () => {
    if (!localPath.trim()) {
      setErrMsg('Pick or enter a local file/folder path.');
      return;
    }
    setSaving(true);
    setErrMsg('');
    try {
      await onLink(skill.key, name.trim(), localPath.trim(), restoreTarget.trim(), notes.trim());
      onClose();
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4"
      onClick={() => !saving && onClose()}
    >
      <div
        className="sf-modal-enter w-full max-w-md rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div
          className="flex items-center justify-between px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <span className="font-semibold text-sm">Link Custom Dependency → {skill.skillName}</span>
          <button
            type="button"
            disabled={saving}
            onClick={onClose}
            className="p-1 rounded hover:opacity-75 disabled:opacity-40"
          >
            <X size={15} />
          </button>
        </div>

        <div className="p-4 space-y-2.5">
          <div className="flex gap-2">
            <button
              type="button"
              onClick={() => pick('file')}
              className="flex-1 px-2.5 py-1.5 rounded-lg border hover:opacity-85"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              Pick Script / File…
            </button>
            <button
              type="button"
              onClick={() => pick('dir')}
              className="flex-1 px-2.5 py-1.5 rounded-lg border hover:opacity-85"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              Pick Shared Folder…
            </button>
          </div>

          <div>
            <label className="block text-[11px] mb-1">Local Path</label>
            <input
              type="text"
              value={localPath}
              onChange={(e) => setLocalPath(e.target.value)}
              placeholder="C:\Commands\my-tool.ps1"
              className="w-full px-2.5 py-1.5 rounded-lg border font-mono text-[11px]"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>

          <div>
            <label className="block text-[11px] mb-1">Label</label>
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="my-tool.ps1"
              className="w-full px-2.5 py-1.5 rounded-lg border text-[11px]"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>

          <div>
            <label className="block text-[11px] mb-1">Restore Target Path (on new PC)</label>
            <input
              type="text"
              value={restoreTarget}
              onChange={(e) => setRestoreTarget(e.target.value)}
              placeholder="C:\Commands\my-tool.ps1"
              className="w-full px-2.5 py-1.5 rounded-lg border font-mono text-[11px]"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>

          <div>
            <label className="block text-[11px] mb-1">Notes (optional)</label>
            <input
              type="text"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              placeholder="Used by SKILL.md steps"
              className="w-full px-2.5 py-1.5 rounded-lg border text-[11px]"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
          </div>

          {errMsg && (
            <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2 text-rose-300">
              {errMsg}
            </div>
          )}
        </div>

        <div
          className="flex justify-end gap-2 px-4 py-3 border-t"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <button
            type="button"
            disabled={saving}
            onClick={onClose}
            className="px-3 py-1.5 rounded-lg border disabled:opacity-45"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={saving}
            onClick={handleSave}
            className="px-3 py-1.5 rounded-lg text-white font-semibold disabled:opacity-45"
            style={{ background: 'var(--accent)' }}
          >
            {saving ? 'Linking...' : 'Save Link'}
          </button>
        </div>
      </div>
    </div>
  );
}
