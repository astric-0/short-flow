import { useEffect, useMemo, useRef, useState, type MouseEvent as ReactMouseEvent } from 'react';
import {
  AlertTriangle,
  Bot,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Copy,
  Eraser,
  Eye,
  FolderOpen,
  GitCompare,
  History,
  Layers,
  MessageSquare,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  Send,
  Sparkles,
  Trash2,
  UploadCloud,
  Wand2,
  X,
} from 'lucide-react';
import { MarkdownRenderer } from './MarkdownRenderer';
import type {
  CustomWorkflowPhase,
  SaveSkillStudioRequest,
  SaveSkillStudioResult,
  SkillAuthorDraft,
  SkillRecommendation,
  SkillStudioConvoMessage,
  SkillStudioConvoMode,
  SkillStudioConvoRequest,
  SkillStudioKind,
  SkillStudioRecord,
  SkillStudioState,
} from '../types';

interface SkillStudioViewProps {
  state: SkillStudioState;
  activeAgentName: string;
  onRefresh: () => Promise<void>;
  onSaveSkill: (req: SaveSkillStudioRequest) => Promise<SaveSkillStudioResult>;
  onResetBuiltin: (key: string, syncToAgent: boolean) => Promise<SkillStudioState>;
  onDeleteCustom: (slugOrKey: string) => Promise<SkillStudioState>;
  onSyncToAgent: (key: string) => Promise<SkillStudioState>;
  onSendMessage: (req: SkillStudioConvoRequest) => Promise<SkillStudioState>;
  onClearThread: (threadKey: string) => Promise<SkillStudioState>;
  onMarkDraftApplied: (threadKey: string, messageId: string) => Promise<SkillStudioState>;
  onTestInStudio: (workflowId: string, title: string) => Promise<void>;
  onOpenSkillDir: () => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
}

const LAYOUT_KEY = 'shortflow.skillstudio.layout.v1';

interface PaneSizes {
  leftWidth: number;
  centerWidth: number;
}

function loadPaneSizes(): PaneSizes {
  try {
    const raw = localStorage.getItem(LAYOUT_KEY);
    if (raw) {
      const p = JSON.parse(raw);
      return {
        leftWidth: Math.min(420, Math.max(205, Number(p.leftWidth) || 256)),
        centerWidth: Math.min(620, Math.max(290, Number(p.centerWidth) || 375)),
      };
    }
  } catch {
    // ignore storage errors
  }
  return { leftWidth: 256, centerWidth: 375 };
}

const STARTER_CUSTOM_MD = `---
name: my-custom-skill
description: >-
  Describe when and why this workflow runs inside ShortFlow.
---

# My Custom Skill

Follow **\`shortflow-studio\`** for all UI formatting, \`live.jsonl\` streaming, and \`output.json\` turn envelopes.

## Phase 1: Discovery
- Ask 2-3 focused multiple-choice questions via \`questions[]\` (never add an "Other" option).

## Phase 2: Output
- Emit copyable cards or visual assets into \`rightPane.outputs[]\`.
`;

function buildLineDiff(baseline: string, current: string): { kind: 'same' | 'add' | 'del'; text: string }[] {
  const a = baseline.replace(/\r\n/g, '\n').split('\n');
  const b = current.replace(/\r\n/g, '\n').split('\n');
  const aSet = new Set(a);
  const bSet = new Set(b);
  const out: { kind: 'same' | 'add' | 'del'; text: string }[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) {
      out.push({ kind: 'same', text: a[i] });
      i++;
      j++;
    } else if (i < a.length && !bSet.has(a[i])) {
      out.push({ kind: 'del', text: a[i] });
      i++;
    } else if (j < b.length && !aSet.has(b[j])) {
      out.push({ kind: 'add', text: b[j] });
      j++;
    } else {
      if (i < a.length) {
        out.push({ kind: 'del', text: a[i] });
        i++;
      }
      if (j < b.length) {
        out.push({ kind: 'add', text: b[j] });
        j++;
      }
    }
  }
  return out;
}

function parsePhasesText(raw: string): CustomWorkflowPhase[] {
  return raw
    .split(',')
    .map((part, idx) => {
      const trimmed = part.trim();
      if (!trimmed) return null;
      return { id: `phase-${idx + 1}`, title: trimmed };
    })
    .filter((x): x is CustomWorkflowPhase => Boolean(x));
}

function formatPhasesText(phases?: CustomWorkflowPhase[]): string {
  if (!phases || phases.length === 0) return 'Discovery, Execution';
  return phases.map((p) => p.title || p.id).join(', ');
}

function signalBadgeStyle(signalType: string): string {
  switch (signalType) {
    case 'frustration':
    case 'stop':
      return 'border-rose-500/40 bg-rose-500/15 text-rose-300';
    case 'flow_change':
    case 'removal':
      return 'border-amber-500/40 bg-amber-500/15 text-amber-300';
    case 'error':
      return 'border-red-500/40 bg-red-500/15 text-red-300';
    default:
      return 'border-sky-500/40 bg-sky-500/15 text-sky-300';
  }
}

