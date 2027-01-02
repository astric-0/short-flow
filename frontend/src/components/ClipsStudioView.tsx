import { useEffect, useMemo, useRef, useState } from 'react';
import {
  CheckCircle2,
  CheckSquare,
  ChevronRight,
  Clapperboard,
  Download,
  FolderOpen,
  FolderPlus,
  History,
  Loader2,
  MessageSquare,
  Minus,
  Play,
  Plus,
  RefreshCw,
  Send,
  Sparkles,
  Square,
  Subtitles,
  Trash2,
  X,
} from 'lucide-react';
import { api, onWailsEvent } from '../api';
import { ClipsCaptionsTab } from './ClipsCaptionsTab';
import { ClipsDownloadsTab } from './ClipsDownloadsTab';
import { FolderMappingCard } from './FolderMappingCard';
import { fmtTime, parseTimeInput, YouTubeClipPlayer } from './YouTubeClipPlayer';
import { SyncPageHeader } from './SyncSharedBars';
import type {
  ClipCaptionLine,
  ClipDownloadState,
  ClipItem,
  ClipProject,
  ClipsScanState,
  DriveItem,
  TaskItem,
} from '../types';

interface ClipsStudioViewProps {
  scan: ClipsScanState;
  driveConnected: boolean;
  tasks: TaskItem[];
  onRefreshScan: () => Promise<void>;
  onPickLocalDir: () => Promise<void>;
  onSaveConfig: (localDir: string, driveFolderId: string, driveFolderName: string) => Promise<void>;
  onBrowseFolders: (parentId: string) => Promise<DriveItem[]>;
  onCreateDriveFolder: (parentId: string, name: string) => Promise<DriveItem>;
  onOpenExternalUrl: (url: string) => Promise<void>;
  onCancelTask: (taskId: string) => void;
  onJumpToSetup: () => void;
}

const LAYOUT_KEY = 'shortflow.clips.layout.v2';

interface LayoutPrefs {
  chatPct: number;
  videosPct: number;
  playerH: number;
}

function loadLayout(): LayoutPrefs {
  try {
    const raw = localStorage.getItem(LAYOUT_KEY);
    if (raw) {
      const p = JSON.parse(raw);
      return {
        chatPct: Math.max(25, Math.min(58, Number(p.chatPct) || 40)),
        videosPct: Math.max(15, Math.min(35, Number(p.videosPct) || 23)),
        playerH: Math.max(240, Math.min(520, Number(p.playerH) || 330)),
      };
    }
  } catch {
    // ignore storage errors
  }
  return { chatPct: 40, videosPct: 23, playerH: 330 };
}

const VERIFY_CLS: Record<string, string> = {
  verified: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30',
  sarcasm_or_meme: 'bg-purple-500/15 text-purple-300 border-purple-500/30',
  false_claim: 'bg-rose-500/15 text-rose-300 border-rose-500/30',
  unverified: 'bg-amber-500/15 text-amber-300 border-amber-500/30',
};

const STARTER_CHIPS = [
  'Analyze added streams for Shorts',
  'Verify comment timestamps against audio',
  'Plan a 5-min highlight compilation',
  'List viewer ideas from comments',
];

function InlineTimeInput({
  seconds,
  onCommit,
  title,
}: {
  seconds: number;
  onCommit: (nextSec: number) => void;
  title: string;
}) {
  const [draft, setDraft] = useState(fmtTime(seconds));
  const [editing, setEditing] = useState(false);

  useEffect(() => {
    if (!editing) setDraft(fmtTime(seconds));
  }, [seconds, editing]);

  const commit = () => {
    setEditing(false);
    const parsed = parseTimeInput(draft);
    if (parsed !== null && Math.abs(parsed - seconds) >= 0.5) {
      onCommit(parsed);
    } else {
      setDraft(fmtTime(seconds));
    }
  };

  return (
    <input
      type="text"
      value={draft}
      title={title}
      onFocus={() => setEditing(true)}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => {
        if (e.key === 'Enter') {
          e.currentTarget.blur();
        } else if (e.key === 'Escape') {
          setDraft(fmtTime(seconds));
          setEditing(false);
          e.currentTarget.blur();
        }
      }}
      className="w-[54px] px-1 py-0.5 rounded border text-center font-mono text-[9px] text-sky-300 outline-none focus:border-sky-400"
      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
    />
  );
}

function ChatBubble({ text, role }: { text: string; role: string }) {
  const [expanded, setExpanded] = useState(false);
  const isLong = text.length > 320;
  const shown = !isLong || expanded ? text : `${text.slice(0, 320).trimEnd()}…`;
  return (
    <div
      className={`rounded-xl border px-3 py-2 text-[11px] leading-relaxed whitespace-pre-wrap break-words ${
        role === 'user'
          ? 'ml-6 border-sky-500/35 bg-sky-500/12'
          : role === 'system'
            ? 'text-[10px] opacity-80 border-dashed py-1.5 px-2.5'
            : 'mr-2'
      }`}
      style={
        role === 'assistant'
          ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' }
          : role === 'system'
            ? { borderColor: 'var(--border-main)' }
            : undefined
      }
    >
      {shown}
      {isLong && (
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          className="block mt-1 text-[10px] text-sky-300 hover:underline cursor-pointer"
        >
          {expanded ? 'Show less' : 'Show full message'}
        </button>
      )}
    </div>
  );
}

