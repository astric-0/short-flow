import { useEffect, useMemo, useRef, useState, type DragEvent, type MouseEvent as ReactMouseEvent } from 'react';
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  Bot,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  History,
  Paperclip,
  Pencil,
  Plus,
  RotateCcw,
  Send,
  Sparkles,
  X,
} from 'lucide-react';
import type {
  AssetsScanState,
  StudioAnswerSubmission,
  StudioLocalBrowseResult,
  StudioQuestionItem,
  StudioSession,
  StudioSubmitTurnRequest,
  StudioTurnAttachment,
  StudioWorkflowPreset,
} from '../types';
import { StudioExplorer } from './StudioExplorer';
import { StudioPulse } from './StudioPulse';
import { StudioRightPane } from './StudioRightPane';

interface StudioViewProps {
  workflows: StudioWorkflowPreset[];
  sessions: StudioSession[];
  activeSessionId: string;
  onSelectSessionId: (id: string) => void;
  assets: AssetsScanState;
  activeAgentName: string;
  globalPermissions?: string[];
  onCreateSession: (workflowId: string, title: string, initialPrompt: string) => Promise<StudioSession>;
  onRenameSession: (sessionId: string, newTitle: string) => Promise<StudioSession>;
  onSubmitTurn: (req: StudioSubmitTurnRequest) => Promise<StudioSession>;
  onStopRun: (sessionId: string) => Promise<StudioSession>;
  onJumpCheckpoint: (sessionId: string, checkpointId: string) => Promise<StudioSession>;
  onRestartPhase: (sessionId: string, phaseId: string) => Promise<StudioSession>;
  onRespondPermission: (
    sessionId: string,
    rule: string,
    decision: 'session' | 'always' | 'deny',
    retryLastTurn: boolean
  ) => Promise<StudioSession>;
  onRevokeGlobalPermission: (rule: string) => Promise<void>;
  onRefreshMergedAssets: () => Promise<void>;
  onBrowseLocalFolder: (dirPath: string) => Promise<StudioLocalBrowseResult>;
  onPickLocalFolder: (defaultDir: string) => Promise<StudioLocalBrowseResult>;
  onHydrateAsset: (itemKey: string) => Promise<StudioTurnAttachment>;
  onResolveLocalURL: (localPath: string) => Promise<string>;
  onResolveBatchURLs: (paths: string[]) => Promise<Record<string, string>>;
  onRemoveRightPaneItem: (
    sessionId: string,
    kind: 'asset' | 'layer' | 'output',
    itemId: string,
    deleteLocalFile: boolean
  ) => Promise<StudioSession>;
  onSaveToNotes?: (sessionId: string, section: string) => Promise<void>;
  onOpenPath: (target: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
}

const LAYOUT_KEY = 'shortflow.studio.layout.v1';

interface LayoutSizes {
  leftWidth: number;
  rightWidth: number;
  pulseHeight: number;
}

function loadLayout(): LayoutSizes {
  try {
    const raw = localStorage.getItem(LAYOUT_KEY);
    if (raw) {
      const p = JSON.parse(raw);
      return {
        leftWidth: Math.min(440, Math.max(210, Number(p.leftWidth) || 275)),
        rightWidth: Math.min(560, Math.max(260, Number(p.rightWidth) || 380)),
        pulseHeight: Math.min(380, Math.max(140, Number(p.pulseHeight) || 225)),
      };
    }
  } catch {
    // ignore storage errors
  }
  return { leftWidth: 275, rightWidth: 380, pulseHeight: 225 };
}

export function StudioView({
  workflows,
  sessions,
  activeSessionId,
  onSelectSessionId,
  assets,
  activeAgentName,
  globalPermissions = [],
  onCreateSession,
  onRenameSession,
  onSubmitTurn,
  onStopRun,
  onJumpCheckpoint,
  onRestartPhase,
  onRespondPermission,
  onRevokeGlobalPermission,
  onRefreshMergedAssets,
  onBrowseLocalFolder,
  onPickLocalFolder,
  onHydrateAsset,
  onResolveLocalURL,
  onResolveBatchURLs,
  onRemoveRightPaneItem,
  onSaveToNotes,
  onOpenPath,
  onOpenExternalUrl,
}: StudioViewProps) {
  const [layout, setLayout] = useState<LayoutSizes>(loadLayout);
  const leftColRef = useRef<HTMLDivElement>(null);

  const [centerMode, setCenterMode] = useState<'session' | 'history'>('session');
  const [phasesCollapsed, setPhasesCollapsed] = useState(true);
  const [newMenuOpen, setNewMenuOpen] = useState(false);
  const [renaming, setRenaming] = useState(false);
  const [renameDraft, setRenameDraft] = useState('');

  const [creating, setCreating] = useState(false);
  const [localError, setLocalError] = useState('');
  const [qIndex, setQIndex] = useState(0);
  const [selectedOptions, setSelectedOptions] = useState<Record<string, string[]>>({});
  const [questionWriteIns, setQuestionWriteIns] = useState<Record<string, string>>({});
  const [mainWriteIn, setMainWriteIn] = useState('');
  const [attachments, setAttachments] = useState<StudioTurnAttachment[]>([]);
  const [dropActive, setDropActive] = useState(false);

  const activeSession = useMemo(() => {
    if (!sessions.length) return null;
    return sessions.find((s) => s.id === activeSessionId) ?? sessions[0];
  }, [sessions, activeSessionId]);

  useEffect(() => {
    if (activeSession && activeSession.id !== activeSessionId) {
      onSelectSessionId(activeSession.id);
    }
  }, [activeSession, activeSessionId, onSelectSessionId]);

  useEffect(() => {
    setPhasesCollapsed(true);
  }, [activeSession?.id]);

  useEffect(() => {
    setQIndex(0);
    setSelectedOptions({});
    setQuestionWriteIns({});
    setLocalError('');
    setRenaming(false);
  }, [activeSession?.id, activeSession?.checkpoints?.length, activeSession?.activeBranchId]);

  useEffect(() => {
    try {
      localStorage.setItem(LAYOUT_KEY, JSON.stringify(layout));
    } catch {
      // ignore storage failure
    }
  }, [layout]);

  const startDragLeft = (e: ReactMouseEvent) => {
    e.preventDefault();
    const startX = e.clientX;
    const startW = layout.leftWidth;
    const onMove = (ev: MouseEvent) => {
      const next = Math.min(440, Math.max(210, startW + (ev.clientX - startX)));
      setLayout((prev) => ({ ...prev, leftWidth: next }));
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  const startDragRight = (e: ReactMouseEvent) => {
    e.preventDefault();
    const startX = e.clientX;
    const startW = layout.rightWidth;
    const onMove = (ev: MouseEvent) => {
      const next = Math.min(560, Math.max(260, startW - (ev.clientX - startX)));
      setLayout((prev) => ({ ...prev, rightWidth: next }));
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  const startDragPulse = (e: ReactMouseEvent) => {
    e.preventDefault();
    const startY = e.clientY;
    const startH = layout.pulseHeight;
    const onMove = (ev: MouseEvent) => {
      const maxH = leftColRef.current ? Math.min(400, leftColRef.current.clientHeight - 160) : 380;
      const next = Math.min(Math.max(140, maxH), Math.max(140, startH - (ev.clientY - startY)));
      setLayout((prev) => ({ ...prev, pulseHeight: next }));
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  const isRunning = activeSession?.status === 'running';
  const questions = activeSession?.pendingQuestions ?? [];
  const activeQ: StudioQuestionItem | undefined =
    questions[Math.min(qIndex, Math.max(0, questions.length - 1))];

  const attachedKeysOrPaths = useMemo(() => {
    const s = new Set<string>();
    for (const a of attachments) {
      if (a.key) s.add(a.key);
      if (a.localPath) s.add(a.localPath);
    }
    return s;
  }, [attachments]);

  const handleAttach = (att: StudioTurnAttachment) => {
    setAttachments((prev) => {
      const idx = prev.findIndex(
        (x) => (att.key && x.key === att.key) || (att.localPath && x.localPath === att.localPath)
      );
      if (idx >= 0) {
        if (att.role && prev[idx].role !== att.role) {
          return prev.map((x, i) => (i === idx ? { ...x, role: att.role, category: att.category || x.category } : x));
        }
        return prev;
      }
      return [...prev, att];
    });
  };

  const handleDropOnComposer = async (e: DragEvent) => {
    e.preventDefault();
    setDropActive(false);
    const raw = e.dataTransfer.getData('application/x-shortflow-asset');
    if (!raw) return;
    try {
      const data = JSON.parse(raw);
      if (data.kind === 'merged' && data.key) {
        const att = await onHydrateAsset(data.key);
        handleAttach(att);
      } else if (data.kind === 'local' && data.entry?.path) {
        let previewUrl = data.entry.previewUrl || '';
        if (!previewUrl && data.entry.previewKind === 'image') {
          previewUrl = await onResolveLocalURL(data.entry.path);
        }
        handleAttach({
          name: data.entry.name,
          localPath: data.entry.path,
          source: 'local',
          previewKind: data.entry.previewKind,
          previewUrl,
        });
      }
    } catch (err: any) {
      setLocalError(err?.message || String(err));
    }
  };

  const toggleOption = (q: StudioQuestionItem, optId: string) => {
    setSelectedOptions((prev) => {
      const cur = prev[q.id] ?? [];
      if (q.multiSelect || q.kind === 'multi') {
        return {
          ...prev,
          [q.id]: cur.includes(optId) ? cur.filter((x) => x !== optId) : [...cur, optId],
        };
      }
      return {
        ...prev,
        [q.id]: cur.includes(optId) ? [] : [optId],
      };
    });
  };

  const handleStartWorkflow = async (workflowId: string) => {
    setCreating(true);
    setLocalError('');
    try {
      const created = await onCreateSession(workflowId, '', '');
      onSelectSessionId(created.id);
      setCenterMode('session');
    } catch (err: any) {
      setLocalError(err?.message || String(err));
    } finally {
      setCreating(false);
    }
  };

  const handleSaveRename = async () => {
    if (!activeSession) return;
    const trimmed = renameDraft.trim();
    if (!trimmed) {
      setRenaming(false);
      return;
    }
    try {
      await onRenameSession(activeSession.id, trimmed);
      setRenaming(false);
    } catch (err: any) {
      setLocalError(err?.message || String(err));
    }
  };

  const handleSubmit = async () => {
    if (!activeSession || isRunning) return;
    const answers: StudioAnswerSubmission[] = [];
    for (const q of questions) {
      const optIds = selectedOptions[q.id] ?? [];
      const optTexts = optIds
        .map((oid) => q.options?.find((o) => o.id === oid)?.label || '')
        .filter(Boolean);
      const qNote = (questionWriteIns[q.id] ?? '').trim();
      if (optIds.length > 0 || qNote) {
        answers.push({
          questionId: q.id,
          prompt: q.prompt,
          optionIds: optIds,
          optionTexts: optTexts,
          writeIn: qNote,
        });
      }
    }
    const writeIn = mainWriteIn.trim();
    if (answers.length === 0 && !writeIn && attachments.length === 0) {
      setLocalError('Select an option, attach an asset, or type a reply first.');
      return;
    }

    setLocalError('');
    const payloadAtts = [...attachments];
    setMainWriteIn('');
    setAttachments([]);
    try {
      await onSubmitTurn({
        sessionId: activeSession.id,
        writeIn,
        answers,
        attachments: payloadAtts,
      });
    } catch (err: any) {
      setLocalError(err?.message || String(err));
    }
  };

  const hasMultiQuestions = questions.length > 1;
  const hasNextQuestion = hasMultiQuestions && qIndex < questions.length - 1;
  const isQuestionAnswered = (q: StudioQuestionItem) =>
    (selectedOptions[q.id]?.length ?? 0) > 0 || Boolean((questionWriteIns[q.id] ?? '').trim());

  const activePhase = activeSession?.phases?.find((p) => p.id === activeSession.activePhaseId);
  const wfList =
    workflows.length > 0
      ? workflows
      : [
          {
            id: 'adhoc',
            name: 'Brainstorm',
            description: 'Start from any idea — the agent spins up phases dynamically.',
            badge: 'Dynamic',
          },
          {
            id: 'go-live-prep',
            name: 'Go-Live Prep',
            description: 'Full 3-phase stream prep: Packaging copy + Thumbnail + Promo & Notes.',
            badge: '3-Phase',
          },
          {
            id: 'thumbnail-only',
            name: 'Thumbnail Only',
            description: 'Focused thumbnail studio: assets, blueprint & PNG/PSD export.',
            badge: 'Thumb',
          },
          {
            id: 'packaging-only',
            name: 'Title & Copy',
            description:
              'Full packaging session: Title, Thumbnail Concept, Description, Tags, Pinned Comment, Promo & Notes save.',
            badge: 'Copy+',
          },
        ];

  return (
    <div className="h-full flex min-h-0 overflow-hidden select-none">
      {/* LEFT COLUMN: Top Explorer + Bottom Pulse/Steps Tabs (Resizable) */}
      <div
        ref={leftColRef}
        className="flex flex-col min-h-0 shrink-0 select-text"
        style={{ width: `${layout.leftWidth}px` }}
      >
        <div className="flex-1 min-h-0 overflow-hidden">
          <StudioExplorer
            assets={assets}
            onRefreshMergedAssets={onRefreshMergedAssets}
            onBrowseLocalFolder={onBrowseLocalFolder}
            onPickLocalFolder={onPickLocalFolder}
            onHydrateAsset={onHydrateAsset}
            onResolveLocalURL={onResolveLocalURL}
            onResolveBatchURLs={onResolveBatchURLs}
            onAttachToTurn={handleAttach}
            onOpenPath={onOpenPath}
            attachedKeysOrPaths={attachedKeysOrPaths}
          />
        </div>

        {/* Vertical Splitter (Left Top <-> Left Bottom) */}
        <div
          onMouseDown={startDragPulse}
          className="h-1.5 shrink-0 cursor-row-resize border-y hover:bg-sky-500/30 transition-colors"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          title="Drag to resize Explorer vs Pulse & Steps"
        />

        <div className="shrink-0 overflow-hidden" style={{ height: `${layout.pulseHeight}px` }}>
          <StudioPulse
            status={activeSession?.status || 'idle'}
            pulse={
              activeSession?.pulse || {
                understanding: 'Start a session to collaborate with your local agent.',
                doing: 'Idle',
                next: 'Pick Brainstorm or Go-Live Prep in the center pane.',
              }
            }
            phases={activeSession?.phases}
            checkpoints={activeSession?.checkpoints}
            allowedPermissions={activeSession?.allowedPermissions}
            globalPermissions={globalPermissions}
            pendingPermissions={activeSession?.pendingPermissions}
            onStopRun={async () => {
              if (activeSession) await onStopRun(activeSession.id);
            }}
            onJumpCheckpoint={async (cpId) => {
              if (activeSession) await onJumpCheckpoint(activeSession.id, cpId);
            }}
            onRespondPermission={async (rule, decision, retry) => {
              if (activeSession) {
                await onRespondPermission(activeSession.id, rule, decision, retry);
              }
            }}
            onRevokeGlobalPermission={onRevokeGlobalPermission}
          />
        </div>
      </div>

      {/* Horizontal Splitter (Left <-> Center) */}
      <div
        onMouseDown={startDragLeft}
        className="w-1.5 shrink-0 cursor-col-resize border-x hover:bg-sky-500/30 transition-colors"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
        title="Drag to resize Explorer panel"
      />

      {/* CENTER COLUMN: Focused Communication Engine & History */}
      <div
        className="flex-1 min-w-[320px] flex flex-col min-h-0 select-text"
        style={{ background: 'var(--bg-app)' }}
      >
        {/* Top Session Title, Rename, History Tab & New Launchers */}
        <div
          className="px-4 py-2 border-b flex flex-wrap items-center justify-between gap-2 shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
        >
          <div className="flex items-center gap-2 min-w-0 flex-1">
            <Bot size={15} style={{ color: 'var(--accent)' }} className="shrink-0" />
            {activeSession && centerMode === 'session' ? (
              renaming ? (
                <div className="flex items-center gap-1 min-w-0 flex-1 max-w-[320px]">
                  <input
                    type="text"
                    autoFocus
                    value={renameDraft}
                    onChange={(e) => setRenameDraft(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') handleSaveRename();
                      if (e.key === 'Escape') setRenaming(false);
                    }}
                    className="flex-1 min-w-0 rounded-md border px-2 py-0.5 text-xs outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                  <button
                    type="button"
                    onClick={handleSaveRename}
                    className="p-1 rounded border text-emerald-300 hover:bg-white/10 cursor-pointer"
                    style={{ borderColor: 'var(--border-main)' }}
                    title="Save Session Name"
                  >
                    <Check size={11} />
                  </button>
                  <button
                    type="button"
                    onClick={() => setRenaming(false)}
                    className="p-1 rounded border hover:bg-white/10 cursor-pointer"
                    style={{ borderColor: 'var(--border-main)' }}
                    title="Cancel Rename"
                  >
                    <X size={11} />
                  </button>
                </div>
              ) : (
                <div className="flex items-center gap-1.5 min-w-0">
                  <span className="text-xs font-semibold truncate max-w-[260px]" title={activeSession.title}>
                    {activeSession.title}
                  </span>
                  <button
                    type="button"
                    onClick={() => {
                      setRenameDraft(activeSession.title);
                      setRenaming(true);
                    }}
                    className="p-1 rounded hover:bg-white/[0.08] cursor-pointer opacity-70 hover:opacity-100"
                    title="Rename Session: Edit standardized session title"
                  >
                    <Pencil size={11} />
                  </button>
                </div>
              )
            ) : (
              <span className="text-xs font-semibold">
                {centerMode === 'history' ? `Session History (${sessions.length})` : 'AI Studio'}
              </span>
            )}
            <span
              className="text-[10px] px-2 py-0.5 rounded-full border shrink-0"
              style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
            >
              {activeAgentName || 'agy'}
            </span>
          </div>

          <div className="flex items-center gap-1.5 shrink-0">
            <button
              type="button"
              onClick={() => setCenterMode((m) => (m === 'history' ? 'session' : 'history'))}
              className={`inline-flex items-center gap-1 px-2 py-1 rounded-lg border text-[11px] font-medium cursor-pointer ${
                centerMode === 'history'
                  ? 'border-sky-400/50 bg-sky-500/15 text-sky-200'
                  : 'hover:opacity-85'
              }`}
              style={centerMode !== 'history' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
              title="Session History: Browse and reopen past sessions"
            >
              <History size={11} />
              History ({sessions.length})
            </button>

            <div className="relative">
              <button
                type="button"
                disabled={creating}
                onClick={() => setNewMenuOpen((o) => !o)}
                className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border text-[11px] font-medium hover:opacity-85 disabled:opacity-45 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                title="New Session: Choose Brainstorm, Go-Live Prep, Thumbnail Only, or Title & Copy"
              >
                <Plus size={11} />
                New
                <ChevronDown size={10} />
              </button>
              {newMenuOpen && (
                <div
                  className="absolute right-0 mt-1 w-64 rounded-xl border p-1.5 shadow-2xl z-30 space-y-1"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  {wfList.map((wf) => (
                    <button
                      key={wf.id}
                      type="button"
                      disabled={creating}
                      onClick={() => {
                        setNewMenuOpen(false);
                        handleStartWorkflow(wf.id);
                      }}
                      className="w-full rounded-lg px-2.5 py-2 text-left hover:bg-white/[0.06] transition-colors cursor-pointer space-y-0.5"
                    >
                      <div className="flex items-center justify-between gap-2 text-[11px] font-semibold">
                        <span>{wf.name}</span>
                        {wf.badge && (
                          <span className="text-[9px] px-1.5 py-0.5 rounded-full bg-sky-500/15 text-sky-300">
                            {wf.badge}
                          </span>
                        )}
                      </div>
                      <div className="text-[10px] leading-snug" style={{ color: 'var(--text-muted)' }}>
                        {wf.description}
                      </div>
                    </button>
                  ))}
                </div>
              )}
            </div>
          </div>
        </div>

        {/* Center Body: History View OR Active Session View */}
        {centerMode === 'history' ? (
          <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-2.5">
            {sessions.length === 0 ? (
              <div
                className="rounded-xl border p-6 text-center text-xs"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-muted)' }}
              >
                No Studio sessions yet. Click Brainstorm or Go-Live Prep above to start one.
              </div>
            ) : (
              sessions.map((s) => {
                const isCurrent = activeSession?.id === s.id;
                return (
                  <div
                    key={s.id}
                    className={`rounded-xl border p-3 flex items-center justify-between gap-3 transition-colors ${
                      isCurrent ? 'border-sky-400/50 bg-sky-500/10' : 'hover:border-white/25'
                    }`}
                    style={!isCurrent ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                  >
                    <div className="min-w-0 space-y-0.5">
                      <div className="flex items-center gap-2">
                        <span className="text-xs font-semibold truncate">{s.title}</span>
                        <span
                          className="text-[9px] px-1.5 py-0.5 rounded-full border shrink-0"
                          style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                        >
                          {s.workflowId}
                        </span>
                        <span className="text-[9px] px-1.5 py-0.5 rounded-full bg-white/10 shrink-0">
                          {s.status}
                        </span>
                      </div>
                      <div className="text-[10px] truncate" style={{ color: 'var(--text-muted)' }}>
                        {s.checkpoints?.length ?? 0} steps · Updated {new Date(s.updatedAt).toLocaleString()}
                        {s.turnSummary ? ` · ${s.turnSummary}` : ''}
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => {
                        onSelectSessionId(s.id);
                        setCenterMode('session');
                      }}
                      className="px-2.5 py-1 rounded-lg border text-[11px] font-medium hover:opacity-85 cursor-pointer shrink-0"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    >
                      {isCurrent ? 'Resume' : 'Open'}
                    </button>
                  </div>
                );
              })
            )}
          </div>
        ) : !activeSession ? (
          <div className="flex-1 flex items-center justify-center p-6">
            <div
              className="max-w-lg w-full rounded-2xl border p-6 space-y-4"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <div className="space-y-1">
                <h2 className="text-base font-semibold flex items-center gap-2">
                  <Sparkles size={16} style={{ color: 'var(--accent)' }} />
                  Interactive Agent Studio
                </h2>
                <p className="text-xs leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                  Collaborate with your local agent one focused step at a time, attach Local or
                  Google Drive assets directly from the Left Explorer, and watch phase-linked tabs
                  update in real time on the Right.
                </p>
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                {wfList.map((wf) => (
                  <button
                    key={wf.id}
                    type="button"
                    disabled={creating}
                    onClick={() => handleStartWorkflow(wf.id)}
                    className="rounded-xl border p-3.5 text-left hover:border-sky-400/50 transition-colors space-y-1 cursor-pointer"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-semibold">{wf.name}</span>
                      {wf.badge && (
                        <span className="text-[9px] px-1.5 py-0.5 rounded-full bg-sky-500/15 text-sky-300">
                          {wf.badge}
                        </span>
                      )}
                    </div>
                    <p className="text-[11px] leading-snug" style={{ color: 'var(--text-muted)' }}>
                      {wf.description}
                    </p>
                  </button>
                ))}
              </div>
            </div>
          </div>
        ) : (
          <div className="flex-1 min-h-0 flex flex-col">
            {/* Collapsible Phases & Sub-phases Panel */}
            {activeSession.phases && activeSession.phases.length > 0 && (
              <div
                className="px-4 py-1.5 border-b shrink-0"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
              >
                <div className="flex items-center justify-between gap-2">
                  <button
                    type="button"
                    onClick={() => setPhasesCollapsed((c) => !c)}
                    className="inline-flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-wider cursor-pointer hover:opacity-85"
                    style={{ color: 'var(--text-muted)' }}
                    title={phasesCollapsed ? 'Expand Phases Panel' : 'Collapse Phases Panel'}
                  >
                    {phasesCollapsed ? <ChevronRight size={11} /> : <ChevronDown size={11} />}
                    <span>Phases ({activeSession.phases.length})</span>
                    {phasesCollapsed && activePhase && (
                      <span className="normal-case tracking-normal text-[10px] px-2 py-0.5 rounded-full bg-sky-500/15 text-sky-200 font-medium">
                        Active: {activePhase.title}
                      </span>
                    )}
                  </button>
                </div>

                {!phasesCollapsed && (
                  <div className="mt-1.5 space-y-1.5 pb-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      {activeSession.phases.map((ph, idx) => {
                        const isActive = ph.id === activeSession.activePhaseId || ph.status === 'active';
                        const isDone = ph.status === 'completed';
                        return (
                          <div
                            key={ph.id}
                            className={`inline-flex items-center gap-1.5 px-2 py-1 rounded-lg border text-[10px] ${
                              isActive
                                ? 'border-sky-500/50 bg-sky-500/10 text-sky-200 font-semibold'
                                : isDone
                                  ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
                                  : 'opacity-65'
                            }`}
                            style={!isActive && !isDone ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                          >
                            <span>
                              {idx + 1}. {ph.title}
                            </span>
                            {(isActive || isDone) && !isRunning && (
                              <button
                                type="button"
                                onClick={() => onRestartPhase(activeSession.id, ph.id)}
                                className="p-0.5 rounded hover:bg-white/15 cursor-pointer"
                                title={`Restart ${ph.title}: Rewind and rerun from the start of this phase`}
                              >
                                <RotateCcw size={9} />
                              </button>
                            )}
                          </div>
                        );
                      })}
                    </div>

                    {activePhase?.subPhases && activePhase.subPhases.length > 0 && (
                      <div className="flex flex-wrap items-center gap-1 text-[10px]">
                        <span className="opacity-60 mr-1">Sub-steps:</span>
                        {activePhase.subPhases.map((sp) => (
                          <span
                            key={sp.id}
                            className={`px-1.5 py-0.5 rounded ${
                              sp.id === activeSession.activeSubPhaseId || sp.status === 'active'
                                ? 'bg-amber-500/15 text-amber-300 font-medium'
                                : sp.status === 'completed'
                                  ? 'bg-emerald-500/15 text-emerald-300'
                                  : 'bg-white/5 opacity-70'
                            }`}
                          >
                            {sp.title}
                          </span>
                        ))}
                      </div>
                    )}
                  </div>
                )}
              </div>
            )}

            {/* Scrollable Focused Question Area */}
            <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-3">
              {(localError || activeSession.lastError) && (
                <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-300 flex items-start gap-2">
                  <AlertTriangle size={14} className="shrink-0 mt-0.5" />
                  <span>{localError || activeSession.lastError}</span>
                </div>
              )}

              {/* Concise Agent Summary */}
              {activeSession.turnSummary && (
                <div
                  className="rounded-xl border p-3.5 space-y-1 text-xs"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  <div
                    className="text-[10px] font-semibold uppercase tracking-wider flex items-center gap-1.5"
                    style={{ color: 'var(--text-muted)' }}
                  >
                    {activeSession.status === 'completed' ? (
                      <CheckCircle2 size={11} className="text-emerald-400" />
                    ) : (
                      <Sparkles size={11} style={{ color: 'var(--accent)' }} />
                    )}
                    Agent Summary
                  </div>
                  <p className="leading-relaxed whitespace-pre-wrap">{activeSession.turnSummary}</p>
                </div>
              )}

              {/* ONE Focused Question Card at a Time */}
              {activeQ ? (
                <div
                  className="rounded-2xl border p-4 space-y-3"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span
                      className="text-[10px] font-semibold uppercase tracking-wider px-2 py-0.5 rounded-full"
                      style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
                    >
                      Question {Math.min(qIndex + 1, questions.length)} of {questions.length}
                      {activeQ.multiSelect || activeQ.kind === 'multi' ? ' · Multi-select' : ''}
                    </span>

                    {questions.length > 1 && (
                      <div className="flex items-center gap-1.5">
                        <div className="flex items-center gap-1 mr-1">
                          {questions.map((q, idx) => {
                            const answered = isQuestionAnswered(q);
                            const current = idx === qIndex;
                            return (
                              <button
                                key={q.id}
                                type="button"
                                onClick={() => setQIndex(idx)}
                                className={`w-5 h-5 rounded-full text-[9px] font-semibold border flex items-center justify-center cursor-pointer transition-colors ${
                                  current
                                    ? 'border-sky-400 bg-sky-500/25 text-sky-200'
                                    : answered
                                      ? 'border-emerald-400/50 bg-emerald-500/15 text-emerald-300'
                                      : 'opacity-65 hover:opacity-100'
                                }`}
                                style={
                                  !current && !answered
                                    ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' }
                                    : undefined
                                }
                                title={`Question ${idx + 1}${answered ? ' (answered)' : ''}`}
                              >
                                {answered && !current ? '✓' : idx + 1}
                              </button>
                            );
                          })}
                        </div>
                        <button
                          type="button"
                          disabled={qIndex === 0}
                          onClick={() => setQIndex((i) => Math.max(0, i - 1))}
                          className="p-1 rounded border disabled:opacity-35 hover:opacity-85 cursor-pointer"
                          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                          title="Previous Question"
                        >
                          <ArrowLeft size={12} />
                        </button>
                        <button
                          type="button"
                          disabled={qIndex >= questions.length - 1}
                          onClick={() => setQIndex((i) => Math.min(questions.length - 1, i + 1))}
                          className="p-1 rounded border disabled:opacity-35 hover:opacity-85 cursor-pointer"
                          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                          title="Next Question"
                        >
                          <ArrowRight size={12} />
                        </button>
                      </div>
                    )}
                  </div>

                  <div className="space-y-1">
                    <h3 className="text-sm font-semibold leading-snug">{activeQ.prompt}</h3>
                    {activeQ.detail && (
                      <p className="text-xs leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                        {activeQ.detail}
                      </p>
                    )}
                  </div>

                  {activeQ.options && activeQ.options.length > 0 && (
                    <div className="space-y-1.5">
                      {activeQ.options.map((opt) => {
                        const chosen = (selectedOptions[activeQ.id] ?? []).includes(opt.id);
                        const isMulti = Boolean(activeQ.multiSelect || activeQ.kind === 'multi');
                        return (
                          <button
                            key={opt.id}
                            type="button"
                            disabled={isRunning}
                            onClick={() => toggleOption(activeQ, opt.id)}
                            className={`w-full rounded-xl border px-3 py-2 text-left transition-colors flex items-start justify-between gap-2 cursor-pointer disabled:opacity-50 ${
                              chosen ? 'border-sky-400 bg-sky-500/15' : 'hover:border-white/25'
                            }`}
                            style={!chosen ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                          >
                            <div className="space-y-0.5 min-w-0">
                              <div className="text-xs font-medium flex items-center gap-1.5 flex-wrap">
                                <span>{opt.label}</span>
                                {opt.recommended && (
                                  <span className="text-[9px] px-1.5 py-0.5 rounded-full bg-emerald-500/15 text-emerald-300">
                                    Recommended
                                  </span>
                                )}
                              </div>
                              {opt.hint && (
                                <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                                  {opt.hint}
                                </div>
                              )}
                            </div>
                            {isMulti ? (
                              <span
                                className={`w-4 h-4 rounded-md border flex items-center justify-center shrink-0 mt-0.5 ${
                                  chosen ? 'border-sky-400 bg-sky-500 text-white' : ''
                                }`}
                                style={!chosen ? { borderColor: 'var(--border-main)' } : undefined}
                                title="Multi-select checkbox"
                              >
                                {chosen && <Check size={10} />}
                              </span>
                            ) : (
                              <span
                                className={`w-4 h-4 rounded-full border flex items-center justify-center shrink-0 mt-0.5 ${
                                  chosen ? 'border-sky-400 bg-sky-500/20' : ''
                                }`}
                                style={!chosen ? { borderColor: 'var(--border-main)' } : undefined}
                                title="Single-select radio"
                              >
                                {chosen && <span className="w-2 h-2 rounded-full bg-sky-400" />}
                              </span>
                            )}
                          </button>
                        );
                      })}
                    </div>
                  )}

                  {/* Per-question inline write-in note when navigating multiple questions */}
                  {questions.length > 1 && (
                    <input
                      type="text"
                      disabled={isRunning}
                      value={questionWriteIns[activeQ.id] ?? ''}
                      onChange={(e) =>
                        setQuestionWriteIns((prev) => ({ ...prev, [activeQ.id]: e.target.value }))
                      }
                      onKeyDown={(e) => {
                        if (e.key === 'Enter' && hasNextQuestion) {
                          e.preventDefault();
                          setLocalError('');
                          setQIndex((i) => Math.min(questions.length - 1, i + 1));
                        }
                      }}
                      placeholder={activeQ.placeholder || 'Optional custom answer/twist for this question...'}
                      className="w-full rounded-lg border px-2.5 py-1.5 text-xs outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  )}
                </div>
              ) : (
                !activeSession.turnSummary && (
                  <div
                    className="rounded-xl border p-4 text-xs"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)', color: 'var(--text-muted)' }}
                  >
                    Write below or drop assets from the Left Explorer to begin or extend this session.
                  </div>
                )
              )}
            </div>

            {/* Bottom Always-On Write-In + Attachment Drop Composer */}
            <div
              onDragOver={(e) => {
                e.preventDefault();
                setDropActive(true);
              }}
              onDragLeave={() => setDropActive(false)}
              onDrop={handleDropOnComposer}
              className={`p-3 border-t space-y-2 shrink-0 transition-colors ${
                dropActive ? 'bg-sky-500/10' : ''
              }`}
              style={{ borderColor: 'var(--border-main)', background: dropActive ? undefined : 'var(--bg-card)' }}
            >
              {attachments.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {attachments.map((att) => (
                    <div
                      key={att.key || att.localPath}
                      className="inline-flex items-center gap-1.5 rounded-lg border px-2 py-1 text-[10px]"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    >
                      {att.previewUrl ? (
                        <img src={att.previewUrl} alt={att.name} className="w-4 h-4 rounded object-cover" />
                      ) : (
                        <Paperclip size={10} />
                      )}
                      <span className="max-w-[140px] truncate">{att.name}</span>
                      {att.role && (
                        <span className="text-[8px] px-1.5 py-0.5 rounded-full bg-purple-500/20 text-purple-300 uppercase">
                          {att.role.replace(/_/g, ' ')}
                        </span>
                      )}
                      <button
                        type="button"
                        onClick={() =>
                          setAttachments((prev) =>
                            prev.filter((x) => (x.key || x.localPath) !== (att.key || att.localPath))
                          )
                        }
                        className="hover:text-rose-300 cursor-pointer"
                        title="Remove attachment"
                      >
                        <X size={10} />
                      </button>
                    </div>
                  ))}
                </div>
              )}

              <div className="flex items-end gap-2">
                <textarea
                  rows={2}
                  disabled={isRunning}
                  value={mainWriteIn}
                  onChange={(e) => setMainWriteIn(e.target.value)}
                  onKeyDown={(e) => {
                    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                      e.preventDefault();
                      handleSubmit();
                    }
                  }}
                  placeholder={
                    activeQ?.options?.length
                      ? 'Always available: add a custom reply, twist, or drop assets from Left Explorer... (Ctrl+Enter)'
                      : activeQ?.placeholder || 'Write a reply, steer the direction, or drop assets... (Ctrl+Enter)'
                  }
                  className="flex-1 rounded-xl border px-3 py-2 text-xs resize-none outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
                {hasNextQuestion ? (
                  <div className="flex items-center gap-1.5 shrink-0">
                    <button
                      type="button"
                      disabled={isRunning}
                      onClick={handleSubmit}
                      className="inline-flex items-center gap-1 px-2.5 py-2.5 rounded-xl border text-[11px] font-medium disabled:opacity-45 hover:bg-white/5 cursor-pointer"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-muted)' }}
                      title="Send Now: Submit current answers & composer reply without stepping through remaining questions"
                    >
                      <Send size={11} />
                      Send Now
                    </button>
                    <button
                      type="button"
                      disabled={isRunning}
                      onClick={() => {
                        setLocalError('');
                        setQIndex((i) => Math.min(questions.length - 1, i + 1));
                      }}
                      className="inline-flex items-center gap-1.5 px-3.5 py-2.5 rounded-xl font-medium text-xs text-white disabled:opacity-45 hover:opacity-90 cursor-pointer"
                      style={{ background: 'var(--accent)' }}
                      title={`Continue: Move to question ${qIndex + 2} of ${questions.length}`}
                    >
                      Continue
                      <ArrowRight size={13} />
                    </button>
                  </div>
                ) : (
                  <button
                    type="button"
                    disabled={isRunning}
                    onClick={handleSubmit}
                    className="inline-flex items-center gap-1.5 px-3.5 py-2.5 rounded-xl font-medium text-xs text-white disabled:opacity-45 hover:opacity-90 cursor-pointer shrink-0"
                    style={{ background: 'var(--accent)' }}
                    title="Send Reply: Submit selected options, write-in note, and attached assets"
                  >
                    <Send size={13} />
                    {hasMultiQuestions ? 'Send Answers' : questions.length === 1 ? 'Send Answer' : 'Send'}
                  </button>
                )}
              </div>
            </div>
          </div>
        )}
      </div>

      {/* Horizontal Splitter (Center <-> Right) */}
      <div
        onMouseDown={startDragRight}
        className="w-1.5 shrink-0 cursor-col-resize border-x hover:bg-sky-500/30 transition-colors"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
        title="Drag to resize Blueprint panel"
      />

      {/* RIGHT COLUMN: Guardrailed Phase-Linked Blueprint & Outputs */}
      <div className="shrink-0 overflow-hidden select-text" style={{ width: `${layout.rightWidth}px` }}>
        <StudioRightPane
          phases={activeSession?.phases}
          activePhaseId={activeSession?.activePhaseId}
          thumbnailText={
            typeof activeSession?.context?.thumbnailText === 'string'
              ? activeSession.context.thumbnailText
              : ''
          }
          rightPane={
            activeSession?.rightPane || {
              title: 'Dynamic Blueprint & Outputs',
            }
          }
          onOpenPath={onOpenPath}
          onOpenExternalUrl={onOpenExternalUrl}
          onQuickPrompt={(txt) => setMainWriteIn((prev) => (prev ? `${prev}\n${txt}` : txt))}
          onRestartPhase={async (pid) => {
            if (activeSession) await onRestartPhase(activeSession.id, pid);
          }}
          onSaveToNotes={
            activeSession && onSaveToNotes
              ? () => onSaveToNotes(activeSession.id, 'streams')
              : undefined
          }
          onRemoveItem={async (kind, itemId, deleteLocalFile) => {
            if (activeSession) {
              await onRemoveRightPaneItem(activeSession.id, kind, itemId, deleteLocalFile);
            }
          }}
        />
      </div>
    </div>
  );
}
