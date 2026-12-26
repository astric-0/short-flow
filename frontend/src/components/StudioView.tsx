import { useEffect, useMemo, useRef, useState, type DragEvent, type MouseEvent as ReactMouseEvent } from 'react';
import {
  AlertTriangle,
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
  SlidersHorizontal,
  Sparkles,
  X,
} from 'lucide-react';
import type {
  AssetsScanState,
  StudioAnswerSubmission,
  StudioBlueprintInput,
  StudioBlueprintItem,
  StudioCreativeBrief,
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
  onToggleRightPaneItemLock?: (
    sessionId: string,
    kind: 'asset' | 'layer' | 'output',
    itemId: string,
    locked: boolean
  ) => Promise<StudioSession>;
  onUpdateBlueprint?: (
    sessionId: string,
    bp: StudioBlueprintInput | null,
    brief: StudioCreativeBrief | null
  ) => Promise<StudioSession>;
  onSaveToNotes?: (sessionId: string, section: string) => Promise<void>;
  onOpenPath: (target: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
}

const LAYOUT_KEY = 'shortflow.studio.layout.v2';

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
        leftWidth: Math.min(440, Math.max(210, Number(p.leftWidth) || 265)),
        rightWidth: Math.min(560, Math.max(260, Number(p.rightWidth) || 370)),
        pulseHeight: Math.min(320, Math.max(76, Number(p.pulseHeight) || 108)),
      };
    }
  } catch {
    // ignore storage errors
  }
  return { leftWidth: 265, rightWidth: 370, pulseHeight: 108 };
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
  onToggleRightPaneItemLock,
  onUpdateBlueprint,
  onSaveToNotes,
  onOpenPath,
  onOpenExternalUrl,
}: StudioViewProps) {
  const [layout, setLayout] = useState<LayoutSizes>(loadLayout);
  const leftColRef = useRef<HTMLDivElement>(null);
  const composerRef = useRef<HTMLTextAreaElement>(null);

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
  const [blueprintDraft, setBlueprintDraft] = useState<StudioBlueprintInput | null>(null);
  const [briefDraft, setBriefDraft] = useState<StudioCreativeBrief | null>(null);
  const [openBlueprintTabSignal, setOpenBlueprintTabSignal] = useState(0);
  const [addToBlueprint, setAddToBlueprint] = useState<boolean>(true);
  const [briefOpen, setBriefOpen] = useState(false);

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
    setAddToBlueprint(activeSession?.workflowId !== 'packaging-only');
  }, [activeSession?.id]);

  useEffect(() => {
    setQIndex(0);
    setSelectedOptions({});
    setQuestionWriteIns({});
    setLocalError('');
    setRenaming(false);
    setBlueprintDraft(activeSession?.blueprint ?? null);
    setBriefDraft(activeSession?.brief ?? null);
  }, [activeSession?.id, activeSession?.checkpoints?.length, activeSession?.activeBranchId]);

  const persistBlueprintAndBrief = (
    nextBp: StudioBlueprintInput | null,
    nextBrief: StudioCreativeBrief | null
  ) => {
    setBlueprintDraft(nextBp);
    setBriefDraft(nextBrief);
    if (activeSession && onUpdateBlueprint) {
      onUpdateBlueprint(activeSession.id, nextBp, nextBrief).catch(() => {
        // non-fatal; also sent inline on SubmitTurn
      });
    }
  };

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
      const maxH = leftColRef.current ? Math.min(320, leftColRef.current.clientHeight - 160) : 300;
      const next = Math.min(Math.max(76, maxH), Math.max(76, startH - (ev.clientY - startY)));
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
    for (const it of blueprintDraft?.items ?? []) {
      if (it.sourcePath) s.add(it.sourcePath);
    }
    return s;
  }, [attachments, blueprintDraft]);

  const mapAttachmentToBlueprintItem = (att: StudioTurnAttachment): StudioBlueprintItem => {
    const explicit = (att.role || '').toLowerCase();
    let role: StudioBlueprintItem['role'] = 'background';
    let mode = 'adapt';

    if (explicit === 'layout_reference') {
      role = 'layout_reference';
      mode = 'explore';
    } else if (explicit === 'reference' || explicit === 'mood_reference') {
      role = 'mood_reference';
      mode = 'inspo';
    } else if (explicit === 'font_style_reference' || explicit === 'font_style') {
      role = 'font_style';
      mode = 'ai_render_style';
    } else if (explicit.endsWith('_reference')) {
      const base = explicit.replace(/_reference$/, '');
      role = (['hero', 'background', 'badge', 'signature'].includes(base) ? base : 'background') as StudioBlueprintItem['role'];
      mode = 'inspo';
    } else if (['hero', 'background', 'badge', 'signature'].includes(explicit)) {
      role = explicit as StudioBlueprintItem['role'];
      mode = role === 'badge' || role === 'signature' ? 'exact' : 'adapt';
    } else {
      const hay = `${att.relDir || ''} ${att.category || ''} ${att.name}`.toLowerCase();
      if (hay.includes('mascot') || hay.includes('character') || hay.includes('hero')) {
        role = 'hero';
        mode = 'adapt';
      } else if (hay.includes('font') || hay.includes('typo')) {
        role = 'font_style';
        mode = 'ai_render_style';
      } else if (hay.includes('signature') || hay.includes('watermark') || hay.includes('bottom_')) {
        role = 'signature';
        mode = 'exact';
      } else if (hay.includes('logo') || hay.includes('badge') || hay.includes('sticker') || hay.includes('emote')) {
        role = 'badge';
        mode = 'exact';
      } else if (hay.includes('sketch') || hay.includes('wireframe') || hay.includes('layout')) {
        role = 'layout_reference';
        mode = 'explore';
      }
    }

    return {
      id: `bp-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`,
      sourcePath: att.localPath,
      sourceName: att.name,
      sourcePreviewUrl: att.previewUrl || '',
      role,
      mode,
      tweaks: [],
      placement: role === 'hero' || role === 'badge' ? 'auto' : '',
    };
  };

  const attachToCenter = (att: StudioTurnAttachment) => {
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

  const handleAttach = (att: StudioTurnAttachment) => {
    const isImage =
      att.previewKind === 'image' ||
      /\.(png|jpe?g|webp|gif|bmp)$/i.test(att.name || att.localPath || '');
    if (addToBlueprint && isImage && activeSession) {
      const nextItem = mapAttachmentToBlueprintItem(att);
      const curItems = blueprintDraft?.items ?? [];
      const existingIdx = curItems.findIndex(
        (x) => x.sourcePath && att.localPath && x.sourcePath.toLowerCase() === att.localPath.toLowerCase()
      );
      let nextItems: StudioBlueprintItem[];
      if (existingIdx >= 0) {
        if (att.role) {
          nextItems = curItems.map((x, i) =>
            i === existingIdx ? { ...x, role: nextItem.role, mode: nextItem.mode } : x
          );
        } else {
          setOpenBlueprintTabSignal((n) => n + 1);
          return;
        }
      } else {
        nextItems = [...curItems, nextItem];
      }
      persistBlueprintAndBrief(
        { compositionStyle: blueprintDraft?.compositionStyle || 'auto', items: nextItems },
        briefDraft
      );
      setOpenBlueprintTabSignal((n) => n + 1);
      return;
    }
    attachToCenter(att);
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
        attachToCenter(att);
      } else if (data.kind === 'local' && data.entry?.path) {
        let previewUrl = data.entry.previewUrl || '';
        if (!previewUrl && data.entry.previewKind === 'image') {
          previewUrl = await onResolveLocalURL(data.entry.path);
        }
        attachToCenter({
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
      const cur = (prev[q.id] ?? []).filter((x) => x !== '__none__');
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

  const toggleNoneOptOut = (q: StudioQuestionItem) => {
    setSelectedOptions((prev) => {
      const isNone = (prev[q.id] ?? []).includes('__none__');
      return {
        ...prev,
        [q.id]: isNone ? [] : ['__none__'],
      };
    });
  };

  const canShowNoneOptOut = (q: StudioQuestionItem): boolean => {
    if (q.id === 'q-start') return false;
    const lp = q.prompt.toLowerCase();
    if (lp.includes('approve') || lp.includes('confirm')) return false;
    const opts = q.options ?? [];
    if (opts.length === 0) return false;
    return !opts.some((o) => /^(no\b|none\b|skip\b|cancel\b)/i.test(o.label.trim()));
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
        .map((oid) =>
          oid === '__none__'
            ? 'None — do not include this'
            : q.options?.find((o) => o.id === oid)?.label || ''
        )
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
    const prevWriteIn = mainWriteIn;
    const payloadAtts = [...attachments];
    setMainWriteIn('');
    setAttachments([]);
    try {
      await onSubmitTurn({
        sessionId: activeSession.id,
        writeIn,
        answers,
        attachments: payloadAtts,
        blueprint: blueprintDraft,
        brief: briefDraft,
      });
    } catch (err: any) {
      // Restore composer text and attachments so the user never loses input on failure.
      setMainWriteIn(prevWriteIn);
      setAttachments(payloadAtts);
      setLocalError(err?.message || String(err));
    }
  };

  const toggleAttachmentRefMode = (att: StudioTurnAttachment) => {
    setAttachments((prev) =>
      prev.map((x) => {
        if ((x.key || x.localPath) !== (att.key || att.localPath)) return x;
        const cur = x.role || '';
        if (cur === 'layout_reference') return x;
        let nextRole = 'reference';
        if (!cur) nextRole = 'reference';
        else if (cur === 'reference') nextRole = 'other';
        else if (cur === 'other') nextRole = 'reference';
        else if (cur.endsWith('_reference')) nextRole = cur.replace(/_reference$/, '');
        else nextRole = `${cur}_reference`;
        return { ...x, role: nextRole };
      })
    );
  };

  const resolveNoteSection = (sess: StudioSession): string => {
    const target = typeof sess.context?.targetNoteSection === 'string' ? sess.context.targetNoteSection.trim() : '';
    if (target) return target;
    const fmt = typeof sess.context?.format === 'string' ? sess.context.format.toLowerCase() : '';
    if (fmt.includes('short') || sess.workflowId === 'custom:clip-hook') {
      return 'clip-caption';
    }
    return 'streams';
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
            addToBlueprint={addToBlueprint}
            onToggleAddToBlueprint={setAddToBlueprint}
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
          className="px-2.5 py-1.5 border-b flex items-center justify-between gap-1.5 shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
        >
          <div className="flex items-center gap-1.5 min-w-0 flex-1">
            <Bot size={14} style={{ color: 'var(--accent)' }} className="shrink-0" />
            {activeSession && centerMode === 'session' ? (
              renaming ? (
                <div className="flex items-center gap-1 min-w-0 flex-1 max-w-[280px]">
                  <input
                    type="text"
                    autoFocus
                    value={renameDraft}
                    onChange={(e) => setRenameDraft(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') handleSaveRename();
                      if (e.key === 'Escape') setRenaming(false);
                    }}
                    className="flex-1 min-w-0 rounded border px-1.5 py-0.5 text-xs outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                  <button
                    type="button"
                    onClick={handleSaveRename}
                    className="p-0.5 rounded border text-emerald-300 hover:bg-white/10 cursor-pointer"
                    style={{ borderColor: 'var(--border-main)' }}
                    title="Save Session Name"
                  >
                    <Check size={11} />
                  </button>
                  <button
                    type="button"
                    onClick={() => setRenaming(false)}
                    className="p-0.5 rounded border hover:bg-white/10 cursor-pointer"
                    style={{ borderColor: 'var(--border-main)' }}
                    title="Cancel Rename"
                  >
                    <X size={11} />
                  </button>
                </div>
              ) : (
                <div className="flex items-center gap-1 min-w-0">
                  <span className="text-xs font-semibold truncate" title={activeSession.title}>
                    {activeSession.title}
                  </span>
                  <button
                    type="button"
                    onClick={() => {
                      setRenameDraft(activeSession.title);
                      setRenaming(true);
                    }}
                    className="p-0.5 rounded hover:bg-white/[0.08] cursor-pointer opacity-65 hover:opacity-100 shrink-0"
                    title="Rename Session"
                  >
                    <Pencil size={10} />
                  </button>
                </div>
              )
            ) : (
              <span className="text-xs font-semibold truncate">
                {centerMode === 'history' ? `History (${sessions.length})` : 'AI Studio'}
              </span>
            )}
            <span
              className="text-[9px] px-1.5 py-0.5 rounded-full border shrink-0 opacity-75"
              style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              title={`Active agent: ${activeAgentName || 'agy'}`}
            >
              {activeAgentName || 'agy'}
            </span>
          </div>

          <div className="flex items-center gap-1 shrink-0">
            {activeSession && centerMode === 'session' && activeSession.phases && activeSession.phases.length > 0 && (
              <button
                type="button"
                onClick={() => setPhasesCollapsed((c) => !c)}
                className={`inline-flex items-center gap-1 px-1.5 py-1 rounded-md border text-[10px] font-medium cursor-pointer ${
                  !phasesCollapsed ? 'border-sky-400/50 bg-sky-500/15 text-sky-200' : 'hover:opacity-85'
                }`}
                style={phasesCollapsed ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                title={
                  activePhase
                    ? `Phases (${activeSession.phases.length}) — Active: ${activePhase.title}. Click to ${phasesCollapsed ? 'expand' : 'collapse'}.`
                    : `Phases (${activeSession.phases.length})`
                }
              >
                {phasesCollapsed ? <ChevronRight size={9} /> : <ChevronDown size={9} />}
                <span>Phases ({activeSession.phases.length})</span>
              </button>
            )}

            <button
              type="button"
              onClick={() => setCenterMode((m) => (m === 'history' ? 'session' : 'history'))}
              className={`inline-flex items-center gap-1 px-2 py-1 rounded-md border text-[10px] font-medium cursor-pointer ${
                centerMode === 'history'
                  ? 'border-sky-400/50 bg-sky-500/15 text-sky-200'
                  : 'hover:opacity-85'
              }`}
              style={centerMode !== 'history' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
              title="Session History: Browse and reopen past sessions"
            >
              <History size={10} />
              <span>{sessions.length}</span>
            </button>

            <div className="relative">
              <button
                type="button"
                disabled={creating}
                onClick={() => setNewMenuOpen((o) => !o)}
                className="inline-flex items-center gap-1 px-2 py-1 rounded-md border text-[10px] font-medium hover:opacity-85 disabled:opacity-45 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                title="New Session: Choose Brainstorm, Go-Live Prep, Thumbnail Only, or Title & Copy"
              >
                <Plus size={10} />
                New
                <ChevronDown size={9} />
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
            {/* Expanded Phases & Sub-phases Drawer (toggled from Center Top Bar) */}
            {!phasesCollapsed && activeSession.phases && activeSession.phases.length > 0 && (
              <div
                className="px-2.5 py-1.5 border-b shrink-0 space-y-1.5"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
              >
                <div className="flex flex-wrap items-center gap-1.5">
                  {activeSession.phases.map((ph, idx) => {
                    const isActive = ph.id === activeSession.activePhaseId || ph.status === 'active';
                    const isDone = ph.status === 'completed';
                    return (
                      <div
                        key={ph.id}
                        className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md border text-[10px] ${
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

            {/* Scrollable Focused Question Area */}
            <div className="flex-1 min-h-0 overflow-y-auto p-2.5 space-y-2">
              {(localError || activeSession.lastError) && (
                <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-2.5 py-1.5 text-[11px] text-rose-300 flex items-start gap-2">
                  <AlertTriangle size={13} className="shrink-0 mt-0.5" />
                  <span>{localError || activeSession.lastError}</span>
                </div>
              )}

              {/* Concise Agent Summary */}
              {activeSession.turnSummary && (
                <div
                  className="rounded-lg border px-2.5 py-2 space-y-0.5 text-xs"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  <div
                    className="text-[9px] font-semibold uppercase tracking-wider flex items-center gap-1"
                    style={{ color: 'var(--text-muted)' }}
                  >
                    {activeSession.status === 'completed' ? (
                      <CheckCircle2 size={10} className="text-emerald-400" />
                    ) : (
                      <Sparkles size={10} style={{ color: 'var(--accent)' }} />
                    )}
                    Summary
                  </div>
                  <p className="text-[11px] leading-relaxed whitespace-pre-wrap">{activeSession.turnSummary}</p>
                </div>
              )}

              {/* ONE Focused Question Card at a Time */}
              {activeQ ? (
                <div
                  className="rounded-xl border p-2.5 space-y-2"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span
                      className="text-[9px] font-semibold uppercase tracking-wider px-1.5 py-0.5 rounded-full"
                      style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
                    >
                      Question {Math.min(qIndex + 1, questions.length)} of {questions.length}
                      {activeQ.multiSelect || activeQ.kind === 'multi' ? ' · Multi' : ''}
                    </span>

                    {questions.length > 1 && (
                      <div className="flex items-center gap-1">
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
                    )}
                  </div>

                  <div className="space-y-0.5">
                    <h3 className="text-[13px] font-semibold leading-snug">{activeQ.prompt}</h3>
                    {activeQ.detail && (
                      <p className="text-[11px] leading-snug" style={{ color: 'var(--text-muted)' }}>
                        {activeQ.detail}
                      </p>
                    )}
                  </div>

                  {activeQ.options && activeQ.options.length > 0 && (
                    <div className="space-y-1">
                      {activeQ.options.map((opt) => {
                        const chosen = (selectedOptions[activeQ.id] ?? []).includes(opt.id);
                        const isMulti = Boolean(activeQ.multiSelect || activeQ.kind === 'multi');
                        return (
                          <button
                            key={opt.id}
                            type="button"
                            disabled={isRunning}
                            onClick={() => toggleOption(activeQ, opt.id)}
                            className={`w-full rounded-lg border px-2.5 py-1.5 text-left transition-colors flex items-start justify-between gap-2 cursor-pointer disabled:opacity-50 ${
                              chosen ? 'border-sky-400 bg-sky-500/15' : 'hover:border-white/25'
                            }`}
                            style={!chosen ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                          >
                            <div className="space-y-0.5 min-w-0">
                              <div className="text-[11px] font-medium flex items-center gap-1.5 flex-wrap">
                                <span>{opt.label}</span>
                                {opt.recommended && (
                                  <span className="text-[8px] px-1.5 py-0 rounded-full bg-emerald-500/15 text-emerald-300">
                                    Recommended
                                  </span>
                                )}
                              </div>
                              {opt.hint && (
                                <div className="text-[10px] leading-snug" style={{ color: 'var(--text-muted)' }}>
                                  {opt.hint}
                                </div>
                              )}
                            </div>
                            {isMulti ? (
                              <span
                                className={`w-3.5 h-3.5 rounded border flex items-center justify-center shrink-0 mt-0.5 ${
                                  chosen ? 'border-sky-400 bg-sky-500 text-white' : ''
                                }`}
                                style={!chosen ? { borderColor: 'var(--border-main)' } : undefined}
                                title="Multi-select checkbox"
                              >
                                {chosen && <Check size={9} />}
                              </span>
                            ) : (
                              <span
                                className={`w-3.5 h-3.5 rounded-full border flex items-center justify-center shrink-0 mt-0.5 ${
                                  chosen ? 'border-sky-400 bg-sky-500/20' : ''
                                }`}
                                style={!chosen ? { borderColor: 'var(--border-main)' } : undefined}
                                title="Single-select radio"
                              >
                                {chosen && <span className="w-1.5 h-1.5 rounded-full bg-sky-400" />}
                              </span>
                            )}
                          </button>
                        );
                      })}
                    </div>
                  )}

                  {/* Quiet opt-out toggle only */}
                  {activeQ.options && activeQ.options.length > 0 && canShowNoneOptOut(activeQ) && (
                    <div className="pt-0.5">
                      <button
                        type="button"
                        disabled={isRunning}
                        onClick={() => toggleNoneOptOut(activeQ)}
                        className={`px-2 py-0.5 rounded-full border text-[10px] cursor-pointer transition-colors disabled:opacity-45 ${
                          (selectedOptions[activeQ.id] ?? []).includes('__none__')
                            ? 'border-rose-400/60 bg-rose-500/15 text-rose-200 font-medium'
                            : 'opacity-65 hover:opacity-100'
                        }`}
                        style={
                          !(selectedOptions[activeQ.id] ?? []).includes('__none__')
                            ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' }
                            : undefined
                        }
                      >
                        None / Don&apos;t include
                      </button>
                    </div>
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
              className={`p-2 border-t space-y-1.5 shrink-0 transition-colors ${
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
                        <button
                          type="button"
                          onClick={() => toggleAttachmentRefMode(att)}
                          className={`text-[8px] px-1.5 py-0.5 rounded-full uppercase cursor-pointer transition-opacity hover:opacity-80 ${
                            att.role === 'layout_reference'
                              ? 'bg-fuchsia-500/20 text-fuchsia-200 border border-dashed border-fuchsia-400/40'
                              : att.role === 'reference' || att.role.endsWith('_reference')
                                ? 'bg-amber-500/20 text-amber-200 border border-dashed border-amber-400/40'
                                : 'bg-purple-500/20 text-purple-300'
                          }`}
                          title={
                            att.role === 'layout_reference'
                              ? 'Composition/layout reference only'
                              : 'Click to toggle Direct vs Reference-only'
                          }
                        >
                          {att.role.replace(/_/g, ' ')}
                        </button>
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

              {briefOpen && (
                <div className="flex flex-wrap items-center gap-1 text-[10px]">
                  <span className="text-[9px] uppercase tracking-wider font-semibold opacity-55 mr-0.5">
                    Energy
                  </span>
                  {(['clean', 'bold', 'high-click'] as const).map((val) => {
                    const active = briefDraft?.energy === val;
                    const lbl = val === 'high-click' ? 'High-Click' : val === 'bold' ? 'Bold' : 'Clean';
                    return (
                      <button
                        key={val}
                        type="button"
                        disabled={isRunning}
                        onClick={() =>
                          persistBlueprintAndBrief(blueprintDraft, {
                            ...(briefDraft || {}),
                            energy: active ? '' : val,
                          })
                        }
                        className={`px-2 py-0.5 rounded-full border cursor-pointer transition-colors disabled:opacity-45 ${
                          active
                            ? 'border-sky-400/60 bg-sky-500/20 text-sky-200 font-medium'
                            : 'opacity-70 hover:opacity-100'
                        }`}
                        style={!active ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                      >
                        {lbl}
                      </button>
                    );
                  })}

                  <span className="w-px h-3 mx-1 opacity-25" style={{ background: 'var(--border-main)' }} />

                  <span className="text-[9px] uppercase tracking-wider font-semibold opacity-55 mr-0.5">
                    Text
                  </span>
                  {([
                    { val: 'short', lbl: '2–4 Words' },
                    { val: 'none', lbl: 'No Text' },
                  ] as const).map(({ val, lbl }) => {
                    const active = briefDraft?.thumbText === val;
                    return (
                      <button
                        key={val}
                        type="button"
                        disabled={isRunning}
                        onClick={() =>
                          persistBlueprintAndBrief(blueprintDraft, {
                            ...(briefDraft || {}),
                            thumbText: active ? '' : val,
                          })
                        }
                        className={`px-2 py-0.5 rounded-full border cursor-pointer transition-colors disabled:opacity-45 ${
                          active
                            ? 'border-emerald-400/60 bg-emerald-500/20 text-emerald-200 font-medium'
                            : 'opacity-70 hover:opacity-100'
                        }`}
                        style={!active ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                      >
                        {lbl}
                      </button>
                    );
                  })}
                </div>
              )}

              <textarea
                ref={composerRef}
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
                    ? 'Add a custom reply, twist, or drop assets... (Ctrl+Enter)'
                    : activeQ?.placeholder || 'Write a reply, steer direction, or drop assets... (Ctrl+Enter)'
                }
                className="w-full rounded-lg border px-2.5 py-1.5 text-xs resize-none outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />

              {/* Single Bottom Action Bar: [Brief] [Blueprint] on left, [Send Now] [Continue/Send] on right */}
              <div className="flex items-center justify-between gap-1.5">
                <div className="flex items-center gap-1 min-w-0">
                  <button
                    type="button"
                    onClick={() => setBriefOpen((o) => !o)}
                    className={`inline-flex items-center gap-1 px-2 py-1 rounded-md border text-[9px] cursor-pointer transition-colors shrink-0 ${
                      briefDraft?.energy || briefDraft?.thumbText || briefOpen
                        ? 'border-sky-400/50 bg-sky-500/10 text-sky-200 font-medium'
                        : 'opacity-70 hover:opacity-100'
                    }`}
                    style={!(briefDraft?.energy || briefDraft?.thumbText || briefOpen) ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                    title="Optional Creative Brief (Energy & Thumbnail Text)"
                  >
                    <SlidersHorizontal size={9} />
                    <span>
                      Brief
                      {(briefDraft?.energy || briefDraft?.thumbText)
                        ? `: ${[
                            briefDraft.energy === 'high-click' ? 'High-Click' : briefDraft.energy,
                            briefDraft.thumbText === 'none' ? 'No Text' : briefDraft.thumbText === 'short' ? '2–4 Words' : '',
                          ]
                            .filter(Boolean)
                            .join(' · ')}`
                        : ''}
                    </span>
                    {briefOpen ? <ChevronDown size={9} /> : <ChevronRight size={9} />}
                  </button>

                  {blueprintDraft && (blueprintDraft.items?.length ?? 0) > 0 && (
                    <button
                      type="button"
                      onClick={() => setOpenBlueprintTabSignal((n) => n + 1)}
                      className="px-2 py-1 rounded-md border border-fuchsia-400/40 bg-fuchsia-500/10 text-fuchsia-200 text-[9px] font-medium truncate max-w-[160px] cursor-pointer hover:bg-fuchsia-500/20"
                      title="Open Blueprint Board tab"
                    >
                      Blueprint ({blueprintDraft.items?.length})
                    </button>
                  )}
                </div>

                {hasNextQuestion ? (
                  <div className="flex items-center gap-1.5 shrink-0">
                    <button
                      type="button"
                      disabled={isRunning}
                      onClick={handleSubmit}
                      className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium disabled:opacity-45 hover:bg-white/5 cursor-pointer"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)', color: 'var(--text-muted)' }}
                      title="Send Now: Submit current answers & composer reply without stepping through remaining questions"
                    >
                      <Send size={10} />
                      Send Now
                    </button>
                    <button
                      type="button"
                      disabled={isRunning}
                      onClick={() => {
                        setLocalError('');
                        setQIndex((i) => Math.min(questions.length - 1, i + 1));
                      }}
                      className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg font-medium text-[11px] text-white disabled:opacity-45 hover:opacity-90 cursor-pointer"
                      style={{ background: 'var(--accent)' }}
                      title={`Continue: Move to question ${qIndex + 2} of ${questions.length}`}
                    >
                      Continue
                      <ArrowRight size={12} />
                    </button>
                  </div>
                ) : (
                  <button
                    type="button"
                    disabled={isRunning}
                    onClick={handleSubmit}
                    className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg font-medium text-[11px] text-white disabled:opacity-45 hover:opacity-90 cursor-pointer shrink-0"
                    style={{ background: 'var(--accent)' }}
                    title="Send Reply: Submit selected options, write-in note, and attached assets"
                  >
                    <Send size={12} />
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
              ? () => onSaveToNotes(activeSession.id, resolveNoteSection(activeSession))
              : undefined
          }
          onRemoveItem={async (kind, itemId, deleteLocalFile) => {
            if (activeSession) {
              await onRemoveRightPaneItem(activeSession.id, kind, itemId, deleteLocalFile);
            }
          }}
          onToggleLockItem={
            activeSession && onToggleRightPaneItemLock
              ? async (kind, itemId, locked) => {
                  await onToggleRightPaneItemLock(activeSession.id, kind, itemId, locked);
                }
              : undefined
          }
          blueprintInput={activeSession ? blueprintDraft : null}
          stagedAttachments={attachments}
          onChangeBlueprintInput={
            activeSession ? (next) => persistBlueprintAndBrief(next, briefDraft) : undefined
          }
          onRedoBlueprintItem={(it) => {
            setMainWriteIn(`Redo only '${it.sourceName}' (${it.id}): `);
            composerRef.current?.focus();
          }}
          openBlueprintTabSignal={openBlueprintTabSignal}
          onHydrateAsset={onHydrateAsset}
          onResolveLocalURL={onResolveLocalURL}
        />
      </div>
    </div>
  );
}