export function ClipsStudioView({
  scan,
  driveConnected,
  tasks,
  onRefreshScan,
  onPickLocalDir,
  onSaveConfig,
  onBrowseFolders,
  onCreateDriveFolder,
  onOpenExternalUrl,
  onCancelTask,
  onJumpToSetup,
}: ClipsStudioViewProps) {
  const [tab, setTab] = useState<'scout' | 'captions' | 'downloads'>('scout');
  const [dlState, setDlState] = useState<ClipDownloadState>({
    maxParallel: 1,
    defaultFragments: 2,
    defaultOutDir: '',
    defaultQuality: 'best',
    runningCount: 0,
    queuedCount: 0,
    completedCount: 0,
    failedCount: 0,
    items: [],
  });
  const [activeProject, setActiveProject] = useState<ClipProject | null>(null);
  const [focusVideoId, setFocusVideoId] = useState('');
  const [activeClipId, setActiveClipId] = useState('');
  const [selectedDownloadIds, setSelectedDownloadIds] = useState<Record<string, boolean>>({});
  const [paddingSec, setPaddingSec] = useState(1);

  const [newUrl, setNewUrl] = useState('');
  const [commentMode, setCommentMode] = useState<'smart' | 'all' | 'none'>('smart');
  const [chatInput, setChatInput] = useState('');
  const [selectedAnswers, setSelectedAnswers] = useState<Record<string, string[]>>({});
  const [followUps, setFollowUps] = useState<string[]>([]);
  const [busyMsg, setBusyMsg] = useState('');
  const [errMsg, setErrMsg] = useState('');
  const [seekSignal, setSeekSignal] = useState<{
    sec: number;
    nonce: number;
    mode?: 'local' | 'youtube';
    autoplay?: boolean;
  } | null>(null);

  const [projectsModalOpen, setProjectsModalOpen] = useState(false);
  const [newProjOpen, setNewProjOpen] = useState(false);
  const [newProjTitle, setNewProjTitle] = useState('');
  const [newProjGoal, setNewProjGoal] = useState('');
  const [manualClipOpen, setManualClipOpen] = useState(false);
  const [manualTitle, setManualTitle] = useState('');
  const [manualVideoId, setManualVideoId] = useState('');
  const [manualQuickUrl, setManualQuickUrl] = useState('');
  const [manualStartText, setManualStartText] = useState('00:00');
  const [manualEndText, setManualEndText] = useState('00:30');
  const [manualTagsText, setManualTagsText] = useState('');
  const [manualReason, setManualReason] = useState('');
  const [manualStatus, setManualStatus] = useState<'kept' | 'candidate'>('kept');
  const [manualQueueDownload, setManualQueueDownload] = useState(false);

  const [layout, setLayout] = useState<LayoutPrefs>(loadLayout);
  const splitContainerRef = useRef<HTMLDivElement | null>(null);
  const chatEndRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    try {
      localStorage.setItem(LAYOUT_KEY, JSON.stringify(layout));
    } catch {
      // ignore storage errors
    }
  }, [layout]);

  const startSplitDrag = (which: 'left' | 'mid' | 'player', e: React.MouseEvent) => {
    e.preventDefault();
    const startX = e.clientX;
    const startY = e.clientY;
    const init = layout;
    const rectW = splitContainerRef.current?.clientWidth || 1200;

    const onMove = (ev: MouseEvent) => {
      if (which === 'player') {
        const dy = startY - ev.clientY;
        setLayout((cur) => ({ ...cur, playerH: Math.max(220, Math.min(540, init.playerH + dy)) }));
        return;
      }
      const dPct = ((ev.clientX - startX) / rectW) * 100;
      if (which === 'left') {
        const nextChat = Math.max(25, Math.min(58, init.chatPct + dPct));
        setLayout((cur) => ({ ...cur, chatPct: nextChat }));
      } else {
        const maxVid = Math.max(15, 72 - init.chatPct);
        const nextVid = Math.max(15, Math.min(maxVid, init.videosPct + dPct));
        setLayout((cur) => ({ ...cur, videosPct: nextVid }));
      }
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  const activeTask = useMemo(
    () => (tasks ?? []).find((t) => t.status === 'running' && t.stage === 'clips'),
    [tasks]
  );
  const busy = Boolean(busyMsg) || Boolean(activeTask);

  useEffect(() => {
    api.getClipDownloads().then(setDlState).catch(() => {});
    const unsubDL = onWailsEvent<ClipDownloadState>('shortflow:clip-downloads', (st) => {
      if (st) setDlState(st);
    });
    const unsubProj = onWailsEvent<ClipProject>('shortflow:clips-project', (proj) => {
      if (!proj?.id) return;
      setActiveProject((cur) => (cur && cur.id === proj.id ? proj : cur));
    });
    return () => {
      if (typeof unsubDL === 'function') unsubDL();
      if (typeof unsubProj === 'function') unsubProj();
    };
  }, []);

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [activeProject?.chatLog?.length, activeProject?.pendingQuestions?.length]);

  useEffect(() => {
    if (!projectsModalOpen && !newProjOpen && !manualClipOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      if (manualClipOpen) setManualClipOpen(false);
      else if (newProjOpen) setNewProjOpen(false);
      else if (projectsModalOpen) setProjectsModalOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [projectsModalOpen, newProjOpen, manualClipOpen]);

  // Auto-select most recent local project once on mount if none is active.
  useEffect(() => {
    if (activeProject) return;
    const firstLocal = (scan.projects ?? []).find((p) => p.hasLocal);
    if (firstLocal) {
      openProject(firstLocal.id);
    }
  }, [scan.projects?.length]);

  // Ensure focusVideoId always stays aligned if videos exist and focusVideoId is missing/stale.
  useEffect(() => {
    const vids = activeProject?.videos ?? [];
    if (vids.length === 0) return;
    if (focusVideoId && focusVideoId !== '__all__' && !vids.some((v) => v.id === focusVideoId)) {
      setFocusVideoId(vids[0].id);
    }
    if (!focusVideoId) {
      setFocusVideoId(vids[0].id);
    }
  }, [activeProject?.videos, focusVideoId]);

  const openProject = async (idOrFolder: string, targetClipId?: string) => {
    setBusyMsg('Loading project...');
    setErrMsg('');
    try {
      const p = await api.loadClipProject(idOrFolder);
      setActiveProject(p);
      setFocusVideoId(p.videos?.[0]?.id || '__all__');
      setActiveClipId(targetClipId || p.clips?.[0]?.id || '');
      setSelectedDownloadIds({});
      setSelectedAnswers({});
      setFollowUps([]);
      setProjectsModalOpen(false);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  const handleCreateProject = async () => {
    if (!newProjTitle.trim()) return;
    setBusyMsg('Creating project...');
    setErrMsg('');
    try {
      const p = await api.createClipProject(newProjTitle.trim(), newProjGoal.trim());
      setActiveProject(p);
      setFocusVideoId('');
      setActiveClipId('');
      setSelectedAnswers({});
      setNewProjTitle('');
      setNewProjGoal('');
      setNewProjOpen(false);
      setProjectsModalOpen(false);
      await onRefreshScan();
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  const handlePullAndOpen = async (folderName: string) => {
    setBusyMsg(`Pulling ${folderName}...`);
    setErrMsg('');
    try {
      const res = await api.pullClipProject(folderName);
      if (res.failed > 0 && res.succeeded === 0) {
        setErrMsg(res.message);
        return;
      }
      await openProject(folderName);
      await onRefreshScan();
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  // Adds YouTube URL to project AND automatically fetches metadata, captions & comments right away.
  const handleAddVideo = async () => {
    if (!activeProject || !newUrl.trim()) return;
    const raw = newUrl.trim();
    setBusyMsg('Adding video to project...');
    setErrMsg('');
    try {
      const p = await api.addClipVideo(activeProject.id, raw, '');
      setActiveProject(p);
      const added = p.videos?.[p.videos.length - 1];
      setNewUrl('');
      if (added) {
        setFocusVideoId(added.id);
        setBusyMsg(`Fetching info & captions for ${added.id}...`);
        try {
          const ingested = await api.ingestClipVideo(p.id, added.id, commentMode, 500);
          setActiveProject(ingested);
        } catch (iErr: any) {
          setErrMsg(`Added video, but auto-fetch hit an error: ${iErr?.message || String(iErr)}`);
        }
      }
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  const handleIngestVideo = async (videoId: string) => {
    if (!activeProject) return;
    setBusyMsg('Fetching video info & captions...');
    setErrMsg('');
    try {
      const p = await api.ingestClipVideo(activeProject.id, videoId, commentMode, 500);
      setActiveProject(p);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  const handleSendChat = async (overrideMsg?: string) => {
    const msg = (overrideMsg ?? chatInput).trim();
    if (!activeProject || !msg) return;
    setChatInput('');
    setSelectedAnswers({});
    setBusyMsg('Clip Scout analyzing...');
    setErrMsg('');
    try {
      const vidArg = focusVideoId && focusVideoId !== '__all__' ? focusVideoId : '';
      const res = await api.runClipScoutTurn(activeProject.id, msg, vidArg);
      setActiveProject(res.project);
      setFollowUps(res.followUpPrompts ?? []);
      if (res.project.videos?.length && (!focusVideoId || focusVideoId === '__all__')) {
        setFocusVideoId(res.project.videos[0].id);
      }
      if (res.project.clips?.length && !activeClipId) {
        setActiveClipId(res.project.clips[0].id);
      }
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  const toggleQuestionOption = (qId: string, optLabel: string, multi?: boolean) => {
    setSelectedAnswers((prev) => {
      const cur = prev[qId] ?? [];
      if (!multi) return { ...prev, [qId]: cur[0] === optLabel ? [] : [optLabel] };
      return {
        ...prev,
        [qId]: cur.includes(optLabel) ? cur.filter((x) => x !== optLabel) : [...cur, optLabel],
      };
    });
  };

  const submitQuestionAnswers = () => {
    const qs = activeProject?.pendingQuestions ?? [];
    const lines: string[] = [];
    for (const q of qs) {
      const picks = selectedAnswers[q.id] ?? [];
      if (picks.length > 0) {
        lines.push(`${q.prompt} -> ${picks.join(', ')}`);
      }
    }
    const extra = chatInput.trim();
    if (extra) lines.push(extra);
    if (lines.length === 0) return;
    handleSendChat(lines.join('\n'));
  };

  const handleNudgeClip = async (clip: ClipItem, field: 'startSec' | 'endSec', delta: number) => {
    if (!activeProject) return;
    const next = { ...clip };
    if (field === 'startSec') {
      next.startSec = Math.max(0, next.startSec + delta);
      if (next.startSec >= next.endSec) next.endSec = next.startSec + 2;
    } else {
      next.endSec = Math.max(next.startSec + 2, next.endSec + delta);
    }
    try {
      const p = await api.upsertClipItem(activeProject.id, next);
      setActiveProject(p);
      setSeekSignal({ sec: next[field], nonce: Date.now(), mode: 'youtube', autoplay: false });
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    }
  };

  const handleAddManualClip = async () => {
    if (!activeProject) return;
    setBusyMsg('Adding clip to project...');
    setErrMsg('');
    try {
      let targetVid = manualVideoId;
      let curProj = activeProject;
      if (!targetVid && manualQuickUrl.trim()) {
        curProj = await api.addClipVideo(activeProject.id, manualQuickUrl.trim(), '');
        setActiveProject(curProj);
        const added = curProj.videos?.[curProj.videos.length - 1];
        targetVid = added?.id || '';
        setFocusVideoId(targetVid);
      }
      if (!targetVid) {
        setErrMsg('Choose a video or paste a YouTube URL first.');
        setBusyMsg('');
        return;
      }
      const startVal = parseTimeInput(manualStartText);
      const endVal = parseTimeInput(manualEndText);
      if (startVal === null || endVal === null) {
        setErrMsg('Use MM:SS or H:MM:SS timestamps (e.g. 14:22 or 1:51:15).');
        setBusyMsg('');
        return;
      }
      if (endVal <= startVal) {
        setErrMsg('End timestamp must be after start timestamp.');
        setBusyMsg('');
        return;
      }
      const tags = manualTagsText
        .split(',')
        .map((t) => t.trim())
        .filter(Boolean);
      const p = await api.upsertClipItem(curProj.id, {
        id: '',
        videoId: targetVid,
        title: manualTitle.trim() || `Clip ${fmtTime(startVal)}–${fmtTime(endVal)}`,
        startSec: Math.max(0, startVal),
        endSec: endVal,
        order: (curProj.clips?.length ?? 0) + 1,
        tags: tags.length > 0 ? tags : undefined,
        reason: manualReason.trim() || undefined,
        source: 'manual',
        status: manualStatus,
        captionStatus: 'none',
        verification: 'unverified',
        createdAt: '',
        updatedAt: '',
      });
      setActiveProject(p);
      const newest = p.clips?.[p.clips.length - 1];
      if (newest) {
        setActiveClipId(newest.id);
        if (manualQueueDownload) {
          const st = await api.enqueueProjectClipDownloads(p.id, [newest.id], paddingSec);
          setDlState(st);
        }
      }
      setManualClipOpen(false);
      setManualTitle('');
      setManualQuickUrl('');
      setManualTagsText('');
      setManualReason('');
      setManualStatus('kept');
      setManualQueueDownload(false);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  const handleDownloadClips = async (ids: string[]) => {
    if (!activeProject || ids.length === 0) return;
    setErrMsg('');
    try {
      const st = await api.enqueueProjectClipDownloads(activeProject.id, ids, paddingSec);
      setDlState(st);
      setSelectedDownloadIds({});
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    }
  };

  const handleGenerateCaptions = async (clipId: string, writeSrt = true) => {
    if (!activeProject) return;
    setBusyMsg('Generating captions...');
    setErrMsg('');
    try {
      const p = await api.generateClipCaptions(activeProject.id, clipId, writeSrt);
      setActiveProject(p);
      setActiveClipId(clipId);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  const handleGenerateBatchCaptions = async (projectId: string, clipIds: string[], writeSrt = true) => {
    if (!projectId || clipIds.length === 0) return;
    setBusyMsg(`Generating captions for ${clipIds.length} clip(s)...`);
    setErrMsg('');
    try {
      const p = await api.generateBatchClipCaptions(projectId, clipIds, writeSrt);
      if (p?.id) setActiveProject(p);
    } catch (e: any) {
      setErrMsg(e?.message || String(e));
    } finally {
      setBusyMsg('');
    }
  };

  const videos = activeProject?.videos ?? [];
  const allClips = activeProject?.clips ?? [];

  const clipCountByVideo = useMemo(() => {
    const map: Record<string, number> = {};
    for (const c of allClips) {
      map[c.videoId] = (map[c.videoId] ?? 0) + 1;
    }
    return map;
  }, [allClips]);

  const visibleClips = useMemo(() => {
    if (!focusVideoId || focusVideoId === '__all__') return allClips;
    return allClips.filter((c) => c.videoId === focusVideoId);
  }, [allClips, focusVideoId]);

  const activeClip = useMemo(
    () => allClips.find((c) => c.id === activeClipId) ?? visibleClips[0] ?? null,
    [allClips, activeClipId, visibleClips]
  );

  const focusedVideoObj = useMemo(
    () =>
      focusVideoId && focusVideoId !== '__all__'
        ? videos.find((v) => v.id === focusVideoId) ?? null
        : null,
    [videos, focusVideoId]
  );

  const playerVideoObj = useMemo(
    () => videos.find((v) => v.id === (activeClip?.videoId || focusedVideoObj?.id)) ?? null,
    [videos, activeClip, focusedVideoObj]
  );

  const checkedIds = Object.keys(selectedDownloadIds).filter((k) => selectedDownloadIds[k]);
  const totalKeptSec = visibleClips.reduce((acc, c) => acc + Math.max(0, c.endSec - c.startSec), 0);
  const hasSelectedAnswers = Object.values(selectedAnswers).some((arr) => arr.length > 0);
  const pulse = activeProject?.pulse;

  return (
    <div className="flex flex-col h-full min-h-0 overflow-hidden select-none text-xs">
      {/* Header */}
      <div
        className="px-3 py-2 border-b space-y-1.5 shrink-0"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
      >
        <SyncPageHeader
          icon={<Clapperboard size={18} />}
          title="Clips Studio"
          subtitle={
            activeProject
              ? `${activeProject.title} · ${videos.length} video(s) · ${allClips.length} clip(s)`
              : 'Analyze YouTube VODs (audio/captions/comments), save clips locally, and edit captions'
          }
          driveScanned={Boolean(scan.driveConnected)}
          refreshing={busy}
          rescanDisabled={busy}
          rescanTitle="Rescan: Refresh local and Drive Clip projects"
          onRescan={onRefreshScan}
          pullCount={scan.projects.filter((p) => !p.hasLocal && p.hasDrive).length}
          pullDisabled={!driveConnected || busy}
          pullTitle="Open Projects: Browse and pull Drive projects"
          onPull={() => setProjectsModalOpen(true)}
          pushCount={activeProject && driveConnected ? 1 : 0}
          pushDisabled={!activeProject || !driveConnected || !scan.driveFolderId || busy}
          pushTitle="Push Active Project: Sync session.json, videos/, and captions/ to Drive (cache/ excluded)"
          onPush={async () => {
            if (!activeProject) return;
            setBusyMsg('Syncing project to Drive...');
            try {
              const res = await api.pushClipProject(activeProject.id);
              if (res.failed > 0) setErrMsg(res.message);
              await onRefreshScan();
            } catch (e: any) {
              setErrMsg(e?.message || String(e));
            } finally {
              setBusyMsg('');
            }
          }}
          secondaryActions={
            <>
              <button
                type="button"
                onClick={() => setProjectsModalOpen(true)}
                className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 cursor-pointer"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                title="Projects: Open a previous project (restores chat session & context)"
              >
                <History size={12} />
                <span className="tabular-nums">({scan.totalProjects})</span>
              </button>
              <button
                type="button"
                onClick={() => setNewProjOpen(true)}
                className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 cursor-pointer"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                title="New Project: Start a new Clip Scout session workspace"
              >
                <FolderPlus size={12} />
              </button>
              {activeProject && (
                <button
                  type="button"
                  onClick={() => api.openClipProjectFolder(activeProject.id, '')}
                  className="p-1.5 rounded-lg border hover:opacity-85 cursor-pointer"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  title="Open Project Folder in Explorer"
                >
                  <FolderOpen size={12} />
                </button>
              )}
              <FolderMappingCard
                mode="button"
                title="Clips Projects ↔ Drive Mapping"
                localLabel="Local Clips Projects Parent Folder"
                localPlaceholder="Choose parent folder holding all clip projects/sessions..."
                localDir={scan.localDir || ''}
                driveFolderId={scan.driveFolderId || ''}
                driveFolderName={scan.driveFolderName || ''}
                driveConnected={driveConnected}
                onPickLocalDir={onPickLocalDir}
                onSelectDriveFolder={(id, name) => onSaveConfig(scan.localDir || '', id, name)}
                onBrowseFolders={onBrowseFolders}
                onCreateFolder={onCreateDriveFolder}
                onOpenLocalPath={(p) => api.openPath(p)}
                onOpenExternalUrl={onOpenExternalUrl}
                onJumpToSetup={onJumpToSetup}
              />
            </>
          }
        />

        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => {
                setSeekSignal(null);
                setTab('scout');
              }}
              className={`px-3 py-1 rounded-lg border text-[11px] font-medium flex items-center gap-1.5 cursor-pointer ${
                tab === 'scout' ? 'border-sky-400/60 bg-sky-500/15 text-sky-200' : 'opacity-75 hover:opacity-100'
              }`}
              style={tab !== 'scout' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
            >
              <MessageSquare size={12} />
              Scout &amp; Analyze
            </button>
            <button
              type="button"
              onClick={() => {
                setSeekSignal(null);
                setTab('captions');
              }}
              className={`px-3 py-1 rounded-lg border text-[11px] font-medium flex items-center gap-1.5 cursor-pointer ${
                tab === 'captions' ? 'border-sky-400/60 bg-sky-500/15 text-sky-200' : 'opacity-75 hover:opacity-100'
              }`}
              style={tab !== 'captions' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
            >
              <Subtitles size={12} />
              Clip Captions
            </button>
            <button
              type="button"
              onClick={() => {
                setSeekSignal(null);
                setTab('downloads');
              }}
              className={`px-3 py-1 rounded-lg border text-[11px] font-medium flex items-center gap-1.5 cursor-pointer ${
                tab === 'downloads' ? 'border-sky-400/60 bg-sky-500/15 text-sky-200' : 'opacity-75 hover:opacity-100'
              }`}
              style={tab !== 'downloads' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
            >
              <Download size={12} />
              <span>Downloads</span>
              {(dlState.runningCount > 0 || dlState.queuedCount > 0) && (
                <span className="px-1.5 py-0 rounded-full bg-sky-500/25 text-sky-200 text-[9px] tabular-nums">
                  {dlState.runningCount}/{dlState.runningCount + dlState.queuedCount}
                </span>
              )}
              {dlState.failedCount > 0 && (
                <span className="px-1.5 py-0 rounded-full bg-rose-500/25 text-rose-200 text-[9px] tabular-nums">
                  {dlState.failedCount}!
                </span>
              )}
            </button>
          </div>

          {(activeTask || busyMsg) && (
            <div className="flex items-center gap-2 text-[11px] text-sky-300">
              <Loader2 size={12} className="animate-spin" />
              <span className="truncate max-w-[320px]">{activeTask?.detail || busyMsg}</span>
              {activeTask && (
                <button
                  type="button"
                  onClick={() => onCancelTask(activeTask.id)}
                  className="px-2 py-0.5 rounded bg-rose-600/80 text-white text-[10px] flex items-center gap-1 cursor-pointer"
                >
                  <Square size={8} /> Cancel
                </button>
              )}
            </div>
          )}
        </div>

        {errMsg && (
          <div className="px-3 py-1.5 rounded-lg border border-rose-500/40 bg-rose-500/10 text-[11px] text-rose-300 flex items-center justify-between gap-2">
            <span className="break-words">{errMsg}</span>
            <button type="button" onClick={() => setErrMsg('')} className="cursor-pointer opacity-70 hover:opacity-100 shrink-0">
              <X size={12} />
            </button>
          </div>
        )}
      </div>

      {/* Main Content */}
      {tab === 'downloads' ? (
        <ClipsDownloadsTab state={dlState} onUpdateState={setDlState} />
      ) : tab === 'captions' ? (
        <ClipsCaptionsTab
          scan={scan}
          activeProject={activeProject}
          activeClipId={activeClipId}
          busy={busy}
          onSelectProjectAndClip={async (pid, cid) => {
            if (activeProject?.id !== pid) {
              await openProject(pid, cid);
            } else {
              setActiveClipId(cid);
            }
          }}
          onSaveCaptions={async (clipId: string, lines: ClipCaptionLine[], status: string, writeSrt: boolean) => {
            if (!activeProject) return;
            setBusyMsg('Saving captions...');
            try {
              const p = await api.saveClipCaptions(activeProject.id, clipId, lines, status, writeSrt);
              setActiveProject(p);
            } catch (e: any) {
              setErrMsg(e?.message || String(e));
            } finally {
              setBusyMsg('');
            }
          }}
          onSetCaptionStatus={async (clipId, status) => {
            if (!activeProject) return;
            const p = await api.setClipCaptionStatus(activeProject.id, clipId, status);
            setActiveProject(p);
          }}
          onGenerateCaptions={handleGenerateCaptions}
          onGenerateBatchCaptions={handleGenerateBatchCaptions}
          onRenameSpeaker={async (clipId, oldName, newName) => {
            if (!activeProject) return;
            const p = await api.renameClipSpeaker(activeProject.id, clipId, oldName, newName);
            setActiveProject(p);
          }}
          onOpenFolder={(pid, sub) => api.openClipProjectFolder(pid, sub)}
          onOpenExternalUrl={onOpenExternalUrl}
          onDownloadClip={(cid) => handleDownloadClips([cid])}
        />
      ) : !activeProject ? (
        <div className="flex-1 flex flex-col items-center justify-center p-6 text-center space-y-3">
          <Clapperboard size={38} className="opacity-35" />
          <div className="text-sm font-semibold">Start or Reopen a Clips Studio Project</div>
          <p className="text-xs max-w-md" style={{ color: 'var(--text-muted)' }}>
            Each project keeps its YouTube VODs, interactive AI chat, selected clips, local MP4 slices, and pure-dialogue captions.
          </p>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setNewProjOpen(true)}
              className="px-3.5 py-1.5 rounded-lg text-white font-semibold text-xs cursor-pointer"
              style={{ background: 'var(--accent)' }}
            >
              + New Clip Project
            </button>
            <button
              type="button"
              onClick={() => setProjectsModalOpen(true)}
              className="px-3.5 py-1.5 rounded-lg border text-xs cursor-pointer"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            >
              Open Previous ({scan.totalProjects})
            </button>
          </div>
        </div>
      ) : (
        <div ref={splitContainerRef} className="flex-1 min-h-0 flex overflow-hidden">
          {/* LEFT PANE: Wide, Expressive, Interactive Convo Pane */}
          <aside
            className="border-r flex flex-col min-h-0 overflow-hidden shrink-0"
            style={{ width: `${layout.chatPct}%`, borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
          >
            <div className="px-3.5 py-2 border-b flex items-center justify-between gap-2 shrink-0" style={{ borderColor: 'var(--border-main)' }}>
              <span className="font-semibold text-[11px] flex items-center gap-1.5">
                <Sparkles size={13} style={{ color: 'var(--accent)' }} />
                Clip Scout
              </span>
              {activeProject.headConversationId && (
                <span className="text-[9px] px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300 font-medium">
                  Session linked
                </span>
              )}
            </div>

            {/* Expressive Live Pulse Strip */}
            {(activeTask || pulse?.understanding || pulse?.doing || pulse?.next) && (
              <div
                className="mx-3 mt-2.5 rounded-xl border p-2.5 space-y-1 text-[10px] shrink-0"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
              >
                {activeTask && (
                  <div className="flex items-center gap-1.5 text-sky-300 font-medium">
                    <Loader2 size={11} className="animate-spin shrink-0" />
                    <span className="truncate">{activeTask.detail || activeTask.title}</span>
                  </div>
                )}
                {pulse?.understanding && (
                  <div>
                    <span className="opacity-55 font-semibold uppercase tracking-wide mr-1.5">Goal:</span>
                    <span className="opacity-90">{pulse.understanding}</span>
                  </div>
                )}
                {pulse?.doing && (
                  <div>
                    <span className="opacity-55 font-semibold uppercase tracking-wide mr-1.5">Did:</span>
                    <span className="opacity-90">{pulse.doing}</span>
                  </div>
                )}
                {pulse?.next && (
                  <div className="text-sky-200/90">
                    <span className="opacity-65 font-semibold uppercase tracking-wide mr-1.5">Next:</span>
                    <span>{pulse.next}</span>
                  </div>
                )}
              </div>
            )}

            {(activeProject.pendingEvents?.length ?? 0) > 0 && (
              <div className="mx-3 mt-2 p-2 rounded-lg border border-amber-500/40 bg-amber-500/10 text-[10px] text-amber-200 flex items-center justify-between gap-2 shrink-0">
                <span>{activeProject.pendingEvents!.length} newly added video(s) ready to analyze</span>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => handleSendChat('Analyze the newly added video(s) and suggest verified clips.')}
                  className="px-2 py-0.5 rounded bg-amber-500 text-black font-semibold cursor-pointer shrink-0"
                >
                  Analyze
                </button>
              </div>
            )}

            {/* Chat Messages */}
            <div className="flex-1 overflow-y-auto p-2 space-y-1.5 select-text">
              {(activeProject.chatLog ?? []).length === 0 ? (
                <div className="rounded-xl border p-3.5 space-y-2.5" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}>
                  <div className="text-[11px] font-semibold">What should we scout?</div>
                  <p className="text-[10px] leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                    Details stay in the Videos &amp; Clips panes — chat stays short, focused, and asks questions when needed.
                  </p>
                  <div className="flex flex-wrap gap-1.5">
                    {STARTER_CHIPS.map((chip) => (
                      <button
                        key={chip}
                        type="button"
                        disabled={busy}
                        onClick={() => handleSendChat(chip)}
                        className="px-2 py-1 rounded-full border border-sky-400/40 bg-sky-500/10 text-sky-200 text-[10px] hover:bg-sky-500/20 cursor-pointer"
                      >
                        {chip}
                      </button>
                    ))}
                  </div>
                </div>
              ) : (
                (activeProject.chatLog ?? []).map((m) => (
                  <ChatBubble key={m.id} text={m.text} role={m.role} />
                ))
              )}

              {/* Interactive Question Cards from Agent */}
              {(activeProject.pendingQuestions ?? []).length > 0 && (
                <div
                  className="rounded-xl border p-3 space-y-2.5"
                  style={{ borderColor: 'var(--accent)', background: 'var(--bg-card)' }}
                >
                  {(activeProject.pendingQuestions ?? []).map((q) => {
                    const picks = selectedAnswers[q.id] ?? [];
                    return (
                      <div key={q.id} className="space-y-1.5">
                        <div className="text-[11px] font-semibold flex items-center justify-between gap-2">
                          <span>{q.prompt}</span>
                          <span className="text-[9px] opacity-60 shrink-0">
                            {q.multiSelect ? 'multi-select' : 'pick one'}
                          </span>
                        </div>
                        <div className="flex flex-wrap gap-1.5">
                          {(q.options ?? []).map((opt) => {
                            const active = picks.includes(opt.label);
                            return (
                              <button
                                key={opt.id || opt.label}
                                type="button"
                                onClick={() => toggleQuestionOption(q.id, opt.label, q.multiSelect)}
                                title={opt.hint}
                                className={`px-2.5 py-1 rounded-lg border text-[10px] font-medium cursor-pointer transition-colors ${
                                  active
                                    ? 'border-sky-400 bg-sky-500/20 text-sky-100'
                                    : 'hover:bg-white/[0.06]'
                                }`}
                                style={!active ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                              >
                                {opt.label}
                                {opt.recommended && (
                                  <span className="ml-1 text-[8px] text-emerald-300">★</span>
                                )}
                              </button>
                            );
                          })}
                        </div>
                      </div>
                    );
                  })}
                  {hasSelectedAnswers && (
                    <div className="flex justify-end pt-1">
                      <button
                        type="button"
                        disabled={busy}
                        onClick={submitQuestionAnswers}
                        className="px-3 py-1 rounded-lg text-white text-[10px] font-semibold cursor-pointer"
                        style={{ background: 'var(--accent)' }}
                      >
                        Send Answer(s)
                      </button>
                    </div>
                  )}
                </div>
              )}

              {followUps.length > 0 && (
                <div className="flex flex-wrap gap-1 pt-1">
                  {followUps.map((f, i) => (
                    <button
                      key={i}
                      type="button"
                      disabled={busy}
                      onClick={() => handleSendChat(f)}
                      className="text-[10px] px-2 py-0.5 rounded-full border border-sky-400/40 bg-sky-500/10 text-sky-200 hover:bg-sky-500/20 cursor-pointer"
                    >
                      {f}
                    </button>
                  ))}
                </div>
              )}
              <div ref={chatEndRef} />
            </div>

            {/* Composer */}
            <div className="p-2.5 border-t flex items-end gap-1.5 shrink-0" style={{ borderColor: 'var(--border-main)' }}>
              <textarea
                rows={2}
                value={chatInput}
                onChange={(e) => setChatInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.shiftKey) {
                    e.preventDefault();
                    if (hasSelectedAnswers) submitQuestionAnswers();
                    else handleSendChat();
                  }
                }}
                placeholder={hasSelectedAnswers ? 'Add custom note (optional) and press Enter…' : 'Ask Clip Scout, steer clip style, or paste a channel…'}
                className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border outline-none text-[11px] resize-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
              <button
                type="button"
                disabled={busy || (!chatInput.trim() && !hasSelectedAnswers)}
                onClick={() => (hasSelectedAnswers ? submitQuestionAnswers() : handleSendChat())}
                className="p-2 rounded-lg text-white cursor-pointer disabled:opacity-45 shrink-0"
                style={{ background: 'var(--accent)' }}
                title="Send message"
              >
                <Send size={13} />
              </button>
            </div>
          </aside>

          {/* Horizontal Drag Handle 1 */}
          <div
            onMouseDown={(e) => startSplitDrag('left', e)}
            className="w-1 shrink-0 cursor-col-resize hover:bg-sky-400/50 transition-colors"
            title="Drag to resize Convo pane"
          />

          {/* MID PANE: YouTube Videos Driving the Right Pane Clips */}
          <section
            className="border-r flex flex-col min-h-0 overflow-hidden shrink-0"
            style={{ width: `${layout.videosPct}%`, borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          >
            <div className="p-2.5 border-b space-y-2 shrink-0" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}>
              <div className="flex items-center justify-between">
                <span className="font-semibold text-[11px]">Project Videos ({videos.length})</span>
                <select
                  value={commentMode}
                  onChange={(e) => setCommentMode(e.target.value as 'smart' | 'all' | 'none')}
                  className="px-1.5 py-0.5 rounded border text-[9px]"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  title="Comment fetch mode when adding YouTube videos"
                >
                  <option value="smart">Top 500 cmts</option>
                  <option value="all">All cmts</option>
                  <option value="none">No cmts</option>
                </select>
              </div>
              <div className="flex items-center gap-1">
                <input
                  type="text"
                  value={newUrl}
                  onChange={(e) => setNewUrl(e.target.value)}
                  onKeyDown={(e) => e.key === 'Enter' && handleAddVideo()}
                  placeholder="Paste YouTube URL..."
                  className="flex-1 min-w-0 px-2 py-1 rounded-lg border outline-none text-[11px]"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
                <button
                  type="button"
                  disabled={busy || !newUrl.trim()}
                  onClick={handleAddVideo}
                  className="px-2 py-1 rounded-lg text-white text-[10px] font-semibold cursor-pointer disabled:opacity-45 shrink-0"
                  style={{ background: 'var(--accent)' }}
                  title="Add YouTube video to project and automatically fetch metadata, captions & comments"
                >
                  Add
                </button>
              </div>
            </div>

            <div className="flex-1 overflow-y-auto p-1.5 space-y-1.5">
              {videos.length > 0 && (
                <button
                  type="button"
                  onClick={() => setFocusVideoId('__all__')}
                  className={`w-full px-2.5 py-1.5 rounded-lg border text-left text-[10px] font-medium flex items-center justify-between cursor-pointer ${
                    focusVideoId === '__all__' ? 'border-sky-400/70 bg-sky-500/15 text-sky-200' : 'opacity-75 hover:opacity-100'
                  }`}
                  style={focusVideoId !== '__all__' ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                >
                  <span>All Videos</span>
                  <span className="tabular-nums opacity-75">{allClips.length} clips</span>
                </button>
              )}

              {videos.length === 0 ? (
                <div className="p-4 text-center text-[11px] opacity-65">
                  Paste a YouTube link above or ask Clip Scout for a channel&apos;s latest streams.
                </div>
              ) : (
                videos.map((v) => {
                  const active = focusVideoId === v.id;
                  const cCount = clipCountByVideo[v.id] ?? 0;
                  const thumb = v.thumbnailUrl || `https://i.ytimg.com/vi/${v.id}/mqdefault.jpg`;
                  return (
                    <div
                      key={v.id}
                      onClick={() => {
                        setFocusVideoId(v.id);
                        const firstForVid = allClips.find((c) => c.videoId === v.id);
                        if (firstForVid) {
                          setActiveClipId(firstForVid.id);
                          setSeekSignal({
                            sec: firstForVid.videoPreviewUrl ? 0 : firstForVid.startSec,
                            nonce: Date.now(),
                            mode: firstForVid.videoPreviewUrl ? 'local' : 'youtube',
                            autoplay: false,
                          });
                        } else {
                          setActiveClipId('');
                          setSeekSignal(null);
                        }
                      }}
                      className={`rounded-xl border p-2 space-y-1.5 cursor-pointer transition-colors relative ${
                        active ? 'border-sky-400 bg-sky-500/12 border-l-[3px]' : 'hover:bg-white/[0.03]'
                      }`}
                      style={!active ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                    >
                      <div className="flex items-start gap-2">
                        <img
                          src={thumb}
                          alt={v.title}
                          className="w-16 aspect-video rounded object-cover shrink-0 border bg-black/40"
                          style={{ borderColor: 'var(--border-main)' }}
                        />
                        <div className="min-w-0 flex-1">
                          <div className="text-[10px] font-semibold line-clamp-2 leading-snug">{v.title}</div>
                          <div className="text-[9px] opacity-65 mt-0.5 flex items-center gap-1 flex-wrap">
                            <span>{v.durationSec ? fmtTime(v.durationSec) : v.id}</span>
                            <span>·</span>
                            <span className={cCount > 0 ? 'text-sky-300 font-semibold' : ''}>
                              {cCount} clip{cCount === 1 ? '' : 's'}
                            </span>
                          </div>
                        </div>
                      </div>
                      <div className="flex flex-wrap items-center gap-1 text-[9px]">
                        {active && (
                          <span className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded bg-sky-500/20 text-sky-200 font-medium">
                            Showing <ChevronRight size={9} />
                          </span>
                        )}
                        {v.hasTranscript && (
                          <span className="px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300">Subs</span>
                        )}
                        {v.hasComments && (
                          <span className="px-1.5 py-0.5 rounded bg-purple-500/15 text-purple-300">
                            {v.commentsCount} cmts
                          </span>
                        )}
                        <button
                          type="button"
                          disabled={busy}
                          onClick={(e) => {
                            e.stopPropagation();
                            handleIngestVideo(v.id);
                          }}
                          className="ml-auto px-1.5 py-0.5 rounded border hover:bg-white/10 cursor-pointer flex items-center gap-1"
                          style={{ borderColor: 'var(--border-main)' }}
                          title="Fetch/refresh title, thumbnail, captions & comments"
                        >
                          <RefreshCw size={9} /> {v.ingestStatus === 'ready' ? 'Sync' : 'Fetch'}
                        </button>
                      </div>
                    </div>
                  );
                })
              )}

              {(activeProject.contentIdeas?.length ?? 0) > 0 && (
                <div
                  className="rounded-xl border p-2.5 space-y-1 text-[10px]"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  <div className="font-semibold text-purple-300">Ideas &amp; Notes</div>
                  <ul className="space-y-1 list-disc pl-3.5 opacity-85">
                    {activeProject.contentIdeas!.slice(0, 5).map((idea, i) => (
                      <li key={i} className="leading-snug">{idea}</li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          </section>

          {/* Horizontal Drag Handle 2 */}
          <div
            onMouseDown={(e) => startSplitDrag('mid', e)}
            className="w-1 shrink-0 cursor-col-resize hover:bg-sky-400/50 transition-colors"
            title="Drag to resize Videos pane"
          />

          {/* RIGHT PANE: Clips Top + Proper 16:9 Player Bottom */}
          <div className="flex-1 min-w-[280px] flex flex-col min-h-0 overflow-hidden" style={{ background: 'var(--bg-app)' }}>
            {/* TOP: Clips for Selected Video */}
            <div className="flex-1 min-h-[120px] flex flex-col overflow-hidden">
              <div
                className="px-3 py-2 border-b flex flex-wrap items-center justify-between gap-2 shrink-0"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
              >
                <div className="min-w-0">
                  <div className="font-semibold text-[11px] truncate">
                    {focusedVideoObj ? `Clips: ${focusedVideoObj.title}` : `All Clips (${visibleClips.length})`}
                  </div>
                  <div className="text-[9px] opacity-65">
                    {visibleClips.length} clip(s) · {fmtTime(totalKeptSec)} total
                  </div>
                </div>
                <div className="flex items-center gap-1.5 text-[10px] shrink-0">
                  <label className="flex items-center gap-1 opacity-75">
                    <span>±</span>
                    <input
                      type="number"
                      min={0}
                      max={10}
                      value={paddingSec}
                      onChange={(e) => setPaddingSec(Number(e.target.value) || 0)}
                      className="w-9 px-1 py-0.5 rounded border text-center"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                    <span>s</span>
                  </label>
                  <button
                    type="button"
                    onClick={() => {
                      const defVid = focusedVideoObj?.id || videos[0]?.id || '';
                      setManualVideoId(defVid);
                      setManualStartText(fmtTime(activeClip?.startSec ?? 0));
                      setManualEndText(fmtTime(activeClip?.endSec ?? 30));
                      setManualClipOpen(true);
                    }}
                    className="px-2 py-1 rounded border hover:opacity-85 cursor-pointer flex items-center gap-1"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    title="Add a manual clip to the project"
                  >
                    <Plus size={10} /> Add Clip
                  </button>
                  {checkedIds.length > 0 && (
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => handleDownloadClips(checkedIds)}
                      className="px-2 py-1 rounded text-white font-semibold cursor-pointer flex items-center gap-1"
                      style={{ background: 'var(--accent)' }}
                    >
                      <Download size={10} /> Save ({checkedIds.length})
                    </button>
                  )}
                </div>
              </div>

              <div className="flex-1 overflow-y-auto p-1.5 space-y-1.5">
                {visibleClips.length === 0 ? (
                  <div className="h-full flex items-center justify-center opacity-65 text-[11px] text-center p-4">
                    No clips for this video yet — ask Clip Scout or click <strong>+ Add Clip</strong>.
                  </div>
                ) : (
                  visibleClips.map((c) => {
                    const isSel = activeClip?.id === c.id;
                    const checked = Boolean(selectedDownloadIds[c.id]);
                    const vCls = VERIFY_CLS[c.verification] ?? VERIFY_CLS.unverified;
                    const clipVideo = videos.find((v) => v.id === c.videoId);
                    return (
                      <div
                        key={c.id}
                        onClick={() => {
                          setActiveClipId(c.id);
                          setSeekSignal({
                            sec: c.videoPreviewUrl ? 0 : c.startSec,
                            nonce: Date.now(),
                            mode: c.videoPreviewUrl ? 'local' : 'youtube',
                            autoplay: false,
                          });
                        }}
                        className={`rounded-lg border p-1.5 space-y-1 cursor-pointer ${
                          isSel ? 'border-sky-400/70 bg-sky-500/10' : 'hover:bg-white/[0.02]'
                        }`}
                        style={!isSel ? { borderColor: 'var(--border-main)', background: 'var(--bg-card)' } : undefined}
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div className="flex items-start gap-2 min-w-0">
                            <input
                              type="checkbox"
                              checked={checked}
                              onClick={(e) => e.stopPropagation()}
                              onChange={() =>
                                setSelectedDownloadIds((prev) => ({ ...prev, [c.id]: !prev[c.id] }))
                              }
                              className="mt-0.5 cursor-pointer"
                            />
                            <div className="min-w-0">
                              <div className="font-semibold text-[11px] leading-snug">{c.title}</div>
                              {clipVideo && (!focusedVideoObj) && (
                                <div className="text-[9px] text-sky-300/80 truncate" title={clipVideo.title}>
                                  {clipVideo.title}
                                </div>
                              )}
                              <div className="flex flex-wrap items-center gap-1 mt-0.5 text-[9px]">
                                <span className={`px-1.5 py-0 rounded-full border ${vCls}`}>
                                  {c.verification.replace(/_/g, ' ')}
                                </span>
                                {c.videoFileName && (
                                  <span className="inline-flex items-center gap-0.5 px-1.5 py-0 rounded-full bg-emerald-500/15 text-emerald-300">
                                    <CheckCircle2 size={8} /> Local MP4
                                  </span>
                                )}
                                {(c.tags ?? []).slice(0, 3).map((tg) => (
                                  <span key={tg} className="px-1.5 py-0 rounded-full bg-white/[0.08]">
                                    {tg}
                                  </span>
                                ))}
                              </div>
                            </div>
                          </div>

                          <div className="flex items-center gap-1 shrink-0" onClick={(e) => e.stopPropagation()}>
                            <button
                              type="button"
                              onClick={() => handleGenerateCaptions(c.id, true)}
                              disabled={busy}
                              className="px-1.5 py-0.5 rounded border text-[9px] hover:bg-white/10 cursor-pointer flex items-center gap-0.5"
                              style={{ borderColor: 'var(--border-main)' }}
                              title="Generate speaker captions (Whisper + AI)"
                            >
                              <Subtitles size={9} />
                            </button>
                            <button
                              type="button"
                              onClick={() => {
                                setSeekSignal(null);
                                setActiveClipId(c.id);
                                setTab('captions');
                              }}
                              className="px-1.5 py-0.5 rounded border text-[9px] hover:bg-white/10 cursor-pointer flex items-center gap-0.5"
                              style={{ borderColor: 'var(--border-main)' }}
                              title="Open in Clip Captions tab"
                            >
                              <Play size={9} />
                            </button>
                            <button
                              type="button"
                              disabled={busy}
                              onClick={() => handleDownloadClips([c.id])}
                              className="px-1.5 py-0.5 rounded border text-[9px] hover:bg-white/10 cursor-pointer flex items-center gap-0.5"
                              style={{ borderColor: 'var(--border-main)' }}
                              title="Save clip MP4 into project videos/ folder"
                            >
                              <Download size={9} />
                            </button>
                            <button
                              type="button"
                              disabled={busy}
                              onClick={async () => {
                                const p = await api.removeClipItem(activeProject.id, c.id, false);
                                setActiveProject(p);
                              }}
                              className="p-0.5 rounded border hover:bg-rose-500/20 text-rose-300 cursor-pointer"
                              style={{ borderColor: 'var(--border-main)' }}
                              title="Remove clip from list"
                            >
                              <Trash2 size={9} />
                            </button>
                          </div>
                        </div>

                        {(c.lines?.length ?? 0) > 0 && (
                          <div className="pl-5 space-y-0.5 text-[10px]">
                            {c.lines!.slice(0, 2).map((ln, li) => (
                              <div key={ln.id || li} className="truncate">
                                <span className="font-semibold text-sky-300/90 mr-1">{ln.speaker}:</span>
                                <span className="opacity-95">{ln.text}</span>
                              </div>
                            ))}
                          </div>
                        )}

                        {c.reason && (
                          <div className="text-[10px] leading-snug opacity-65 pl-5 line-clamp-1" title={c.reason}>
                            {c.reason}
                          </div>
                        )}

                        <div className="flex flex-wrap items-center gap-1.5 pl-5 text-[9px] font-mono" onClick={(e) => e.stopPropagation()}>
                          <span className="inline-flex items-center gap-0.5">
                            <button type="button" onClick={() => handleNudgeClip(c, 'startSec', -5)} className="px-1 rounded border hover:bg-white/10 cursor-pointer" style={{ borderColor: 'var(--border-main)' }}>-5</button>
                            <button type="button" onClick={() => handleNudgeClip(c, 'startSec', -1)} className="p-0.5 rounded border hover:bg-white/10 cursor-pointer" style={{ borderColor: 'var(--border-main)' }}><Minus size={8} /></button>
                            <InlineTimeInput
                              seconds={c.startSec}
                              title="Edit start time (MM:SS or H:MM:SS)"
                              onCommit={(val) => handleNudgeClip(c, 'startSec', val - c.startSec)}
                            />
                            <button type="button" onClick={() => handleNudgeClip(c, 'startSec', 1)} className="p-0.5 rounded border hover:bg-white/10 cursor-pointer" style={{ borderColor: 'var(--border-main)' }}><Plus size={8} /></button>
                            <button type="button" onClick={() => handleNudgeClip(c, 'startSec', 5)} className="px-1 rounded border hover:bg-white/10 cursor-pointer" style={{ borderColor: 'var(--border-main)' }}>+5</button>
                          </span>
                          <span className="opacity-40">→</span>
                          <span className="inline-flex items-center gap-0.5">
                            <button type="button" onClick={() => handleNudgeClip(c, 'endSec', -5)} className="px-1 rounded border hover:bg-white/10 cursor-pointer" style={{ borderColor: 'var(--border-main)' }}>-5</button>
                            <button type="button" onClick={() => handleNudgeClip(c, 'endSec', -1)} className="p-0.5 rounded border hover:bg-white/10 cursor-pointer" style={{ borderColor: 'var(--border-main)' }}><Minus size={8} /></button>
                            <InlineTimeInput
                              seconds={c.endSec}
                              title="Edit end time (MM:SS or H:MM:SS)"
                              onCommit={(val) => handleNudgeClip(c, 'endSec', val - c.endSec)}
                            />
                            <button type="button" onClick={() => handleNudgeClip(c, 'endSec', 1)} className="p-0.5 rounded border hover:bg-white/10 cursor-pointer" style={{ borderColor: 'var(--border-main)' }}><Plus size={8} /></button>
                            <button type="button" onClick={() => handleNudgeClip(c, 'endSec', 5)} className="px-1 rounded border hover:bg-white/10 cursor-pointer" style={{ borderColor: 'var(--border-main)' }}>+5</button>
                          </span>
                          <span className="opacity-55">({fmtTime(c.endSec - c.startSec)})</span>
                        </div>
                      </div>
                    );
                  })
                )}
              </div>
            </div>

            {/* Vertical Drag Handle */}
            <div
              onMouseDown={(e) => startSplitDrag('player', e)}
              className="h-1 shrink-0 cursor-row-resize border-t hover:bg-sky-400/50 transition-colors"
              style={{ borderColor: 'var(--border-main)' }}
              title="Drag to resize Video Player height"
            />

            {/* BOTTOM: 16:9 Ratio Clip Player */}
            <div
              className="shrink-0 p-2 overflow-y-auto"
              style={{ height: layout.playerH, background: 'var(--bg-sidebar)' }}
            >
              <YouTubeClipPlayer
                clipKey={activeClip?.id || focusedVideoObj?.id || ''}
                videoId={activeClip?.videoId || focusedVideoObj?.id || ''}
                videoTitle={playerVideoObj?.title}
                youtubeUrl={playerVideoObj?.url}
                localVideoUrl={activeClip?.videoPreviewUrl}
                startSec={activeClip?.startSec ?? 0}
                endSec={activeClip?.endSec ?? 30}
                seekSignal={seekSignal}
                embedAllowed={playerVideoObj?.embedAllowed ?? true}
                onMarkIn={(sec) => {
                  if (activeClip) {
                    handleNudgeClip(activeClip, 'startSec', sec - activeClip.startSec);
                  } else {
                    setManualStartText(fmtTime(sec));
                  }
                }}
                onMarkOut={(sec) => {
                  if (activeClip) {
                    handleNudgeClip(activeClip, 'endSec', sec - activeClip.endSec);
                  } else {
                    setManualEndText(fmtTime(sec));
                  }
                }}
                onDownloadFallback={
                  activeClip ? () => handleDownloadClips([activeClip.id]) : undefined
                }
                onOpenExternal={onOpenExternalUrl}
              />
            </div>
          </div>
        </div>
      )}

      {/* Open Previous Projects Modal */}
      {projectsModalOpen && (
        <div
          className="fixed inset-0 z-50 bg-black/70 backdrop-blur-xs flex items-center justify-center p-4"
          onClick={() => setProjectsModalOpen(false)}
        >
          <div
            className="sf-modal-enter w-full max-w-2xl max-h-[82vh] rounded-2xl border shadow-2xl overflow-hidden flex flex-col text-xs"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="px-4 py-3 border-b flex items-center justify-between" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}>
              <span className="text-sm font-semibold">Clip Projects &amp; Previous Sessions</span>
              <button type="button" onClick={() => setProjectsModalOpen(false)} className="p-1 rounded hover:bg-white/10 cursor-pointer">
                <X size={15} />
              </button>
            </div>
            <div className="p-4 overflow-y-auto space-y-2">
              {scan.projects.length === 0 ? (
                <div className="text-center py-6 opacity-65">No projects yet. Create one to get started.</div>
              ) : (
                scan.projects.map((p) => (
                  <div
                    key={p.folderName}
                    className="rounded-xl border p-3 flex items-center justify-between gap-3"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    <div className="min-w-0">
                      <div className="font-semibold truncate">{p.title}</div>
                      <div className="text-[10px] opacity-70">
                        {p.videoCount} video(s) · {p.clipCount} clip(s) · {p.syncStatus}
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5 shrink-0">
                      {p.hasLocal ? (
                        <button
                          type="button"
                          onClick={() => openProject(p.id)}
                          className="px-2.5 py-1 rounded-lg text-white font-medium cursor-pointer flex items-center gap-1"
                          style={{ background: 'var(--accent)' }}
                        >
                          <CheckSquare size={11} /> Restore Session
                        </button>
                      ) : (
                        <button
                          type="button"
                          onClick={() => handlePullAndOpen(p.folderName)}
                          className="px-2.5 py-1 rounded-lg border border-sky-400/50 bg-sky-500/15 text-sky-200 font-medium cursor-pointer flex items-center gap-1"
                        >
                          <Download size={11} /> Pull &amp; Open
                        </button>
                      )}
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>
        </div>
      )}

      {/* New Project Modal */}
      {newProjOpen && (
        <div
          className="fixed inset-0 z-50 bg-black/70 backdrop-blur-xs flex items-center justify-center p-4"
          onClick={() => setNewProjOpen(false)}
        >
          <div
            className="sf-modal-enter w-full max-w-md rounded-2xl border shadow-2xl overflow-hidden text-xs"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="px-4 py-3 border-b flex items-center justify-between" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}>
              <span className="text-sm font-semibold">New Clips Studio Project</span>
              <button type="button" onClick={() => setNewProjOpen(false)} className="p-1 rounded hover:bg-white/10 cursor-pointer"><X size={15} /></button>
            </div>
            <div className="p-4 space-y-3">
              <label className="block space-y-1">
                <span className="font-medium">Project / Session Title</span>
                <input
                  type="text"
                  value={newProjTitle}
                  onChange={(e) => setNewProjTitle(e.target.value)}
                  placeholder="e.g. Valorant Ranked Highlights"
                  className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
              </label>
              <label className="block space-y-1">
                <span className="font-medium">Goal (optional)</span>
                <textarea
                  rows={2}
                  value={newProjGoal}
                  onChange={(e) => setNewProjGoal(e.target.value)}
                  placeholder="e.g. Find 3 funny Shorts + 1 comeback clip"
                  className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
              </label>
              <div className="flex justify-end gap-2">
                <button type="button" onClick={() => setNewProjOpen(false)} className="px-3 py-1.5 rounded-lg border cursor-pointer" style={{ borderColor: 'var(--border-main)' }}>Cancel</button>
                <button type="button" disabled={!newProjTitle.trim()} onClick={handleCreateProject} className="px-3.5 py-1.5 rounded-lg text-white font-semibold cursor-pointer disabled:opacity-45" style={{ background: 'var(--accent)' }}>Create Project</button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Add Manual Clip Modal (full details + optional immediate download queue) */}
      {manualClipOpen && (() => {
        const sSec = parseTimeInput(manualStartText);
        const eSec = parseTimeInput(manualEndText);
        const validRange = sSec !== null && eSec !== null && eSec > sSec;
        return (
          <div
            className="fixed inset-0 z-50 bg-black/70 backdrop-blur-xs flex items-center justify-center p-4"
            onClick={() => setManualClipOpen(false)}
          >
            <form
              onSubmit={(e) => {
                e.preventDefault();
                handleAddManualClip();
              }}
              className="sf-modal-enter w-full max-w-lg rounded-2xl border shadow-2xl overflow-hidden text-xs"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              onClick={(e) => e.stopPropagation()}
            >
              <div className="px-4 py-3 border-b flex items-center justify-between" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}>
                <span className="text-sm font-semibold">Add Clip to Project</span>
                <button type="button" onClick={() => setManualClipOpen(false)} className="p-1 rounded hover:bg-white/10 cursor-pointer"><X size={15} /></button>
              </div>
              <div className="p-4 space-y-3">
                {videos.length > 0 ? (
                  <label className="block space-y-1">
                    <span className="font-medium">Source Video</span>
                    <select
                      value={manualVideoId}
                      onChange={(e) => setManualVideoId(e.target.value)}
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    >
                      {videos.map((v) => (
                        <option key={v.id} value={v.id}>{v.title}</option>
                      ))}
                    </select>
                  </label>
                ) : (
                  <label className="block space-y-1">
                    <span className="font-medium">YouTube Video URL</span>
                    <input
                      type="text"
                      value={manualQuickUrl}
                      onChange={(e) => setManualQuickUrl(e.target.value)}
                      placeholder="https://youtube.com/watch?v=..."
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </label>
                )}

                <label className="block space-y-1">
                  <span className="font-medium">Clip Title</span>
                  <input
                    type="text"
                    autoFocus
                    value={manualTitle}
                    onChange={(e) => setManualTitle(e.target.value)}
                    placeholder="e.g. Funny Teammate Callout"
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </label>

                <div className="grid grid-cols-3 gap-2.5 items-end">
                  <label className="block space-y-1">
                    <span className="font-medium">Start (MM:SS)</span>
                    <input
                      type="text"
                      value={manualStartText}
                      onChange={(e) => setManualStartText(e.target.value)}
                      placeholder="14:22"
                      className="w-full px-2.5 py-1.5 rounded-lg border font-mono outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </label>
                  <label className="block space-y-1">
                    <span className="font-medium">End (MM:SS)</span>
                    <input
                      type="text"
                      value={manualEndText}
                      onChange={(e) => setManualEndText(e.target.value)}
                      placeholder="14:58"
                      className="w-full px-2.5 py-1.5 rounded-lg border font-mono outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </label>
                  <div
                    className={`px-2.5 py-1.5 rounded-lg border text-center font-mono text-[11px] ${
                      validRange
                        ? 'text-emerald-300 border-emerald-500/35 bg-emerald-500/10'
                        : 'text-rose-300 border-rose-500/35 bg-rose-500/10'
                    }`}
                  >
                    {validRange ? `Duration: ${fmtTime(eSec! - sSec!)}` : 'Invalid range'}
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                  <label className="block space-y-1">
                    <span className="font-medium">Tags (comma-separated)</span>
                    <input
                      type="text"
                      value={manualTagsText}
                      onChange={(e) => setManualTagsText(e.target.value)}
                      placeholder="valorant, funny, clutch"
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </label>
                  <label className="block space-y-1">
                    <span className="font-medium">Status</span>
                    <select
                      value={manualStatus}
                      onChange={(e) => setManualStatus(e.target.value as 'kept' | 'candidate')}
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    >
                      <option value="kept">Kept (selected)</option>
                      <option value="candidate">Candidate (review later)</option>
                    </select>
                  </label>
                </div>

                <label className="block space-y-1">
                  <span className="font-medium">Short Context / Note (optional)</span>
                  <textarea
                    rows={2}
                    value={manualReason}
                    onChange={(e) => setManualReason(e.target.value)}
                    placeholder="1–2 lines: what happens and why it makes a good clip"
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none resize-y"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </label>

                <label className="flex items-center gap-2 text-[11px] cursor-pointer pt-0.5">
                  <input
                    type="checkbox"
                    checked={manualQueueDownload}
                    onChange={(e) => setManualQueueDownload(e.target.checked)}
                  />
                  <span>Queue MP4 download immediately into Downloads Manager (±{paddingSec}s pad)</span>
                </label>

                <div className="flex justify-end gap-2 pt-1">
                  <button type="button" onClick={() => setManualClipOpen(false)} className="px-3 py-1.5 rounded-lg border cursor-pointer" style={{ borderColor: 'var(--border-main)' }}>Cancel</button>
                  <button type="submit" disabled={(!manualVideoId && !manualQuickUrl.trim()) || !validRange} className="px-3.5 py-1.5 rounded-lg text-white font-semibold cursor-pointer disabled:opacity-45" style={{ background: 'var(--accent)' }}>
                    {manualQueueDownload ? 'Add & Queue Download' : 'Add Clip'}
                  </button>
                </div>
              </div>
            </form>
          </div>
        );
      })()}
    </div>
  );
}