export function SkillStudioView({
  state,
  activeAgentName,
  onRefresh,
  onSaveSkill,
  onResetBuiltin,
  onDeleteCustom,
  onSyncToAgent,
  onSendMessage,
  onClearThread,
  onMarkDraftApplied,
  onTestInStudio,
  onOpenSkillDir,
  onOpenExternalUrl,
}: SkillStudioViewProps) {
  const skills = state?.skills ?? [];
  const layouts = state?.layouts ?? [];
  const threads = state?.threads ?? {};
  const totalStudioSessions = state?.totalStudioSessions ?? 0;

  const [panes, setPanes] = useState<PaneSizes>(loadPaneSizes);
  const convoBottomRef = useRef<HTMLDivElement>(null);

  const [selectedKey, setSelectedKey] = useState<string>('');
  const [creatingNew, setCreatingNew] = useState(false);
  const [search, setSearch] = useState('');
  const [collapsedGroups, setCollapsedGroups] = useState<Record<string, boolean>>({});
  const [copilotOpen, setCopilotOpen] = useState(true);
  const [layoutCardOpen, setLayoutCardOpen] = useState(true);
  const [editorTab, setEditorTab] = useState<'edit' | 'preview' | 'diff'>('edit');

  // Editor form state
  const [kind, setKind] = useState<SkillStudioKind>('custom');
  const [slug, setSlug] = useState('');
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [badge, setBadge] = useState('Custom');
  const [layoutId, setLayoutId] = useState('studio-3pane');
  const [phasesText, setPhasesText] = useState('Discovery, Execution');
  const [starterPrompt, setStarterPrompt] = useState('');
  const [starterPlaceholder, setStarterPlaceholder] = useState('');
  const [starterOptions, setStarterOptions] = useState<SaveSkillStudioRequest['starterOptions']>(undefined);
  const [markdown, setMarkdown] = useState('');
  const [dirty, setDirty] = useState(false);

  // Conversational Architect state
  const [chatInput, setChatInput] = useState('');
  const [composeMode, setComposeMode] = useState<'chat' | 'draft'>('chat');
  const [aiPrefLayout, setAiPrefLayout] = useState('');
  const [sendingConvo, setSendingConvo] = useState(false);

  // Actions & confirmations
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState('');
  const [errorMsg, setErrorMsg] = useState('');
  const [confirmResetKey, setConfirmResetKey] = useState('');
  const [confirmDeleteSlug, setConfirmDeleteSlug] = useState('');
  const [pendingNavAction, setPendingNavAction] = useState<(() => void) | null>(null);

  useEffect(() => {
    try {
      localStorage.setItem(LAYOUT_KEY, JSON.stringify(panes));
    } catch {
      // ignore storage failure
    }
  }, [panes]);

  const startDragLeft = (e: ReactMouseEvent) => {
    e.preventDefault();
    const startX = e.clientX;
    const startW = panes.leftWidth;
    const onMove = (ev: MouseEvent) => {
      const next = Math.min(420, Math.max(205, startW + (ev.clientX - startX)));
      setPanes((p) => ({ ...p, leftWidth: next }));
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  const startDragCenter = (e: ReactMouseEvent) => {
    e.preventDefault();
    const startX = e.clientX;
    const startW = panes.centerWidth;
    const onMove = (ev: MouseEvent) => {
      const next = Math.min(620, Math.max(290, startW + (ev.clientX - startX)));
      setPanes((p) => ({ ...p, centerWidth: next }));
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  const selectedRecord: SkillStudioRecord | null = useMemo(() => {
    if (creatingNew) return null;
    if (!skills.length) return null;
    return skills.find((s) => s.key === selectedKey) ?? skills[0];
  }, [skills, selectedKey, creatingNew]);

  const activeThreadKey = creatingNew ? 'new' : selectedRecord?.key || 'new';
  const activeThread = threads[activeThreadKey];
  const convoMessages: SkillStudioConvoMessage[] = activeThread?.messages ?? [];

  useEffect(() => {
    convoBottomRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
  }, [activeThreadKey, convoMessages.length]);

  const applyRecordNow = (rec: SkillStudioRecord) => {
    setCreatingNew(false);
    setSelectedKey(rec.key);
    setKind(rec.kind);
    setSlug(rec.slug);
    setName(rec.name);
    setDescription(rec.description || '');
    setBadge(rec.workflow?.badge || (rec.kind === 'custom' ? 'Custom' : 'Built-in'));
    setLayoutId(rec.workflow?.layoutId || 'none');
    setPhasesText(formatPhasesText(rec.workflow?.phases));
    setStarterPrompt(rec.workflow?.starterPrompt || '');
    setStarterPlaceholder(rec.workflow?.starterPlaceholder || '');
    setStarterOptions(rec.workflow?.starterOptions);
    setMarkdown(rec.markdown);
    setEditorTab('edit');
    setDirty(false);
    setErrorMsg('');
  };

  useEffect(() => {
    if (!creatingNew && !selectedKey && skills.length > 0) {
      applyRecordNow(skills[0]);
    }
  }, [skills.length]);

  const guardUnsaved = (action: () => void) => {
    if (dirty) {
      setPendingNavAction(() => action);
      return;
    }
    action();
  };

  const startNewSkillNow = (
    seedMarkdown = STARTER_CUSTOM_MD,
    seedSlug = 'new-workflow-skill',
    seedName = 'New Workflow Skill',
    seedDescription = 'Interactive custom AI workflow inside ShortFlow.'
  ) => {
    setCreatingNew(true);
    setSelectedKey('');
    setKind('custom');
    setSlug(seedSlug);
    setName(seedName);
    setDescription(seedDescription);
    setBadge('Custom');
    setLayoutId('studio-3pane');
    setPhasesText('Discovery, Execution');
    setStarterPrompt('');
    setStarterPlaceholder('');
    setStarterOptions(undefined);
    setMarkdown(seedMarkdown);
    setEditorTab('edit');
    setDirty(true);
    setErrorMsg('');
  };

  const handleSave = async (syncToAgent: boolean): Promise<boolean> => {
    setBusy(true);
    setErrorMsg('');
    setFeedback('');
    try {
      const req: SaveSkillStudioRequest = {
        key: creatingNew ? '' : selectedRecord?.key,
        kind,
        slug: slug.trim(),
        name: name.trim(),
        description: description.trim(),
        badge: badge.trim() || 'Custom',
        layoutId: layoutId || 'studio-3pane',
        starterPrompt: starterPrompt.trim(),
        starterPlaceholder: starterPlaceholder.trim(),
        starterOptions,
        phases: parsePhasesText(phasesText),
        markdown,
        syncToAgent,
      };
      const res = await onSaveSkill(req);
      setDirty(false);
      setCreatingNew(false);
      const updatedRec =
        (res.savedKey && res.state.skills.find((s) => s.key === res.savedKey)) ||
        res.state.skills.find((s) => s.slug === slug.trim().toLowerCase());
      if (updatedRec) {
        applyRecordNow(updatedRec);
      }
      setFeedback(
        syncToAgent
          ? `Saved "${name || slug}" and synced to agent skills directory.`
          : `Saved "${name || slug}" cleanly (update-safe).`
      );
      return true;
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
      return false;
    } finally {
      setBusy(false);
    }
  };

  const runConvoTurn = async (mode: SkillStudioConvoMode, messageText: string) => {
    setSendingConvo(true);
    setErrorMsg('');
    setFeedback('');
    try {
      await onSendMessage({
        threadKey: activeThreadKey,
        skillKey: creatingNew ? '' : selectedRecord?.key,
        mode,
        message: messageText,
        currentMarkdown: creatingNew ? '' : markdown,
        preferredLayoutId: aiPrefLayout,
      });
      if (mode === composeMode) {
        setChatInput('');
      }
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    } finally {
      setSendingConvo(false);
    }
  };

  const applyDraftToEditor = async (msgId: string, draft: SkillAuthorDraft) => {
    if (creatingNew || selectedRecord?.kind !== 'builtin') {
      setKind('custom');
      setSlug(draft.slug);
      setName(draft.name);
      setDescription(draft.description);
      setBadge(draft.badge || 'Custom');
      setLayoutId(draft.recommendedLayoutId || 'studio-3pane');
      setPhasesText(formatPhasesText(draft.phases));
      setStarterPrompt(draft.starterPrompt || '');
      setStarterPlaceholder(draft.starterPlaceholder || '');
      setStarterOptions(draft.starterOptions);
    }
    setMarkdown(draft.markdown);
    setDirty(true);
    setEditorTab('edit');
    setFeedback(`Applied draft "${draft.name}" to the editor — review Preview / Diff and click Save when ready.`);
    try {
      await onMarkDraftApplied(activeThreadKey, msgId);
    } catch {
      // non-fatal visual marker
    }
  };

  const handleDraftRecommendation = async (rec: SkillRecommendation) => {
    if (rec.suggestedAction === 'extend_existing' || rec.suggestedAction === 'update_skill') {
      if (rec.targetSkillKey && rec.targetSkillKey !== selectedRecord?.key) {
        const target = skills.find((s) => s.key === rec.targetSkillKey);
        if (target) {
          guardUnsaved(() => {
            applyRecordNow(target);
            onSendMessage({
              threadKey: target.key,
              skillKey: target.key,
              mode: 'draft',
              message: rec.draftPrompt || rec.title,
              currentMarkdown: target.markdown,
              preferredLayoutId: aiPrefLayout,
            }).catch((err: any) => setErrorMsg(err?.message || String(err)));
          });
          return;
        }
      }
    }
    await runConvoTurn('draft', rec.draftPrompt || rec.title);
  };

  const filteredSkills = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return skills;
    return skills.filter(
      (s) =>
        s.name.toLowerCase().includes(q) ||
        s.slug.toLowerCase().includes(q) ||
        (s.description || '').toLowerCase().includes(q)
    );
  }, [skills, search]);

  const builtinSkills = useMemo(() => filteredSkills.filter((s) => s.kind === 'builtin'), [filteredSkills]);
  const customSkills = useMemo(() => filteredSkills.filter((s) => s.kind === 'custom'), [filteredSkills]);
  const externalSkills = useMemo(() => filteredSkills.filter((s) => s.kind === 'external'), [filteredSkills]);

  const customizedCount = useMemo(
    () => skills.filter((s) => s.kind === 'builtin' && s.isCustomized).length,
    [skills]
  );

  const diffLines = useMemo(() => {
    if (selectedRecord?.kind !== 'builtin' || !selectedRecord.builtinDefaultMarkdown) return [];
    return buildLineDiff(selectedRecord.builtinDefaultMarkdown, markdown);
  }, [selectedRecord?.key, selectedRecord?.builtinDefaultMarkdown, markdown]);

  const activeLayoutSpec = useMemo(
    () => layouts.find((l) => l.id === layoutId) ?? layouts[0],
    [layouts, layoutId]
  );

  const renderSkillRow = (rec: SkillStudioRecord) => {
    const active = !creatingNew && selectedRecord?.key === rec.key;
    const hasConvo = (threads[rec.key]?.messages?.length ?? 0) > 0;
    return (
      <button
        key={rec.key}
        type="button"
        onClick={() => guardUnsaved(() => applyRecordNow(rec))}
        className={`w-full rounded-xl border px-2.5 py-2 text-left transition-colors cursor-pointer space-y-1 ${
          active ? 'border-sky-400/60 bg-sky-500/15' : 'hover:bg-white/[0.04]'
        }`}
        style={!active ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
      >
        <div className="flex items-center justify-between gap-1.5">
          <span className="text-[11px] font-semibold truncate">{rec.name}</span>
          <div className="flex items-center gap-1 shrink-0">
            {hasConvo && (
              <span title="Saved Skill Architect convo" className="inline-flex">
                <MessageSquare size={9} className="text-purple-300" />
              </span>
            )}
            {rec.kind === 'builtin' && rec.isCustomized && (
              <span className="text-[8px] px-1.5 py-0.5 rounded-full bg-amber-500/20 text-amber-300 font-medium">
                Custom
              </span>
            )}
            {rec.workflow?.layoutId === 'studio-3pane' && (
              <span className="text-[8px] px-1.5 py-0.5 rounded-full bg-sky-500/15 text-sky-300">
                3-Pane
              </span>
            )}
            {rec.agentSynced && (
              <span
                className="w-1.5 h-1.5 rounded-full bg-emerald-400"
                title="Synced to Agent Skills folder"
              />
            )}
          </div>
        </div>
        <div className="flex items-center justify-between gap-1 text-[10px]" style={{ color: 'var(--text-muted)' }}>
          <span className="truncate">{rec.slug}</span>
          {rec.sessionCount > 0 && (
            <span className="text-[9px] shrink-0 opacity-75" title={`${rec.sessionCount} past AI Studio sessions`}>
              {rec.sessionCount}s
            </span>
          )}
        </div>
      </button>
    );
  };

  return (
    <div className="flex flex-col h-full min-h-0 overflow-hidden select-none text-xs">
      {(busy || sendingConvo) && <div className="sf-net-bar shrink-0" />}

      {/* Top Header */}
      <div
        className="px-5 py-3 border-b flex flex-wrap items-center justify-between gap-3 shrink-0"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
      >
        <div className="flex items-center gap-2.5 min-w-0">
          <div
            className="w-9 h-9 rounded-xl flex items-center justify-center shrink-0"
            style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
          >
            <Wand2 size={18} />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <h1 className="text-sm font-semibold">Skill Studio</h1>
              <span
                className="text-[10px] px-2 py-0.5 rounded-full border"
                style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              >
                {skills.length} skills · {customizedCount} override(s) · {layouts.length} layouts
              </span>
            </div>
            <p className="text-[11px] truncate" style={{ color: 'var(--text-muted)' }}>
              Discuss tweaks, opt-in audit past sessions, preview Markdown, bind AI layouts, and deploy safely.
            </p>
          </div>
        </div>

        <div className="flex items-center gap-1.5">
          <button
            type="button"
            disabled={busy}
            onClick={onRefresh}
            className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 cursor-pointer disabled:opacity-45"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            title="Refresh Skill Studio: Reload skills, overrides, layouts, and session counts"
          >
            <RefreshCw size={12} />
          </button>

          <button
            type="button"
            onClick={onOpenSkillDir}
            className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 cursor-pointer"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            title="Open Skills Directory in Explorer"
          >
            <FolderOpen size={12} />
          </button>

          <button
            type="button"
            onClick={() => setCopilotOpen((o) => !o)}
            className={`flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium cursor-pointer ${
              copilotOpen ? 'border-purple-400/50 bg-purple-500/15 text-purple-200' : 'hover:opacity-85'
            }`}
            style={!copilotOpen ? { background: 'var(--bg-card)', borderColor: 'var(--border-main)' } : undefined}
            title="Toggle AI Skill Architect Convo"
          >
            <Bot size={12} />
            <span>Architect Convo</span>
          </button>

          <button
            type="button"
            onClick={() => guardUnsaved(() => startNewSkillNow())}
            className="flex items-center gap-1 px-3 py-1.5 rounded-lg text-[11px] font-medium text-white hover:opacity-90 cursor-pointer"
            style={{ background: 'var(--accent)' }}
            title="Create New Custom Skill"
          >
            <Plus size={12} />
            <span>New Skill</span>
          </button>
        </div>
      </div>

      {/* Main Resizable 3-Panel Studio Workspace */}
      <div className="flex-1 min-h-0 flex overflow-hidden">
        {/* LEFT COLUMN: Skill Browser & Registered AI Layouts */}
        <div
          className="shrink-0 flex flex-col min-h-0"
          style={{ width: `${panes.leftWidth}px`, background: 'var(--bg-sidebar)' }}
        >
          <div className="p-2.5 border-b shrink-0" style={{ borderColor: 'var(--border-main)' }}>
            <div className="relative">
              <Search size={12} className="absolute left-2.5 top-1/2 -translate-y-1/2 opacity-50" />
              <input
                type="text"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Search skills..."
                className="w-full pl-7 pr-2.5 py-1 rounded-lg border text-[11px] outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
            </div>
          </div>

          <div className="flex-1 min-h-0 overflow-y-auto p-2.5 space-y-3 select-text">
            {/* Custom Skills Group */}
            <div className="space-y-1.5">
              <button
                type="button"
                onClick={() => setCollapsedGroups((p) => ({ ...p, custom: !p.custom }))}
                className="w-full flex items-center justify-between text-[10px] font-semibold uppercase tracking-wider cursor-pointer"
                style={{ color: 'var(--text-muted)' }}
              >
                <span className="flex items-center gap-1">
                  {collapsedGroups.custom ? <ChevronRight size={11} /> : <ChevronDown size={11} />}
                  Custom Studio Skills ({customSkills.length})
                </span>
              </button>
              {!collapsedGroups.custom && (
                <div className="space-y-1">
                  {customSkills.length === 0 ? (
                    <div
                      className="text-[10px] px-2 py-1.5 rounded-lg border border-dashed opacity-70"
                      style={{ borderColor: 'var(--border-main)' }}
                    >
                      Click &ldquo;New Skill&rdquo; or use Architect Convo to create one.
                    </div>
                  ) : (
                    customSkills.map(renderSkillRow)
                  )}
                </div>
              )}
            </div>

            {/* Built-in ShortFlow Skills Group */}
            <div className="space-y-1.5">
              <button
                type="button"
                onClick={() => setCollapsedGroups((p) => ({ ...p, builtin: !p.builtin }))}
                className="w-full flex items-center justify-between text-[10px] font-semibold uppercase tracking-wider cursor-pointer"
                style={{ color: 'var(--text-muted)' }}
              >
                <span className="flex items-center gap-1">
                  {collapsedGroups.builtin ? <ChevronRight size={11} /> : <ChevronDown size={11} />}
                  Built-In ShortFlow ({builtinSkills.length})
                </span>
              </button>
              {!collapsedGroups.builtin && <div className="space-y-1">{builtinSkills.map(renderSkillRow)}</div>}
            </div>

            {/* External Agent Skills Group */}
            {externalSkills.length > 0 && (
              <div className="space-y-1.5">
                <button
                  type="button"
                  onClick={() => setCollapsedGroups((p) => ({ ...p, external: !p.external }))}
                  className="w-full flex items-center justify-between text-[10px] font-semibold uppercase tracking-wider cursor-pointer"
                  style={{ color: 'var(--text-muted)' }}
                >
                  <span className="flex items-center gap-1">
                    {collapsedGroups.external ? <ChevronRight size={11} /> : <ChevronDown size={11} />}
                    External Agent ({externalSkills.length})
                  </span>
                </button>
                {!collapsedGroups.external && <div className="space-y-1">{externalSkills.map(renderSkillRow)}</div>}
              </div>
            )}
          </div>

          {/* Registered AI Layouts Summary */}
          <div
            className="p-2.5 border-t space-y-1.5 shrink-0"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          >
            <div
              className="text-[10px] font-semibold uppercase tracking-wider flex items-center gap-1"
              style={{ color: 'var(--text-muted)' }}
            >
              <Layers size={10} /> Registered AI Layouts ({layouts.length})
            </div>
            <div className="space-y-1 max-h-24 overflow-y-auto">
              {layouts.map((l) => (
                <div
                  key={l.id}
                  className="rounded-lg border px-2 py-1 text-[10px]"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                  title={l.description}
                >
                  <div className="font-medium truncate">{l.name}</div>
                  <div className="text-[9px] truncate" style={{ color: 'var(--text-muted)' }}>
                    id: {l.id}
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>

        {/* Left Resizer Handle */}
        <div
          onMouseDown={startDragLeft}
          onDoubleClick={() => setPanes((p) => ({ ...p, leftWidth: 256 }))}
          className="w-1.5 shrink-0 cursor-col-resize hover:bg-sky-400/40 active:bg-sky-400/60 transition-colors border-l"
          style={{ borderColor: 'var(--border-main)', background: 'transparent' }}
          title="Drag to resize Skill Browser (double-click to reset)"
        />

        {/* CENTER COLUMN: Conversational AI Skill Architect + Opt-In Session Intelligence */}
        {copilotOpen && (
          <>
            <div
              className="shrink-0 flex flex-col min-h-0"
              style={{ width: `${panes.centerWidth}px`, background: 'var(--bg-app)' }}
            >
              {/* Convo Header */}
              <div
                className="px-3.5 py-2.5 border-b flex items-center justify-between gap-2 shrink-0"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
              >
                <div className="flex items-center gap-1.5 min-w-0">
                  <Sparkles size={13} style={{ color: 'var(--accent)' }} className="shrink-0" />
                  <span className="text-[11px] font-semibold truncate">
                    {creatingNew ? 'New Skill Convo' : `Architect: ${name || selectedRecord?.name || 'Skill'}`}
                  </span>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <span
                    className="text-[9px] px-1.5 py-0.5 rounded-full border"
                    style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                  >
                    {activeAgentName || 'agy'}
                  </span>
                  {convoMessages.length > 0 && (
                    <button
                      type="button"
                      disabled={sendingConvo}
                      onClick={() => onClearThread(activeThreadKey)}
                      className="p-1 rounded-md border hover:bg-white/5 cursor-pointer disabled:opacity-45"
                      style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                      title="Clear conversation thread (Recycle Bin)"
                    >
                      <Eraser size={11} />
                    </button>
                  )}
                </div>
              </div>

              {/* Explicit Opt-In Session Analysis Action Bar */}
              <div
                className="px-3 py-2 border-b flex items-center justify-between gap-2 shrink-0"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
              >
                {creatingNew ? (
                  <button
                    type="button"
                    disabled={sendingConvo || totalStudioSessions === 0}
                    onClick={() =>
                      runConvoTurn(
                        'discover_sessions',
                        'Review my recent AI Studio & Brainstorm sessions via skill-author harvest gates and recommend reusable skills or tweaks.'
                      )
                    }
                    className="w-full py-1.5 px-2.5 rounded-lg border border-amber-400/40 bg-amber-500/10 text-amber-200 text-[10px] font-medium flex items-center justify-center gap-1.5 hover:bg-amber-500/20 cursor-pointer disabled:opacity-40"
                    title="Opt-in scan of past AI Studio sessions to discover repeating workflows using skill-author's 3 harvest gates"
                  >
                    <History size={11} />
                    <span>
                      {totalStudioSessions > 0
                        ? `Recommend Skills from Past Sessions (${totalStudioSessions})`
                        : 'No Past Studio Sessions Yet'}
                    </span>
                  </button>
                ) : (
                  <button
                    type="button"
                    disabled={sendingConvo || (selectedRecord?.sessionCount ?? 0) === 0}
                    onClick={() =>
                      runConvoTurn(
                        'session_audit',
                        `Audit past "${selectedRecord?.name}" Studio sessions for user frustration, rewinds/flow changes, stops, or removed items, and suggest improvements.`
                      )
                    }
                    className="w-full py-1.5 px-2.5 rounded-lg border border-amber-400/40 bg-amber-500/10 text-amber-200 text-[10px] font-medium flex items-center justify-center gap-1.5 hover:bg-amber-500/20 cursor-pointer disabled:opacity-40"
                    title="Opt-in analysis: only reads past sessions with this skill when you click here"
                  >
                    <History size={11} />
                    <span>
                      {(selectedRecord?.sessionCount ?? 0) > 0
                        ? `Analyze Past Sessions (${selectedRecord?.sessionCount})`
                        : 'No Matching Sessions Yet'}
                    </span>
                  </button>
                )}
              </div>

              {/* Conversation Transcript Scroll Area */}
              <div className="flex-1 min-h-0 overflow-y-auto p-3 space-y-3 select-text">
                {convoMessages.length === 0 && (
                  <div
                    className="rounded-xl border border-dashed p-3.5 space-y-2 text-[11px]"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                  >
                    <div className="font-semibold flex items-center gap-1.5">
                      <MessageSquare size={12} style={{ color: 'var(--accent)' }} />
                      <span>Discuss First, Edit When Ready</span>
                    </div>
                    <p className="leading-relaxed text-[10px]" style={{ color: 'var(--text-muted)' }}>
                      Ask questions, brainstorm changes, check overlap against existing skills, or inspect registered AI layouts before modifying{' '}
                      <span className="font-mono">SKILL.md</span>.
                    </p>
                    <p className="leading-relaxed text-[10px]" style={{ color: 'var(--text-muted)' }}>
                      Past AI Studio sessions are <strong>never read automatically</strong> — use the opt-in button above if you want the Architect to mine session friction or recommend new skills.
                    </p>
                  </div>
                )}

                {convoMessages.map((msg) => (
                  <div key={msg.id} className="space-y-2">
                    {msg.role === 'user' ? (
                      <div className="flex justify-end">
                        <div
                          className="max-w-[90%] rounded-xl rounded-br-sm px-3 py-2 text-[11px] leading-relaxed border"
                          style={{
                            borderColor: 'var(--accent)',
                            background: 'var(--accent-soft)',
                          }}
                        >
                          <div className="text-[9px] uppercase tracking-wider opacity-70 mb-0.5">
                            {msg.mode === 'session_audit'
                              ? 'Opt-In Session Audit'
                              : msg.mode === 'discover_sessions'
                                ? 'Opt-In Session Discovery'
                                : msg.mode === 'draft'
                                  ? 'Request Draft'
                                  : 'Discussion'}
                          </div>
                          <div>{msg.text}</div>
                        </div>
                      </div>
                    ) : (
                      <div
                        className="rounded-xl rounded-tl-sm border p-3 space-y-2.5"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                      >
                        <MarkdownRenderer
                          content={msg.text}
                          compact
                          onOpenExternalUrl={onOpenExternalUrl}
                        />

                        {/* Session Audit Findings */}
                        {msg.sessionFindings && msg.sessionFindings.length > 0 && (
                          <div className="space-y-1.5 pt-1 border-t" style={{ borderColor: 'var(--border-main)' }}>
                            <div className="text-[9px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                              Observed Session Signals ({msg.sessionFindings.length})
                            </div>
                            {msg.sessionFindings.map((f, fi) => (
                              <div
                                key={`${f.sessionId}-${fi}`}
                                className="rounded-lg border p-2 space-y-1 text-[10px]"
                                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                              >
                                <div className="flex items-center justify-between gap-1.5">
                                  <span className="font-semibold truncate">{f.sessionTitle || f.sessionId}</span>
                                  <span
                                    className={`text-[8px] px-1.5 py-0.5 rounded-full border shrink-0 uppercase ${signalBadgeStyle(f.signalType)}`}
                                  >
                                    {f.signalType.replace('_', ' ')}
                                  </span>
                                </div>
                                <div style={{ color: 'var(--text-muted)' }}>{f.evidence}</div>
                                {f.recommendation && (
                                  <div className="text-emerald-300/90">Fix: {f.recommendation}</div>
                                )}
                              </div>
                            ))}
                          </div>
                        )}

                        {/* Actionable Skill Recommendations */}
                        {msg.recommendations && msg.recommendations.length > 0 && (
                          <div className="space-y-1.5 pt-1 border-t" style={{ borderColor: 'var(--border-main)' }}>
                            <div className="text-[9px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                              Recommendations
                            </div>
                            {msg.recommendations.map((rec) => (
                              <div
                                key={rec.id}
                                className="rounded-lg border p-2 space-y-1 text-[10px]"
                                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                              >
                                <div className="flex items-center justify-between gap-1.5">
                                  <span className="font-semibold">{rec.title}</span>
                                  <span className="text-[8px] px-1.5 py-0.5 rounded border border-purple-400/35 bg-purple-500/15 text-purple-200 shrink-0">
                                    {rec.suggestedAction}
                                  </span>
                                </div>
                                {rec.rationale && (
                                  <div style={{ color: 'var(--text-muted)' }}>{rec.rationale}</div>
                                )}
                                <button
                                  type="button"
                                  disabled={sendingConvo}
                                  onClick={() => handleDraftRecommendation(rec)}
                                  className="mt-1 inline-flex items-center gap-1 px-2 py-1 rounded-md border border-sky-400/40 bg-sky-500/15 text-sky-200 text-[10px] font-medium hover:bg-sky-500/25 cursor-pointer disabled:opacity-45"
                                >
                                  <Sparkles size={10} />
                                  Draft This in Convo
                                </button>
                              </div>
                            ))}
                          </div>
                        )}

                        {/* Proposed Draft Card (Apply to Editor on demand) */}
                        {msg.draft && (
                          <div
                            className="rounded-xl border p-2.5 space-y-2"
                            style={{ borderColor: 'var(--accent)', background: 'var(--bg-app)' }}
                          >
                            <div className="flex items-center justify-between gap-2">
                              <span className="text-[11px] font-semibold truncate">{msg.draft.name}</span>
                              <span className="text-[9px] px-1.5 py-0.5 rounded-full bg-sky-500/20 text-sky-300 shrink-0">
                                {msg.draft.recommendedLayoutId}
                              </span>
                            </div>
                            {msg.draft.layoutRationale && (
                              <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                                <span className="text-sky-300 font-medium">Layout fit: </span>
                                {msg.draft.layoutRationale}
                              </div>
                            )}
                            {msg.draft.phases && msg.draft.phases.length > 0 && (
                              <div className="flex flex-wrap gap-1">
                                {msg.draft.phases.map((p, idx) => (
                                  <span
                                    key={p.id}
                                    className="text-[9px] px-1.5 py-0.5 rounded border"
                                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                                  >
                                    {idx + 1}. {p.title}
                                  </span>
                                ))}
                              </div>
                            )}
                            <button
                              type="button"
                              onClick={() => applyDraftToEditor(msg.id, msg.draft!)}
                              className={`w-full py-1.5 rounded-lg border text-[10px] font-medium cursor-pointer flex items-center justify-center gap-1 ${
                                msg.draftApplied
                                  ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300'
                                  : 'border-emerald-500/50 bg-emerald-500/20 text-emerald-200 hover:bg-emerald-500/30'
                              }`}
                            >
                              <Check size={11} />
                              {msg.draftApplied ? 'Applied to Editor (Re-apply)' : 'Apply Draft to Editor'}
                            </button>
                          </div>
                        )}
                      </div>
                    )}
                  </div>
                ))}
                <div ref={convoBottomRef} />
              </div>

              {/* Conversation Composer */}
              <div
                className="p-2.5 border-t space-y-2 shrink-0"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
              >
                <div className="flex items-center justify-between gap-1.5">
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      onClick={() => setComposeMode('chat')}
                      className={`px-2 py-0.5 rounded-md text-[10px] border cursor-pointer ${
                        composeMode === 'chat'
                          ? 'border-sky-400/50 bg-sky-500/15 text-sky-200 font-medium'
                          : 'opacity-70 hover:opacity-100'
                      }`}
                      style={composeMode !== 'chat' ? { borderColor: 'var(--border-main)' } : undefined}
                      title="Discuss ideas, ask questions, or compare overlap before editing SKILL.md"
                    >
                      Ask / Discuss
                    </button>
                    <button
                      type="button"
                      onClick={() => setComposeMode('draft')}
                      className={`px-2 py-0.5 rounded-md text-[10px] border cursor-pointer ${
                        composeMode === 'draft'
                          ? 'border-purple-400/50 bg-purple-500/15 text-purple-200 font-medium'
                          : 'opacity-70 hover:opacity-100'
                      }`}
                      style={composeMode !== 'draft' ? { borderColor: 'var(--border-main)' } : undefined}
                      title="Generate a concrete proposed SKILL.md draft + layout recommendation"
                    >
                      Draft Changes
                    </button>
                  </div>

                  <select
                    value={aiPrefLayout}
                    onChange={(e) => setAiPrefLayout(e.target.value)}
                    className="max-w-[135px] rounded-md border px-1.5 py-0.5 text-[10px] outline-none truncate"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    title="Optional preferred AI layout"
                  >
                    <option value="">Auto Layout</option>
                    {layouts.map((l) => (
                      <option key={l.id} value={l.id}>
                        {l.name}
                      </option>
                    ))}
                  </select>
                </div>

                <div className="flex items-end gap-1.5">
                  <textarea
                    rows={3}
                    disabled={sendingConvo}
                    value={chatInput}
                    onChange={(e) => setChatInput(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && !e.shiftKey) {
                        e.preventDefault();
                        if (!sendingConvo && chatInput.trim()) {
                          runConvoTurn(composeMode, chatInput);
                        }
                      }
                    }}
                    placeholder={
                      composeMode === 'chat'
                        ? 'Ask about flow, check overlap, or discuss tweaks before drafting... (Enter to send)'
                        : 'Describe the exact SKILL.md draft or rewrite to generate... (Enter to send)'
                    }
                    className="flex-1 rounded-xl border p-2 text-[11px] resize-none outline-none"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  />
                  <button
                    type="button"
                    disabled={sendingConvo || !chatInput.trim()}
                    onClick={() => runConvoTurn(composeMode, chatInput)}
                    className="p-2.5 rounded-xl text-white hover:opacity-90 cursor-pointer disabled:opacity-45 shrink-0"
                    style={{ background: 'var(--accent)' }}
                    title="Send message"
                  >
                    <Send size={13} />
                  </button>
                </div>
              </div>
            </div>

            {/* Center Resizer Handle */}
            <div
              onMouseDown={startDragCenter}
              onDoubleClick={() => setPanes((p) => ({ ...p, centerWidth: 375 }))}
              className="w-1.5 shrink-0 cursor-col-resize hover:bg-sky-400/40 active:bg-sky-400/60 transition-colors border-l"
              style={{ borderColor: 'var(--border-main)', background: 'transparent' }}
              title="Drag to resize Architect Convo (double-click to reset)"
            />
          </>
        )}

        {/* RIGHT COLUMN: Live Skill & Workflow Editor */}
        <div
          className={`flex-1 min-w-0 flex flex-col min-h-0 ${!copilotOpen ? 'border-l' : ''}`}
          style={{
            background: 'var(--bg-app)',
            borderColor: !copilotOpen ? 'var(--border-main)' : undefined,
          }}
        >
          {/* Editor Header Toolbar */}
          <div
            className="px-4 py-2.5 border-b flex flex-wrap items-center justify-between gap-2 shrink-0"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
          >
            <div className="flex items-center gap-2 min-w-0">
              <span className="text-xs font-semibold truncate">
                {creatingNew ? name || 'New Custom Skill' : name || selectedRecord?.name}
              </span>
              <span
                className={`text-[9px] px-2 py-0.5 rounded-full border font-medium ${
                  kind === 'builtin'
                    ? selectedRecord?.isCustomized
                      ? 'border-amber-400/40 bg-amber-500/15 text-amber-300'
                      : 'border-sky-400/30 bg-sky-500/10 text-sky-300'
                    : kind === 'external'
                      ? 'border-purple-400/40 bg-purple-500/15 text-purple-300'
                      : 'border-emerald-400/40 bg-emerald-500/15 text-emerald-300'
                }`}
              >
                {kind === 'builtin'
                  ? selectedRecord?.isCustomized
                    ? 'Built-In (Customized Override)'
                    : 'Built-In Default'
                  : kind === 'external'
                    ? 'External Agent Skill'
                    : 'Custom Studio Skill'}
              </span>
              {dirty && <span className="text-[10px] text-amber-300">· Unsaved</span>}
            </div>

            <div className="flex items-center gap-1.5 flex-wrap">
              {kind === 'external' && selectedRecord && (
                <button
                  type="button"
                  onClick={() =>
                    guardUnsaved(() => {
                      startNewSkillNow(
                        selectedRecord.markdown,
                        selectedRecord.slug,
                        selectedRecord.name,
                        selectedRecord.description || ''
                      );
                      setFeedback('Forked external skill into Custom Studio Skill — pick an AI Layout and Save.');
                    })
                  }
                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border text-[11px] hover:bg-white/5 cursor-pointer"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                  title="Fork into Custom Studio Skill to bind an AI Studio layout"
                >
                  <Copy size={11} />
                  Fork to Studio
                </button>
              )}

              {!creatingNew && selectedRecord && layoutId === 'studio-3pane' && kind !== 'external' && (
                <button
                  type="button"
                  disabled={dirty || busy}
                  onClick={() =>
                    onTestInStudio(
                      kind === 'custom'
                        ? selectedRecord.workflow?.id || `custom:${selectedRecord.slug}`
                        : selectedRecord.key.replace(/^shortflow-/, ''),
                      name || selectedRecord.name
                    )
                  }
                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border border-sky-400/40 bg-sky-500/15 text-sky-200 text-[11px] font-medium hover:bg-sky-500/25 cursor-pointer disabled:opacity-45"
                  title="Launch this workflow directly in AI Studio"
                >
                  <Play size={11} />
                  Open in AI Studio
                </button>
              )}

              {!creatingNew && selectedRecord && kind !== 'external' && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={async () => {
                    setBusy(true);
                    try {
                      await onSyncToAgent(selectedRecord.key);
                      setFeedback(`Synced "${selectedRecord.slug}" to agent skills directory.`);
                    } catch (e: any) {
                      setErrorMsg(e?.message || String(e));
                    } finally {
                      setBusy(false);
                    }
                  }}
                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border text-[11px] hover:bg-white/5 cursor-pointer disabled:opacity-45"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                  title="Sync active SKILL.md to ~/.gemini/config/skills"
                >
                  {selectedRecord.agentSynced ? (
                    <CheckCircle2 size={11} className="text-emerald-400" />
                  ) : (
                    <UploadCloud size={11} />
                  )}
                  <span>{selectedRecord.agentSynced ? 'Synced' : 'Sync Agent'}</span>
                </button>
              )}

              {!creatingNew && kind === 'builtin' && selectedRecord?.isCustomized && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setConfirmResetKey(selectedRecord.key)}
                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border border-amber-500/40 text-amber-300 text-[11px] hover:bg-amber-500/10 cursor-pointer"
                  title="Reset to Built-In Default (moves override to Recycle Bin)"
                >
                  <RotateCcw size={11} />
                  Reset Default
                </button>
              )}

              {!creatingNew && kind === 'custom' && selectedRecord && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setConfirmDeleteSlug(selectedRecord.slug)}
                  className="p-1.5 rounded-lg border border-rose-500/35 text-rose-300 hover:bg-rose-500/15 cursor-pointer"
                  title="Delete Custom Skill (Recycle Bin)"
                >
                  <Trash2 size={12} />
                </button>
              )}

              <button
                type="button"
                disabled={busy || !markdown.trim()}
                onClick={() => handleSave(false)}
                className="inline-flex items-center gap-1 px-3 py-1 rounded-lg border text-[11px] font-medium hover:bg-white/5 cursor-pointer disabled:opacity-45"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
              >
                <Save size={11} />
                Save
              </button>

              {kind !== 'external' && (
                <button
                  type="button"
                  disabled={busy || !markdown.trim()}
                  onClick={() => handleSave(true)}
                  className="inline-flex items-center gap-1 px-3 py-1 rounded-lg text-[11px] font-medium text-white hover:opacity-90 cursor-pointer disabled:opacity-45"
                  style={{ background: 'var(--accent)' }}
                  title="Save customization AND update ~/.gemini/config/skills immediately"
                >
                  <Check size={11} />
                  Save &amp; Sync
                </button>
              )}
            </div>
          </div>

          {(feedback || errorMsg) && (
            <div
              className="mx-4 mt-2.5 px-3 py-1.5 rounded-lg border text-[11px] flex items-center justify-between gap-2 shrink-0"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            >
              <span className={errorMsg ? 'text-rose-300' : 'text-emerald-300'}>
                {errorMsg || feedback}
              </span>
              <button
                type="button"
                onClick={() => {
                  setFeedback('');
                  setErrorMsg('');
                }}
                className="opacity-60 hover:opacity-100 cursor-pointer"
              >
                <X size={11} />
              </button>
            </div>
          )}

          {/* Workflow & AI Layout Binding Card */}
          <div
            className="mx-4 mt-3 rounded-xl border overflow-hidden shrink-0"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
          >
            <button
              type="button"
              onClick={() => setLayoutCardOpen((o) => !o)}
              className="w-full px-3.5 py-2 flex items-center justify-between text-[11px] font-semibold cursor-pointer"
              style={{
                background: 'var(--bg-sidebar)',
                borderBottom: layoutCardOpen ? '1px solid var(--border-main)' : 'none',
              }}
            >
              <span className="flex items-center gap-1.5">
                {layoutCardOpen ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                AI Layout &amp; Workflow Binding
                {activeLayoutSpec && (
                  <span className="text-[10px] font-normal px-2 py-0.5 rounded-full bg-sky-500/15 text-sky-300">
                    {activeLayoutSpec.name}
                  </span>
                )}
              </span>
              <span className="text-[10px] font-normal" style={{ color: 'var(--text-muted)' }}>
                {kind === 'builtin' ? 'Built-in metadata locked' : 'Controls how this skill runs in ShortFlow'}
              </span>
            </button>

            {layoutCardOpen && (
              <div className="p-3 space-y-2.5 select-text">
                <div className="grid grid-cols-1 md:grid-cols-3 gap-2">
                  <div>
                    <label className="text-[10px] block mb-1" style={{ color: 'var(--text-muted)' }}>
                      Display Name
                    </label>
                    <input
                      type="text"
                      disabled={kind !== 'custom'}
                      value={name}
                      onChange={(e) => {
                        setName(e.target.value);
                        setDirty(true);
                      }}
                      className="w-full rounded-lg border px-2.5 py-1 text-[11px] outline-none disabled:opacity-60"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </div>
                  <div>
                    <label className="text-[10px] block mb-1" style={{ color: 'var(--text-muted)' }}>
                      Folder Slug
                    </label>
                    <input
                      type="text"
                      disabled={!creatingNew}
                      value={slug}
                      onChange={(e) => {
                        setSlug(e.target.value);
                        setDirty(true);
                      }}
                      className="w-full rounded-lg border px-2.5 py-1 text-[11px] font-mono outline-none disabled:opacity-60"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </div>
                  <div>
                    <label className="text-[10px] block mb-1" style={{ color: 'var(--text-muted)' }}>
                      Target AI Layout
                    </label>
                    <select
                      disabled={kind !== 'custom'}
                      value={layoutId}
                      onChange={(e) => {
                        setLayoutId(e.target.value);
                        setDirty(true);
                      }}
                      className="w-full rounded-lg border px-2.5 py-1 text-[11px] outline-none disabled:opacity-60"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    >
                      {layouts.map((l) => (
                        <option key={l.id} value={l.id}>
                          {l.name}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>

                {kind === 'custom' && (
                  <div>
                    <label className="text-[10px] block mb-1" style={{ color: 'var(--text-muted)' }}>
                      Workflow Description
                    </label>
                    <input
                      type="text"
                      value={description}
                      onChange={(e) => {
                        setDescription(e.target.value);
                        setDirty(true);
                      }}
                      placeholder="Short 1-sentence description shown in AI Studio & Skill Browser..."
                      className="w-full rounded-lg border px-2.5 py-1 text-[11px] outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </div>
                )}

                {kind === 'custom' && layoutId === 'studio-3pane' && (
                  <div className="grid grid-cols-1 md:grid-cols-3 gap-2">
                    <div>
                      <label className="text-[10px] block mb-1" style={{ color: 'var(--text-muted)' }}>
                        Badge
                      </label>
                      <input
                        type="text"
                        value={badge}
                        onChange={(e) => {
                          setBadge(e.target.value);
                          setDirty(true);
                        }}
                        placeholder="Custom"
                        className="w-full rounded-lg border px-2.5 py-1 text-[11px] outline-none"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      />
                    </div>
                    <div>
                      <label className="text-[10px] block mb-1" style={{ color: 'var(--text-muted)' }}>
                        Starter Phases (comma-separated)
                      </label>
                      <input
                        type="text"
                        value={phasesText}
                        onChange={(e) => {
                          setPhasesText(e.target.value);
                          setDirty(true);
                        }}
                        placeholder="Discovery, Draft, Export"
                        className="w-full rounded-lg border px-2.5 py-1 text-[11px] outline-none"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      />
                    </div>
                    <div>
                      <label className="text-[10px] block mb-1" style={{ color: 'var(--text-muted)' }}>
                        Starter Question
                      </label>
                      <input
                        type="text"
                        value={starterPrompt}
                        onChange={(e) => {
                          setStarterPrompt(e.target.value);
                          setDirty(true);
                        }}
                        placeholder="What are we working on today?"
                        className="w-full rounded-lg border px-2.5 py-1 text-[11px] outline-none"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      />
                    </div>
                  </div>
                )}
              </div>
            )}
          </div>

          {/* Markdown Editor / Preview / Diff Tabs */}
          <div className="px-4 pt-3 flex items-center justify-between gap-2 shrink-0">
            <div className="flex items-center gap-1 text-[11px]">
              <button
                type="button"
                onClick={() => setEditorTab('edit')}
                className={`px-2.5 py-1 rounded-lg border cursor-pointer ${
                  editorTab === 'edit' ? 'border-sky-400/50 bg-sky-500/15 text-sky-200 font-medium' : 'opacity-70 hover:opacity-100'
                }`}
                style={editorTab !== 'edit' ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
              >
                SKILL.md Editor
              </button>
              <button
                type="button"
                onClick={() => setEditorTab('preview')}
                className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border cursor-pointer ${
                  editorTab === 'preview' ? 'border-sky-400/50 bg-sky-500/15 text-sky-200 font-medium' : 'opacity-70 hover:opacity-100'
                }`}
                style={editorTab !== 'preview' ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
              >
                <Eye size={11} /> Preview
              </button>
              {kind === 'builtin' && selectedRecord?.builtinDefaultMarkdown && (
                <button
                  type="button"
                  onClick={() => setEditorTab('diff')}
                  className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border cursor-pointer ${
                    editorTab === 'diff' ? 'border-amber-400/50 bg-amber-500/15 text-amber-200 font-medium' : 'opacity-70 hover:opacity-100'
                  }`}
                  style={editorTab !== 'diff' ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                >
                  <GitCompare size={11} /> Diff vs Built-In
                </button>
              )}
            </div>

            {selectedRecord?.filePath && !creatingNew && (
              <span className="text-[10px] font-mono truncate max-w-[360px]" style={{ color: 'var(--text-muted)' }} title={selectedRecord.filePath}>
                {selectedRecord.filePath}
              </span>
            )}
          </div>

          <div className="flex-1 min-h-0 p-4 pt-2 flex flex-col select-text">
            {editorTab === 'edit' && (
              <textarea
                value={markdown}
                onChange={(e) => {
                  setMarkdown(e.target.value);
                  setDirty(true);
                }}
                onKeyDown={(e) => {
                  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
                    e.preventDefault();
                    handleSave(false);
                  }
                }}
                spellCheck={false}
                className="flex-1 w-full rounded-xl border p-3.5 text-xs font-mono leading-relaxed outline-none resize-none"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              />
            )}

            {editorTab === 'preview' && (
              <div
                className="flex-1 overflow-y-auto rounded-xl border p-4"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                <MarkdownRenderer
                  content={markdown}
                  onOpenExternalUrl={onOpenExternalUrl}
                />
              </div>
            )}

            {editorTab === 'diff' && (
              <div
                className="flex-1 overflow-y-auto rounded-xl border p-3 font-mono text-[11px] space-y-0.5"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                {diffLines.map((ln, i) => (
                  <div
                    key={i}
                    className={`px-2 py-0.5 rounded whitespace-pre-wrap ${
                      ln.kind === 'add'
                        ? 'bg-emerald-500/15 text-emerald-300'
                        : ln.kind === 'del'
                          ? 'bg-rose-500/15 text-rose-300'
                          : 'opacity-70'
                    }`}
                  >
                    {ln.kind === 'add' ? '+ ' : ln.kind === 'del' ? '- ' : '  '}
                    {ln.text}
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Confirm Unsaved Changes Modal */}
      {pendingNavAction && (
        <div
          className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4"
          onClick={() => setPendingNavAction(null)}
        >
          <div
            className="w-full max-w-sm rounded-2xl border p-4 space-y-3 shadow-2xl"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start gap-2.5">
              <AlertTriangle size={16} className="text-amber-400 shrink-0 mt-0.5" />
              <div className="space-y-1">
                <div className="text-xs font-semibold">Unsaved Changes in Editor</div>
                <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                  You have unsaved edits in <span className="font-semibold text-white">{name || slug}</span>. Save before switching or discard them?
                </p>
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setPendingNavAction(null)}
                className="px-3 py-1.5 rounded-lg border text-xs cursor-pointer"
                style={{ borderColor: 'var(--border-main)' }}
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={() => {
                  const fn = pendingNavAction;
                  setPendingNavAction(null);
                  setDirty(false);
                  fn();
                }}
                className="px-3 py-1.5 rounded-lg border border-rose-500/40 text-rose-300 text-xs hover:bg-rose-500/10 cursor-pointer"
              >
                Discard
              </button>
              <button
                type="button"
                onClick={async () => {
                  const fn = pendingNavAction;
                  const ok = await handleSave(false);
                  if (ok) {
                    setPendingNavAction(null);
                    fn();
                  }
                }}
                className="px-3.5 py-1.5 rounded-lg text-white text-xs font-semibold cursor-pointer"
                style={{ background: 'var(--accent)' }}
              >
                Save &amp; Switch
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Confirm Reset Built-In Modal */}
      {confirmResetKey && (
        <div
          className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4"
          onClick={() => setConfirmResetKey('')}
        >
          <div
            className="w-full max-w-sm rounded-2xl border p-4 space-y-3 shadow-2xl"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start gap-2.5">
              <AlertTriangle size={16} className="text-amber-400 shrink-0 mt-0.5" />
              <div className="space-y-1">
                <div className="text-xs font-semibold">Reset Built-In Skill to Default?</div>
                <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                  Moves your custom override for <span className="font-mono text-white">{confirmResetKey}</span> to Windows Recycle Bin and restores the built-in default version.
                </p>
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setConfirmResetKey('')}
                className="px-3 py-1.5 rounded-lg border text-xs cursor-pointer"
                style={{ borderColor: 'var(--border-main)' }}
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={async () => {
                  const key = confirmResetKey;
                  setConfirmResetKey('');
                  const next = await onResetBuiltin(key, true);
                  const restored = next.skills.find((s) => s.key === key);
                  if (restored) applyRecordNow(restored);
                  setFeedback(`Reset "${key}" to built-in default.`);
                }}
                className="px-3.5 py-1.5 rounded-lg bg-amber-500 text-black text-xs font-semibold cursor-pointer"
              >
                Reset to Default
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Confirm Delete Custom Skill Modal */}
      {confirmDeleteSlug && (
        <div
          className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4"
          onClick={() => setConfirmDeleteSlug('')}
        >
          <div
            className="w-full max-w-sm rounded-2xl border p-4 space-y-3 shadow-2xl"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start gap-2.5">
              <AlertTriangle size={16} className="text-rose-400 shrink-0 mt-0.5" />
              <div className="space-y-1">
                <div className="text-xs font-semibold">Delete Custom Skill?</div>
                <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                  Moves custom skill folder <span className="font-mono text-white">{confirmDeleteSlug}</span> to Windows Recycle Bin and removes it from AI Studio workflows.
                </p>
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setConfirmDeleteSlug('')}
                className="px-3 py-1.5 rounded-lg border text-xs cursor-pointer"
                style={{ borderColor: 'var(--border-main)' }}
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={async () => {
                  const sl = confirmDeleteSlug;
                  setConfirmDeleteSlug('');
                  const next = await onDeleteCustom(sl);
                  if (next.skills.length > 0) applyRecordNow(next.skills[0]);
                  setFeedback(`Deleted custom skill "${sl}" (Recycle Bin).`);
                }}
                className="px-3.5 py-1.5 rounded-lg bg-rose-600 text-white text-xs font-medium cursor-pointer"
              >
                Move to Recycle Bin
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
