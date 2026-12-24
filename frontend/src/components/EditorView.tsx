import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Clapperboard,
  Eye,
  EyeOff,
  FileAudio,
  File as FileIcon,
  Film,
  FolderOpen,
  FolderPlus,
  GripVertical,
  Layers,
  Loader2,
  MessageSquare,
  Music2,
  Paperclip,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Scissors,
  Send,
  Sliders,
  Sparkles,
  Square,
  Subtitles,
  Trash2,
  Upload,
  X,
} from 'lucide-react';
import { api, onWailsEvent } from '../api';
import { useVideoScrubKeys } from '../hooks/useVideoScrubKeys';
import { StudioExplorer } from './StudioExplorer';
import type {
  AssetItem,
  AssetsScanState,
  ClipCaptionLine,
  ClipsScanState,
  EditorBGMConfig,
  EditorChatMessage,
  EditorChatOption,
  EditorClipItem,
  EditorDirectorState,
  EditorFormatMode,
  EditorImportableClip,
  EditorKinocutStatus,
  EditorNote,
  EditorProgressEvent,
  EditorProject,
  EditorStyleImport,
  EditorStyleProfile,
  StudioLocalBrowseResult,
  StudioTurnAttachment,
} from '../types';

interface EditorViewProps {
  assets?: AssetsScanState;
  clipsScan?: ClipsScanState;
  onRefreshMergedAssets: () => Promise<void>;
  onBrowseLocalFolder: (dirPath: string) => Promise<StudioLocalBrowseResult>;
  onPickLocalFolder: (defaultDir: string) => Promise<StudioLocalBrowseResult>;
  onHydrateAsset: (itemKey: string) => Promise<StudioTurnAttachment>;
  onResolveLocalURL: (localPath: string) => Promise<string>;
  onResolveBatchURLs: (paths: string[]) => Promise<Record<string, string>>;
  onOpenPath: (path: string) => Promise<void>;
  onOpenExport: () => void;
}

type LeftTab = 'clips' | 'assets';
type RightTab = 'chat' | 'notes' | 'captions' | 'tweaks';
type PlayerTab = 'draft' | 'clip';

const ASPECT_PRESETS: { id: string; label: string; sub: string; w: number; h: number }[] = [
  { id: '16:9', label: '16:9', sub: 'Landscape', w: 16, h: 9 },
  { id: '9:16', label: '9:16', sub: 'Short / Reel', w: 9, h: 16 },
  { id: '4:3', label: '4:3', sub: 'Classic', w: 4, h: 3 },
  { id: '3:4', label: '3:4', sub: 'Portrait', w: 3, h: 4 },
  { id: '1:1', label: '1:1', sub: 'Square', w: 1, h: 1 },
];

function parseAspectRatio(fmt?: string): { w: number; h: number; label: string } {
  const raw = (fmt || '9:16').trim().toLowerCase().replace('x', ':');
  const parts = raw.split(':');
  if (parts.length === 2) {
    const w = Number(parts[0]);
    const h = Number(parts[1]);
    if (Number.isFinite(w) && Number.isFinite(h) && w > 0 && h > 0) {
      return { w, h, label: `${parts[0].trim()}:${parts[1].trim()}` };
    }
  }
  return { w: 9, h: 16, label: '9:16' };
}

function AspectRatioIcon({
  w,
  h,
  size = 18,
  dashed = false,
}: {
  w: number;
  h: number;
  size?: number;
  dashed?: boolean;
}) {
  const safeW = w > 0 ? w : 1;
  const safeH = h > 0 ? h : 1;
  const boxW = safeW >= safeH ? size : Math.max(6, Math.round((size * safeW) / safeH));
  const boxH = safeH >= safeW ? size : Math.max(6, Math.round((size * safeH) / safeW));
  return (
    <span
      className="inline-flex items-center justify-center shrink-0"
      style={{ width: size, height: size }}
    >
      <span
        className={`rounded-[3px] border-[1.5px] ${dashed ? 'border-dashed' : ''}`}
        style={{ width: boxW, height: boxH, borderColor: 'currentColor' }}
      />
    </span>
  );
}

const IMAGE_EXT_RE = /\.(png|jpe?g|gif|webp|bmp|svg)$/i;

function isImagePath(p?: string): boolean {
  return Boolean(p && IMAGE_EXT_RE.test(p));
}

function basename(p: string): string {
  const parts = p.split(/[\\/]/);
  return parts[parts.length - 1] || p;
}

const LAYOUT_KEY = 'shortflow.editor.layout.v2';

interface EditorLayout {
  leftW: number;
  rightW: number;
  storyboardH: number;
  notesH: number;
  storyboardCollapsed: boolean;
}

interface EditorPulseEvent {
  id: string;
  detail: string;
  timestamp: string;
}

function loadLayout(): EditorLayout {
  try {
    const raw = localStorage.getItem(LAYOUT_KEY);
    if (raw) {
      const p = JSON.parse(raw);
      return {
        leftW: Math.max(180, Math.min(440, Number(p.leftW) || 260)),
        rightW: Math.max(240, Math.min(540, Number(p.rightW) || 330)),
        storyboardH: Math.max(84, Math.min(320, Number(p.storyboardH) || 112)),
        notesH: Math.max(96, Math.min(320, Number(p.notesH) || 142)),
        storyboardCollapsed: Boolean(p.storyboardCollapsed),
      };
    }
  } catch {
    // ignore storage errors
  }
  return { leftW: 260, rightW: 330, storyboardH: 112, notesH: 142, storyboardCollapsed: false };
}

const BORROW_SLOTS = [
  { id: 'pacing', label: 'Pacing' },
  { id: 'caption_timing', label: 'Caption timing' },
  { id: 'caption_look', label: 'Caption look' },
  { id: 'memes_sfx', label: 'Memes / SFX' },
  { id: 'framing', label: 'Framing' },
];

function fmtTime(sec: number): string {
  const s = Math.max(0, Math.floor(sec || 0));
  const m = Math.floor(s / 60);
  const rem = s % 60;
  return `${String(m).padStart(2, '0')}:${String(rem).padStart(2, '0')}`;
}

function fmtSizeMB(bytes?: number): string {
  if (!bytes || bytes <= 0) return '';
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function EditorView({
  assets,
  clipsScan,
  onRefreshMergedAssets,
  onBrowseLocalFolder,
  onPickLocalFolder,
  onHydrateAsset,
  onResolveLocalURL,
  onResolveBatchURLs,
  onOpenPath,
  onOpenExport,
}: EditorViewProps) {
  const [layout, setLayout] = useState<EditorLayout>(loadLayout);
  const [leftTab, setLeftTab] = useState<LeftTab>('clips');
  const [projects, setProjects] = useState<EditorProject[]>([]);
  const [activeProject, setActiveProject] = useState<EditorProject | null>(null);
  const [notes, setNotes] = useState<EditorNote[]>([]);
  const [chatMsgs, setChatMsgs] = useState<EditorChatMessage[]>([]);
  const [chatInput, setChatInput] = useState('');
  const [chatBusy, setChatBusy] = useState(false);

  const [styles, setStyles] = useState<EditorStyleProfile[]>([]);
  const [kinocut, setKinocut] = useState<EditorKinocutStatus | null>(null);
  const [activeVersion, setActiveVersion] = useState(1);

  const [playerTab, setPlayerTab] = useState<PlayerTab>('clip');
  const [draftPreviewUrl, setDraftPreviewUrl] = useState('');
  const [clipPreviewUrl, setClipPreviewUrl] = useState('');
  const [clipPreviewErr, setClipPreviewErr] = useState('');
  const [clipCaptions, setClipCaptions] = useState<ClipCaptionLine[]>([]);
  const [ccEnabled, setCcEnabled] = useState(true);

  const [videoDuration, setVideoDuration] = useState(0);
  const [currentTime, setCurrentTime] = useState(0);
  const [safeZoneOn, setSafeZoneOn] = useState(true);
  const [rightTab, setRightTab] = useState<RightTab>('chat');
  const [selectedClipId, setSelectedClipId] = useState('');
  const [activeSceneId, setActiveSceneId] = useState('scene-1');

  const [newProjOpen, setNewProjOpen] = useState(false);
  const [newProjTitle, setNewProjTitle] = useState('');
  const [newProjFormat, setNewProjFormat] = useState<EditorFormatMode>('9:16');
  const [newProjCustomMode, setNewProjCustomMode] = useState(false);
  const [newProjCustomW, setNewProjCustomW] = useState('4');
  const [newProjCustomH, setNewProjCustomH] = useState('5');
  const [newProjBrief, setNewProjBrief] = useState('');
  const [defaultProjectsDir, setDefaultProjectsDir] = useState('');
  const [newProjLocation, setNewProjLocation] = useState('');

  const [ratioMenuOpen, setRatioMenuOpen] = useState(false);
  const [topCustomW, setTopCustomW] = useState('4');
  const [topCustomH, setTopCustomH] = useState('5');
  const [viewportSize, setViewportSize] = useState<{ w: number; h: number }>({ w: 0, h: 0 });

  const [styleMixOpen, setStyleMixOpen] = useState(false);

  // Selective Clips Studio Import Modal
  const [importModalOpen, setImportModalOpen] = useState(false);
  const [importProjectId, setImportProjectId] = useState('');
  const [importLoading, setImportLoading] = useState(false);
  const [importClips, setImportClips] = useState<EditorImportableClip[]>([]);
  const [importSelected, setImportSelected] = useState<Record<string, boolean>>({});
  const [importErr, setImportErr] = useState('');

  const [noteText, setNoteText] = useState('');
  const [noteKind, setNoteKind] = useState('feedback');
  const [noteAttachPath, setNoteAttachPath] = useState('');
  const [noteThumbs, setNoteThumbs] = useState<Record<string, string>>({});
  const [chatRefs, setChatRefs] = useState<{ path: string; name: string }[]>([]);
  const [bgm, setBgm] = useState<EditorBGMConfig>({ volumeDb: -18, enabled: false });
  const [rendering, setRendering] = useState(false);
  const [statusMsg, setStatusMsg] = useState('');
  const [errorMsg, setErrorMsg] = useState('');
  const [stagedDecision, setStagedDecision] = useState<Record<string, 'approved' | 'swapped'>>({});

  // Studio-style AI Pulse state
  const [pulseOpen, setPulseOpen] = useState(true);
  const [pulseTraceOpen, setPulseTraceOpen] = useState(false);
  const [pulseDoing, setPulseDoing] = useState('Idle');
  const [pulseState, setPulseState] = useState<EditorDirectorState>({});
  const [pulseEvents, setPulseEvents] = useState<EditorPulseEvent[]>([]);
  const [activeTaskId, setActiveTaskId] = useState('');

  const [dragState, setDragState] = useState<{ sceneId: string; clipId: string } | null>(null);

  const pushPulseEvent = useCallback((detail: string, doing?: string) => {
    if (doing !== undefined) setPulseDoing(doing);
    setPulseEvents((prev) => [
      ...prev.slice(-24),
      {
        id: `${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
        detail,
        timestamp: new Date().toISOString(),
      },
    ]);
  }, []);

  const videoRef = useRef<HTMLVideoElement | null>(null);
  const viewportRef = useRef<HTMLDivElement | null>(null);
  const chatEndRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const el = viewportRef.current;
    if (!el) return;
    const update = () => {
      setViewportSize({ w: el.clientWidth, h: el.clientHeight });
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const activePreviewUrl = playerTab === 'draft' ? draftPreviewUrl : clipPreviewUrl;
  useVideoScrubKeys(videoRef, Boolean(activePreviewUrl));

  useEffect(() => {
    try {
      localStorage.setItem(LAYOUT_KEY, JSON.stringify(layout));
    } catch {
      // ignore storage errors
    }
  }, [layout]);

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [chatMsgs.length]);

  useEffect(() => {
    return onWailsEvent<EditorProgressEvent>('shortflow:editor-progress', (ev) => {
      if (!ev || (activeProject && ev.projectId && ev.projectId !== activeProject.id)) return;
      if (ev.taskId) setActiveTaskId(ev.taskId);
      if (ev.doing) setPulseDoing(ev.doing);
      if (ev.understanding || ev.doing || ev.next) {
        setPulseState((prev) => ({
          ...prev,
          understanding: ev.understanding || prev.understanding,
          doing: ev.doing || prev.doing,
          next: ev.next || prev.next,
        }));
      }
      if (ev.detail) {
        setPulseEvents((prev) => [
          ...prev.slice(-39),
          {
            id: `${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
            detail: ev.detail,
            timestamp: ev.timestamp || new Date().toISOString(),
          },
        ]);
      }
    });
  }, [activeProject?.id]);

  const startResize = (
    which: 'left' | 'right' | 'storyboard' | 'notes',
    e: React.MouseEvent
  ) => {
    e.preventDefault();
    const startX = e.clientX;
    const startY = e.clientY;
    const init = layout;

    const onMove = (ev: MouseEvent) => {
      if (which === 'left') {
        const next = Math.max(180, Math.min(440, init.leftW + (ev.clientX - startX)));
        setLayout((cur) => ({ ...cur, leftW: next }));
      } else if (which === 'right') {
        const next = Math.max(240, Math.min(540, init.rightW + (startX - ev.clientX)));
        setLayout((cur) => ({ ...cur, rightW: next }));
      } else if (which === 'storyboard') {
        const next = Math.max(84, Math.min(320, init.storyboardH + (startY - ev.clientY)));
        setLayout((cur) => ({ ...cur, storyboardH: next }));
      } else {
        const next = Math.max(90, Math.min(300, init.notesH + (startY - ev.clientY)));
        setLayout((cur) => ({ ...cur, notesH: next }));
      }
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  const draftAssets = useMemo<AssetItem[]>(() => {
    const groups = assets?.drafts ?? [];
    const out: AssetItem[] = [];
    for (const g of groups) {
      for (const item of g.items ?? []) out.push(item);
    }
    return out;
  }, [assets]);

  const baseStyle = useMemo<EditorStyleProfile | undefined>(() => {
    const baseId = activeProject?.styleMix?.base || 'channel-dna';
    return (
      styles.find((s) => s.id === baseId) ?? styles.find((s) => s.source === 'self') ?? styles[0]
    );
  }, [styles, activeProject?.styleMix?.base]);

  const referenceStyles = useMemo(() => styles.filter((s) => s.source === 'reference'), [styles]);

  const activeClip = useMemo<EditorClipItem | undefined>(() => {
    if (!activeProject) return undefined;
    for (const sc of activeProject.scenes ?? []) {
      for (const c of sc.clips ?? []) {
        if (c.id === selectedClipId) return c;
      }
    }
    return activeProject.scenes?.[0]?.clips?.[0];
  }, [activeProject, selectedClipId]);

  const activeCaptionLine = useMemo<ClipCaptionLine | undefined>(() => {
    if (!ccEnabled || playerTab !== 'clip' || clipCaptions.length === 0) return undefined;
    // Match against clip-local time OR video-absolute time if trimStartSec was used
    const t = currentTime;
    return clipCaptions.find((ln) => t >= ln.startSec && t <= ln.endSec);
  }, [ccEnabled, playerTab, clipCaptions, currentTime]);

  const versionNumbers = useMemo(() => {
    const set = new Set<number>([1]);
    if (activeProject?.activeVersion) set.add(activeProject.activeVersion);
    for (const v of activeProject?.versions ?? []) {
      if (v.version > 0) set.add(v.version);
    }
    return Array.from(set).sort((a, b) => a - b);
  }, [activeProject]);

  // Register selected clip's actual local video file + load its saved captions whenever selection changes
  useEffect(() => {
    let cancelled = false;
    if (!activeProject || !activeClip) {
      setClipPreviewUrl('');
      setClipPreviewErr('');
      setClipCaptions([]);
      return;
    }
    setClipPreviewErr('');
    if (activeClip.sourcePath) {
      api
        .editorRegisterLocalMedia(activeClip.sourcePath)
        .then((url) => {
          if (!cancelled) setClipPreviewUrl(url);
        })
        .catch((err: any) => {
          if (!cancelled) {
            setClipPreviewUrl('');
            setClipPreviewErr(err?.message || String(err));
          }
        });
    } else {
      setClipPreviewUrl('');
      setClipPreviewErr('No local source path stored for this clip.');
    }
    api
      .editorLoadClipCaptions(activeProject.id, activeClip.id)
      .then((lines) => {
        if (!cancelled) setClipCaptions(Array.isArray(lines) ? lines : []);
      })
      .catch(() => {
        if (!cancelled) setClipCaptions([]);
      });
    return () => {
      cancelled = true;
    };
  }, [activeProject?.id, activeClip?.id, activeClip?.sourcePath]);

  // Resolve loopback preview URLs for any image/GIF attachments in notes + pending note attachment
  useEffect(() => {
    const paths = new Set<string>();
    if (noteAttachPath && isImagePath(noteAttachPath)) paths.add(noteAttachPath);
    for (const n of notes) {
      if (n.assetPath && isImagePath(n.assetPath)) paths.add(n.assetPath);
    }
    const missing = Array.from(paths).filter((p) => !noteThumbs[p]);
    if (missing.length === 0) return;
    let cancelled = false;
    Promise.all(
      missing.map(async (p) => {
        try {
          const url = await api.editorRegisterLocalMedia(p);
          return [p, url] as const;
        } catch {
          return [p, ''] as const;
        }
      })
    ).then((pairs) => {
      if (cancelled) return;
      setNoteThumbs((prev) => {
        const next = { ...prev };
        for (const [k, v] of pairs) {
          if (v) next[k] = v;
        }
        return next;
      });
    });
    return () => {
      cancelled = true;
    };
  }, [notes, noteAttachPath]); // eslint-disable-line react-hooks/exhaustive-deps

  const totalClipCount = useMemo(
    () => (activeProject?.scenes ?? []).reduce((acc, sc) => acc + (sc.clips?.length ?? 0), 0),
    [activeProject]
  );

  const pulseUnderstanding = useMemo(() => {
    if (pulseState.understanding) return pulseState.understanding;
    if (!activeProject) return 'No active project yet.';
    const refs = activeProject.styleMix?.imports?.length ?? 0;
    const vibePart = activeProject.vibe ? `, vibe=${activeProject.vibe}` : '';
    const refPart = refs > 0 ? ` + ${refs} ref overlay(s)` : '';
    return `${activeProject.title} (${activeProject.format}${vibePart}) · ${totalClipCount} clip(s) · ${baseStyle?.label || 'Channel DNA'}${refPart}`;
  }, [pulseState.understanding, activeProject, totalClipCount, baseStyle?.label]);

  const pulseNext = useMemo(() => {
    if (pulseState.next) return pulseState.next;
    if (!activeProject) return 'Create or pick a project in the top bar.';
    if (totalClipCount === 0) return 'Add local clips or import from Clips Studio.';
    if (!draftPreviewUrl) return `Click "Edit Now" to let the AI build v${activeVersion}.`;
    return `Review v${activeVersion} draft, add notes, or export to pipeline.`;
  }, [pulseState.next, activeProject, totalClipCount, draftPreviewUrl, activeVersion]);

  const pulseRunning = rendering || chatBusy || importLoading;

  const loadProjectDetails = useCallback(async (projectId: string, preferredVersion?: number) => {
    try {
      setErrorMsg('');
      pushPulseEvent(`Loading project ${projectId}...`, 'Loading project');
      const [proj, loadedNotes, loadedChat, dState, loadedBgm] = await Promise.all([
        api.editorLoadProject(projectId),
        api.editorLoadNotes(projectId),
        api.editorLoadChat(projectId),
        api.editorLoadDirectorState(projectId),
        api.editorGetBGM(projectId),
      ]);
      const ver = preferredVersion ?? (proj.activeVersion > 0 ? proj.activeVersion : 1);
      setActiveProject(proj);
      setPulseState(dState || {});
      setBgm(loadedBgm || { volumeDb: -18, enabled: false });
      setActiveSceneId(proj.scenes?.[0]?.id || 'scene-1');
      const firstClip = proj.scenes?.[0]?.clips?.[0];
      setSelectedClipId(firstClip?.id || '');
      setNotes(Array.isArray(loadedNotes) ? loadedNotes : []);
      setChatMsgs(Array.isArray(loadedChat) ? loadedChat : []);
      setActiveVersion(ver);
      const draftUrl = await api.editorGetDraftPreviewURL(proj.id, ver);
      setDraftPreviewUrl(draftUrl || '');
      // Prefer Draft tab if a draft exists, otherwise jump right to Source Clip playback
      setPlayerTab(draftUrl ? 'draft' : 'clip');
      pushPulseEvent(
        `Loaded "${proj.title}" (${loadedNotes?.length ?? 0} notes, ${draftUrl ? `v${ver} draft ready` : 'no draft yet'})`,
        'Idle'
      );
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
      pushPulseEvent(`Load error: ${err?.message || String(err)}`, 'Error');
    }
  }, [pushPulseEvent]);

  const refreshAll = useCallback(async () => {
    try {
      const [projList, styleList, kino, defDir] = await Promise.all([
        api.editorListProjects(),
        api.editorListStyles(),
        api.editorGetKinocutStatus(),
        api.editorGetDefaultProjectsDir(),
      ]);
      setProjects(Array.isArray(projList) ? projList : []);
      setStyles(Array.isArray(styleList) ? styleList : []);
      setKinocut(kino);
      if (defDir) {
        setDefaultProjectsDir(defDir);
        setNewProjLocation((prev) => prev || defDir);
      }
      if (projList?.length && !activeProject) {
        await loadProjectDetails(projList[0].id);
      }
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  }, [activeProject, loadProjectDetails]);

  useEffect(() => {
    refreshAll();
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const saveProject = async (next: EditorProject, msg?: string) => {
    setErrorMsg('');
    try {
      await api.editorSaveProject(next);
      setActiveProject(next);
      setProjects((prev) => {
        const rest = prev.filter((p) => p.id !== next.id);
        return [next, ...rest];
      });
      if (msg) setStatusMsg(msg);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleCreateProject = async () => {
    const title = newProjTitle.trim();
    if (!title) return;
    let fmt = newProjFormat;
    if (newProjCustomMode) {
      const cw = Number(newProjCustomW);
      const ch = Number(newProjCustomH);
      if (!Number.isFinite(cw) || !Number.isFinite(ch) || cw <= 0 || ch <= 0) {
        setErrorMsg('Custom aspect ratio width and height must be positive numbers.');
        return;
      }
      fmt = `${newProjCustomW.trim()}:${newProjCustomH.trim()}`;
    }
    setErrorMsg('');
    try {
      const created = await api.editorCreateProjectAt(
        title,
        fmt,
        newProjBrief.trim(),
        newProjLocation.trim()
      );
      setNewProjOpen(false);
      setNewProjTitle('');
      setNewProjBrief('');
      setNewProjCustomMode(false);
      setNewProjLocation(defaultProjectsDir);
      setProjects((prev) => [created, ...prev]);
      await loadProjectDetails(created.id, 1);
      setStatusMsg(`Created project "${created.title}" (${fmt})`);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleSwitchVersion = async (ver: number) => {
    setActiveVersion(ver);
    setPlayerTab('draft');
    if (!activeProject) return;
    const url = await api.editorGetDraftPreviewURL(activeProject.id, ver);
    setDraftPreviewUrl(url || '');
    setCurrentTime(0);
  };

  const handleRender = async (resume: boolean) => {
    if (!activeProject) return;
    setRendering(true);
    setErrorMsg('');
    const actionLabel = resume ? `Resuming v${activeVersion} render...` : `Rendering v${activeVersion} draft via Kinocut...`;
    setStatusMsg(actionLabel);
    pushPulseEvent(actionLabel, `Rendering v${activeVersion}`);
    try {
      const url = await api.editorRenderVersion(activeProject.id, activeVersion, resume);
      setDraftPreviewUrl(url);
      setPlayerTab('draft');
      setStatusMsg(`Draft v${activeVersion} ready (127.0.0.1 HTTP Range stream).`);
      pushPulseEvent(`Draft v${activeVersion} rendered and mounted on loopback server`, 'Idle');
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
      setStatusMsg('');
      pushPulseEvent(`Render failed: ${err?.message || String(err)}`, 'Render error');
    } finally {
      setRendering(false);
    }
  };

  const handleAddLocalClips = async () => {
    if (!activeProject) {
      setErrorMsg('Create or select a project first.');
      return;
    }
    try {
      const picked = await api.editorPickLocalClips();
      if (!picked || picked.length === 0) return;
      const scenes = (activeProject.scenes ?? []).map((sc, idx) => {
        if (sc.id === activeSceneId || (!activeSceneId && idx === 0)) {
          return { ...sc, clips: [...(sc.clips ?? []), ...picked] };
        }
        return sc;
      });
      await saveProject({ ...activeProject, scenes }, `Added ${picked.length} local clip(s).`);
      pushPulseEvent(`Added ${picked.length} local clip(s) to ${activeSceneId}`, 'Idle');
      if (picked[0]) {
        setSelectedClipId(picked[0].id);
        setPlayerTab('clip');
      }
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const openImportModal = async () => {
    if (!activeProject) {
      setErrorMsg('Create or select a project first.');
      return;
    }
    setImportModalOpen(true);
    setImportErr('');
    setImportClips([]);
    setImportSelected({});
    const firstId = clipsScan?.projects?.[0]?.id || '';
    setImportProjectId(firstId);
    if (firstId) {
      await inspectImportProject(firstId);
    }
  };

  const inspectImportProject = async (clipsProjectId: string) => {
    setImportProjectId(clipsProjectId);
    setImportLoading(true);
    setImportErr('');
    setImportClips([]);
    setImportSelected({});
    try {
      const list = await api.editorInspectClipsProject(clipsProjectId);
      const safe = Array.isArray(list) ? list : [];
      setImportClips(safe);
      const sel: Record<string, boolean> = {};
      for (const c of safe) {
        if (c.localExists) sel[c.id] = true;
      }
      setImportSelected(sel);
    } catch (err: any) {
      setImportErr(err?.message || String(err));
    } finally {
      setImportLoading(false);
    }
  };

  const handleConfirmImportClips = async () => {
    if (!activeProject) return;
    const chosen = importClips.filter((c) => importSelected[c.id] && c.localExists && c.localPath);
    if (chosen.length === 0) return;

    const now = Date.now();
    const newItems: EditorClipItem[] = [];
    for (let i = 0; i < chosen.length; i++) {
      const c = chosen[i];
      const clipId = `cs-${now}-${i}`;
      const transcriptPreview =
        c.lines && c.lines.length > 0
          ? c.lines
              .slice(0, 2)
              .map((l) => l.text)
              .join(' ')
          : c.reason || '';
      newItems.push({
        id: clipId,
        sourcePath: c.localPath!,
        sourceOrigin: 'clips_studio',
        label: c.title || `Clip ${i + 1}`,
        trimStartSec: 0,
        trimEndSec: 0,
        durationSec: c.durationSec || 0,
        transcript: transcriptPreview,
        framingPreset: 'split_facecam_top',
      });
      if (c.lines && c.lines.length > 0) {
        await api.editorSaveClipCaptions(activeProject.id, clipId, c.lines);
      }
    }
    const scenes = (activeProject.scenes ?? []).map((sc, idx) => {
      if (sc.id === activeSceneId || (!activeSceneId && idx === 0)) {
        return { ...sc, clips: [...(sc.clips ?? []), ...newItems] };
      }
      return sc;
    });
    await saveProject(
      { ...activeProject, scenes },
      `Imported ${newItems.length} local clip(s) from Clips Studio.`
    );
    pushPulseEvent(`Imported ${newItems.length} clip(s) from Clips Studio (local files verified)`, 'Idle');
    if (newItems[0]) {
      setSelectedClipId(newItems[0].id);
      setPlayerTab('clip');
    }
    setImportModalOpen(false);
  };

  const handleRemoveClip = async (sceneId: string, clipId: string) => {
    if (!activeProject) return;
    try {
      const updated = await api.editorRemoveClip(activeProject.id, sceneId, clipId);
      setActiveProject(updated);
      if (selectedClipId === clipId) {
        const nextFirst = updated.scenes?.flatMap((s) => s.clips ?? [])[0];
        setSelectedClipId(nextFirst?.id || '');
      }
      setStatusMsg('Removed clip from storyboard.');
      pushPulseEvent(`Removed clip ${clipId} from ${sceneId}`, 'Idle');
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleStagedAction = async (item: AssetItem, action: 'approved' | 'swapped') => {
    if (!activeProject) {
      setErrorMsg('Create or select a project first.');
      return;
    }
    try {
      await api.editorRecordLearning({
        project: activeProject.id,
        origin: 'self',
        vibe: activeProject.vibe || '',
        beat: activeProject.brief?.slice(0, 60) || '',
        kind: item.previewKind === 'audio' ? 'sfx' : 'meme',
        asset: item.localPath || item.key,
        action,
      });
      setStagedDecision((prev) => ({ ...prev, [item.key]: action }));
      setStatusMsg(
        action === 'approved'
          ? `Approved ${item.fileName} -> logged to editing-learnings.jsonl`
          : `Marked ${item.fileName} for swap -> logged to editing-learnings.jsonl`
      );
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleAddNote = async () => {
    if (!activeProject || (!noteText.trim() && !noteAttachPath)) return;
    try {
      const updated = await api.editorAddNote(activeProject.id, {
        timestampSec: Math.round(currentTime * 10) / 10,
        author: 'user',
        kind: noteKind,
        text: noteText.trim() || `Attached ${basename(noteAttachPath)}`,
        assetPath: noteAttachPath || undefined,
        resolved: false,
      });
      setNotes(Array.isArray(updated) ? updated : []);
      setNoteText('');
      setNoteAttachPath('');
      setStatusMsg(`Added note at ${fmtTime(currentTime)}`);
      pushPulseEvent(`Added note at ${fmtTime(currentTime)}`, 'Idle');
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleDeleteNote = async (noteId: string) => {
    if (!activeProject) return;
    try {
      const updated = await api.editorDeleteNote(activeProject.id, noteId);
      setNotes(Array.isArray(updated) ? updated : []);
      pushPulseEvent('Removed timeline note', 'Idle');
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handlePickNoteAttachment = async () => {
    try {
      const p = await api.editorPickNoteAttachment();
      if (p) setNoteAttachPath(p);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleSaveBGM = async (next: EditorBGMConfig) => {
    if (!activeProject) return;
    setBgm(next);
    try {
      await api.editorSaveBGM(activeProject.id, next);
      pushPulseEvent(
        next.enabled && next.path ? `BGM set: ${next.name || basename(next.path)}` : 'Updated BGM settings',
        'Idle'
      );
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handlePickBGM = async () => {
    if (!activeProject) {
      setErrorMsg('Create or select a project first.');
      return;
    }
    try {
      const p = await api.editorPickBGM();
      if (!p) return;
      await handleSaveBGM({
        ...bgm,
        path: p,
        name: basename(p),
        enabled: true,
      });
      setStatusMsg(`BGM attached: ${basename(p)}`);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleAttachFromExplorer = (att: StudioTurnAttachment) => {
    if (!att.localPath) return;
    if (rightTab === 'notes') {
      setNoteAttachPath(att.localPath);
      setStatusMsg(`Attached ${att.name} to pending note.`);
    } else {
      setChatRefs((prev) =>
        prev.some((r) => r.path === att.localPath) ? prev : [...prev, { path: att.localPath, name: att.name }]
      );
      setRightTab('chat');
      setStatusMsg(`Referenced ${att.name} in Director Chat.`);
    }
  };

  const handleChatTurn = async (text: string, opt?: EditorChatOption) => {
    if (!activeProject || chatBusy) return;
    let sendText = text.trim() || opt?.label || '';
    if (!sendText && !opt && chatRefs.length === 0) return;
    if (chatRefs.length > 0) {
      const refLine = chatRefs.map((r) => `${r.name}: ${r.path}`).join('; ');
      sendText = `${sendText}\n[Referenced assets: ${refLine}]`.trim();
      setChatRefs([]);
    }
    setChatBusy(true);
    setPulseTraceOpen(true);
    setErrorMsg('');
    pushPulseEvent(`Starting AI Director turn: "${sendText.slice(0, 72)}"`, 'Running AI Director...');
    try {
      const res = await api.editorSendBriefTurn(
        activeProject.id,
        sendText,
        opt?.kind || 'free',
        opt?.value || sendText
      );
      setChatMsgs(Array.isArray(res.messages) ? res.messages : []);
      if (res.project) {
        setActiveProject(res.project);
        if (res.project.activeVersion > 0) setActiveVersion(res.project.activeVersion);
      }
      if (Array.isArray(res.notes)) setNotes(res.notes);
      if (res.pulse) {
        setPulseState(res.pulse);
        if (res.pulse.doing) setPulseDoing(res.pulse.doing);
      } else {
        setPulseDoing('Idle');
      }
      if (res.renderedUrl) {
        setDraftPreviewUrl((prev) => {
          if (res.renderedUrl && res.renderedUrl !== prev) {
            setPlayerTab('draft');
          }
          return res.renderedUrl || prev;
        });
      }
      setChatInput('');
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
      pushPulseEvent(`Director error: ${err?.message || String(err)}`, 'Error');
    } finally {
      setChatBusy(false);
      setActiveTaskId('');
    }
  };

  const handleClearChat = async () => {
    if (!activeProject) return;
    try {
      const reset = await api.editorClearChat(activeProject.id);
      setChatMsgs(Array.isArray(reset) ? reset : []);
      setPulseState({});
      setPulseDoing('Idle');
      setPulseEvents([]);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleDropClip = async (sceneId: string, targetClipId: string) => {
    if (
      !activeProject ||
      !dragState ||
      dragState.sceneId !== sceneId ||
      dragState.clipId === targetClipId
    ) {
      setDragState(null);
      return;
    }
    const scene = activeProject.scenes.find((s) => s.id === sceneId);
    if (!scene) {
      setDragState(null);
      return;
    }
    const ids = (scene.clips ?? []).map((c) => c.id);
    const fromIdx = ids.indexOf(dragState.clipId);
    const toIdx = ids.indexOf(targetClipId);
    if (fromIdx === -1 || toIdx === -1) {
      setDragState(null);
      return;
    }
    ids.splice(fromIdx, 1);
    ids.splice(toIdx, 0, dragState.clipId);
    setDragState(null);
    try {
      const updated = await api.editorReorderClips(activeProject.id, sceneId, ids);
      setActiveProject(updated);
      setStatusMsg('Storyboard order saved.');
      pushPulseEvent(`Reordered clips in ${sceneId}`, 'Idle');
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleAddScene = async () => {
    if (!activeProject) return;
    const nextIdx = (activeProject.scenes?.length ?? 0) + 1;
    const nextScene = { id: `scene-${Date.now()}`, title: `Chapter ${nextIdx}`, clips: [] };
    await saveProject(
      { ...activeProject, scenes: [...(activeProject.scenes ?? []), nextScene] },
      `Added ${nextScene.title}`
    );
    setActiveSceneId(nextScene.id);
  };

  const toggleBorrowSlot = async (ref: EditorStyleProfile, slotId: string) => {
    if (!activeProject) return;
    const imports: EditorStyleImport[] = [...(activeProject.styleMix?.imports ?? [])];
    const existingIdx = imports.findIndex((i) => i.profileId === ref.id);
    if (existingIdx >= 0) {
      const cur = imports[existingIdx];
      const has = cur.borrow.includes(slotId);
      const nextBorrow = has ? cur.borrow.filter((b) => b !== slotId) : [...cur.borrow, slotId];
      if (nextBorrow.length === 0) imports.splice(existingIdx, 1);
      else imports[existingIdx] = { ...cur, borrow: nextBorrow };
    } else {
      imports.push({ profileId: ref.id, label: ref.label, borrow: [slotId], weight: 0.7 });
    }
    await saveProject({
      ...activeProject,
      styleMix: { base: activeProject.styleMix?.base || 'channel-dna', imports },
    });
  };

  const handleUpdateClipTrim = async (
    clipId: string,
    field: 'trimStartSec' | 'trimEndSec',
    val: number
  ) => {
    if (!activeProject) return;
    const scenes = (activeProject.scenes ?? []).map((sc) => ({
      ...sc,
      clips: (sc.clips ?? []).map((c) => (c.id === clipId ? { ...c, [field]: val } : c)),
    }));
    await saveProject({ ...activeProject, scenes });
  };

  const handleSaveBaseStyleTweak = async (patch: { yPositionPct?: number; bgmDuckDb?: number }) => {
    if (!baseStyle) return;
    const next: EditorStyleProfile = {
      ...baseStyle,
      constants: {
        ...baseStyle.constants,
        captions: {
          ...baseStyle.constants.captions,
          yPositionPct: patch.yPositionPct ?? baseStyle.constants.captions.yPositionPct,
        },
        audio: {
          ...baseStyle.constants.audio,
          bgmDuckDb: patch.bgmDuckDb ?? baseStyle.constants.audio.bgmDuckDb,
        },
      },
    };
    try {
      await api.editorSaveStyle(next);
      setStyles((prev) => {
        const idx = prev.findIndex((s) => s.id === next.id);
        if (idx === -1) return [next, ...prev];
        const copy = [...prev];
        copy[idx] = next;
        return copy;
      });
      setStatusMsg('Saved Channel DNA quick tweak.');
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const safeTop = baseStyle?.constants?.safeZone?.topPct ?? 12;
  const safeBottom = baseStyle?.constants?.safeZone?.bottomPct ?? 22;
  const safeRight = baseStyle?.constants?.safeZone?.rightPct ?? 16;
  const readyImportCount = importClips.filter((c) => c.localExists && importSelected[c.id]).length;

  const activeRatio = useMemo(
    () => parseAspectRatio(activeProject?.format),
    [activeProject?.format]
  );
  const isPortrait = activeRatio.h > activeRatio.w;

  // Compute exact pixel frame strictly fitting inside the measured center viewport without overflow or distortion.
  const fittedFrame = useMemo(() => {
    const pad = 16;
    const availW = Math.max(0, viewportSize.w - pad);
    const availH = Math.max(0, viewportSize.h - pad);
    if (availW <= 0 || availH <= 0) return null;
    const target = activeRatio.w / activeRatio.h;
    let width = availW;
    let height = width / target;
    if (height > availH) {
      height = availH;
      width = height * target;
    }
    return { width: Math.floor(width), height: Math.floor(height) };
  }, [viewportSize.w, viewportSize.h, activeRatio.w, activeRatio.h]);

  return (
    <div className="h-full flex flex-col min-h-0">
      {/* Top Bar */}
      <div
        className="px-3 py-2 border-b flex items-center justify-between gap-2 shrink-0 flex-wrap"
        style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center gap-2 min-w-0">
          <div
            className="w-7 h-7 rounded-lg flex items-center justify-center shrink-0"
            style={{ background: 'var(--accent-soft)', color: 'var(--accent)' }}
          >
            <Scissors size={14} />
          </div>
          <select
            value={activeProject?.id ?? ''}
            onChange={(e) => {
              if (e.target.value) loadProjectDetails(e.target.value);
            }}
            className="px-2.5 py-1.5 rounded-lg border text-xs font-medium max-w-[190px] outline-none"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            {projects.length === 0 && <option value="">No projects yet</option>}
            {projects.map((p) => (
              <option key={p.id} value={p.id}>
                {p.title}
              </option>
            ))}
          </select>

          <button
            type="button"
            onClick={() => {
              setNewProjLocation((prev) => prev || defaultProjectsDir);
              setNewProjOpen(true);
            }}
            className="px-2.5 py-1.5 rounded-lg border text-xs font-medium flex items-center gap-1 hover:opacity-85"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <Plus size={12} /> New
          </button>

          {/* Aspect Ratio Switcher */}
          <div className="relative">
            <button
              type="button"
              disabled={!activeProject}
              onClick={() => setRatioMenuOpen((v) => !v)}
              className="px-2 py-1 rounded-lg border text-[11px] font-medium flex items-center gap-1.5 hover:opacity-85 disabled:opacity-45"
              style={{
                background: 'var(--bg-card)',
                borderColor: ratioMenuOpen ? 'var(--accent)' : 'var(--border-main)',
              }}
              title="Change project aspect ratio"
            >
              <AspectRatioIcon w={activeRatio.w} h={activeRatio.h} size={14} />
              <span>{activeRatio.label}</span>
              <ChevronDown size={11} style={{ color: 'var(--text-muted)' }} />
            </button>

            {ratioMenuOpen && activeProject && (
              <div
                className="absolute left-0 mt-1.5 w-64 rounded-xl border p-2.5 z-40 shadow-xl space-y-2"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                <div className="grid grid-cols-3 gap-1.5">
                  {ASPECT_PRESETS.map((pr) => {
                    const active = activeRatio.label === pr.id;
                    return (
                      <button
                        key={pr.id}
                        type="button"
                        onClick={() => {
                          saveProject({ ...activeProject, format: pr.id }, `Aspect ratio set to ${pr.id}`);
                          setRatioMenuOpen(false);
                        }}
                        className="p-1.5 rounded-lg border flex flex-col items-center gap-1 text-[10px] hover:opacity-90"
                        style={{
                          background: active ? 'var(--accent-soft)' : 'var(--bg-app)',
                          borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                          color: active ? 'var(--accent)' : 'inherit',
                        }}
                      >
                        <AspectRatioIcon w={pr.w} h={pr.h} size={18} />
                        <span className="font-semibold">{pr.label}</span>
                      </button>
                    );
                  })}
                </div>
                <div
                  className="pt-2 border-t flex items-center gap-1.5"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    Custom
                  </span>
                  <input
                    type="number"
                    min={1}
                    value={topCustomW}
                    onChange={(e) => setTopCustomW(e.target.value)}
                    className="w-12 px-1.5 py-0.5 rounded border text-[11px] outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                  <span className="text-[10px]">:</span>
                  <input
                    type="number"
                    min={1}
                    value={topCustomH}
                    onChange={(e) => setTopCustomH(e.target.value)}
                    className="w-12 px-1.5 py-0.5 rounded border text-[11px] outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                  <button
                    type="button"
                    onClick={() => {
                      const w = Number(topCustomW);
                      const h = Number(topCustomH);
                      if (w > 0 && h > 0) {
                        const fmt = `${topCustomW.trim()}:${topCustomH.trim()}`;
                        saveProject({ ...activeProject, format: fmt }, `Aspect ratio set to ${fmt}`);
                        setRatioMenuOpen(false);
                      }
                    }}
                    className="ml-auto px-2 py-0.5 rounded text-[10px] font-semibold"
                    style={{ background: 'var(--accent)', color: '#111' }}
                  >
                    Set
                  </button>
                </div>
              </div>
            )}
          </div>

          {/* Version Switcher */}
          <div className="flex items-center gap-1">
            {versionNumbers.map((ver) => (
              <button
                key={ver}
                type="button"
                disabled={!activeProject}
                onClick={() => handleSwitchVersion(ver)}
                className="px-2 py-1 rounded-md border text-[11px] font-medium"
                style={{
                  background: activeVersion === ver ? 'var(--bg-card)' : 'transparent',
                  borderColor: activeVersion === ver ? 'var(--accent)' : 'var(--border-main)',
                  color: activeVersion === ver ? 'var(--accent)' : 'var(--text-muted)',
                }}
              >
                v{ver}
              </button>
            ))}
          </div>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          {/* Style Mix Pill */}
          <div className="relative">
            <button
              type="button"
              onClick={() => setStyleMixOpen((v) => !v)}
              className="px-2.5 py-1.5 rounded-full border text-[11px] font-medium flex items-center gap-1.5 hover:opacity-85"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <Layers size={12} style={{ color: 'var(--accent)' }} />
              <span>
                {baseStyle?.label || 'Channel DNA'}
                {(activeProject?.styleMix?.imports?.length ?? 0) > 0
                  ? ` + ${activeProject?.styleMix?.imports?.length} ref`
                  : ''}
              </span>
            </button>

            {styleMixOpen && (
              <div
                className="absolute right-0 mt-1.5 w-80 rounded-xl border p-3 z-40 shadow-xl space-y-2.5"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold">Style Mix</span>
                  <button type="button" onClick={() => setStyleMixOpen(false)}>
                    <X size={13} />
                  </button>
                </div>
                <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  Base DNA is always kept. Reference creators are read-only overlays for borrowed
                  slots only.
                </div>
                <select
                  value={activeProject?.styleMix?.base || 'channel-dna'}
                  onChange={(e) => {
                    if (activeProject) {
                      saveProject({
                        ...activeProject,
                        styleMix: { ...activeProject.styleMix, base: e.target.value },
                      });
                    }
                  }}
                  className="w-full px-2 py-1 rounded border text-xs outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  {styles
                    .filter((s) => s.source === 'self')
                    .map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.label}
                      </option>
                    ))}
                </select>
                <div className="space-y-2 pt-1 border-t" style={{ borderColor: 'var(--border-main)' }}>
                  <div
                    className="text-[10px] uppercase tracking-wider font-semibold"
                    style={{ color: 'var(--text-muted)' }}
                  >
                    Reference Overlays ({referenceStyles.length})
                  </div>
                  {referenceStyles.length === 0 ? (
                    <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      No ref-*.json profiles yet. Use shortflow-ai-editor to scan a creator.
                    </div>
                  ) : (
                    referenceStyles.map((ref) => {
                      const imp = activeProject?.styleMix?.imports?.find(
                        (i) => i.profileId === ref.id
                      );
                      return (
                        <div
                          key={ref.id}
                          className="rounded-lg border p-2 space-y-1.5"
                          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                        >
                          <div className="text-[11px] font-medium">{ref.label}</div>
                          <div className="flex flex-wrap gap-1">
                            {BORROW_SLOTS.map((slot) => {
                              const on = Boolean(imp?.borrow?.includes(slot.id));
                              return (
                                <button
                                  key={slot.id}
                                  type="button"
                                  onClick={() => toggleBorrowSlot(ref, slot.id)}
                                  className="px-1.5 py-0.5 rounded border text-[10px]"
                                  style={{
                                    background: on ? 'var(--accent-soft)' : 'transparent',
                                    borderColor: on ? 'var(--accent)' : 'var(--border-main)',
                                    color: on ? 'var(--accent)' : 'var(--text-muted)',
                                  }}
                                >
                                  {slot.label}
                                </button>
                              );
                            })}
                          </div>
                        </div>
                      );
                    })
                  )}
                </div>
              </div>
            )}
          </div>

          <button
            type="button"
            disabled={!activeProject || rendering}
            onClick={() => handleRender(false)}
            className="px-2.5 py-1.5 rounded-lg border text-xs font-medium flex items-center gap-1 hover:opacity-85 disabled:opacity-50"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            title={
              kinocut?.installed
                ? `Kinocut ready: ${kinocut.command}`
                : kinocut?.detail || 'Kinocut not detected on PATH'
            }
          >
            {rendering ? <Loader2 size={12} className="animate-spin" /> : <Play size={12} />}
            Render v{activeVersion}
          </button>

          <span
            className={`w-2 h-2 rounded-full ${kinocut?.installed ? 'bg-emerald-400' : 'bg-amber-400'}`}
            title={
              kinocut?.installed
                ? `Kinocut ${kinocut.version || ''} ready`
                : kinocut?.detail || 'Kinocut not installed'
            }
          />

          <button
            type="button"
            onClick={onOpenExport}
            className="px-2.5 py-1.5 rounded-lg text-xs font-semibold flex items-center gap-1.5 hover:opacity-90"
            style={{ background: 'var(--accent)', color: '#111' }}
          >
            <Upload size={12} /> Final Export
          </button>
        </div>
      </div>

      {/* Status / error strip */}
      {(errorMsg || statusMsg) && (
        <div
          className="px-3 py-1 text-[11px] border-b flex items-center justify-between gap-2 shrink-0"
          style={{
            background: errorMsg ? 'rgba(244,63,94,0.12)' : 'var(--bg-card)',
            borderColor: 'var(--border-main)',
            color: errorMsg ? '#fda4af' : 'var(--text-muted)',
          }}
        >
          <span className="truncate">{errorMsg || statusMsg}</span>
          <button
            type="button"
            onClick={() => {
              setErrorMsg('');
              setStatusMsg('');
            }}
          >
            <X size={12} />
          </button>
        </div>
      )}

      {/* Main 3-Pane Body (Resizable) */}
      <div className="flex-1 flex min-h-0 overflow-hidden">
        {/* Left Pane: Media Bin / Assets Explorer */}
        <div
          className="flex flex-col shrink-0 min-h-0 overflow-hidden"
          style={{ width: layout.leftW, background: 'var(--bg-sidebar)' }}
        >
          <div
            className="p-1.5 border-b grid grid-cols-2 gap-1 shrink-0"
            style={{ borderColor: 'var(--border-main)' }}
          >
            <button
              type="button"
              onClick={() => setLeftTab('clips')}
              className="px-2 py-1 rounded-lg text-[11px] font-medium flex items-center justify-center gap-1"
              style={{
                background: leftTab === 'clips' ? 'var(--bg-card)' : 'transparent',
                color: leftTab === 'clips' ? 'var(--accent)' : 'var(--text-muted)',
              }}
            >
              <Clapperboard size={11} /> Media Bin
            </button>
            <button
              type="button"
              onClick={() => setLeftTab('assets')}
              className="px-2 py-1 rounded-lg text-[11px] font-medium flex items-center justify-center gap-1"
              style={{
                background: leftTab === 'assets' ? 'var(--bg-card)' : 'transparent',
                color: leftTab === 'assets' ? 'var(--accent)' : 'var(--text-muted)',
              }}
            >
              <Layers size={11} /> Assets
            </button>
          </div>

          {leftTab === 'assets' && assets ? (
            <div className="flex-1 min-h-0 overflow-hidden flex flex-col">
              <div
                className="px-2 py-1 text-[10px] border-b shrink-0"
                style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)', background: 'var(--bg-app)' }}
              >
                Click <strong>+</strong> to attach to{' '}
                {rightTab === 'notes' ? 'pending Note' : 'Director Chat'}.
              </div>
              <div className="flex-1 min-h-0 overflow-hidden">
                <StudioExplorer
                  assets={assets}
                  onRefreshMergedAssets={onRefreshMergedAssets}
                  onBrowseLocalFolder={onBrowseLocalFolder}
                  onPickLocalFolder={onPickLocalFolder}
                  onHydrateAsset={onHydrateAsset}
                  onResolveLocalURL={onResolveLocalURL}
                  onResolveBatchURLs={onResolveBatchURLs}
                  onAttachToTurn={handleAttachFromExplorer}
                  onOpenPath={onOpenPath}
                  attachedKeysOrPaths={
                    new Set<string>([
                      ...(noteAttachPath ? [noteAttachPath] : []),
                      ...chatRefs.map((r) => r.path),
                    ])
                  }
                />
              </div>
            </div>
          ) : (
            <>
              <div className="p-2.5 border-b space-y-1.5" style={{ borderColor: 'var(--border-main)' }}>
                <button
                  type="button"
                  onClick={handleAddLocalClips}
                  className="w-full px-2.5 py-1.5 rounded-lg border text-xs font-medium flex items-center gap-1.5 hover:opacity-85"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <FolderPlus size={13} /> Add Local Clips
                </button>
                <button
                  type="button"
                  onClick={openImportModal}
                  className="w-full px-2.5 py-1.5 rounded-lg border text-xs font-medium flex items-center gap-1.5 hover:opacity-85"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <Clapperboard size={13} /> Import from Clips Studio
                </button>
              </div>

              <div className="flex-1 overflow-y-auto p-2.5 space-y-3">
                {/* Background Music Card */}
                <div
                  className="rounded-lg border p-2 space-y-1.5"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <div className="flex items-center justify-between gap-1">
                    <span className="text-[10px] font-semibold uppercase tracking-wider flex items-center gap-1">
                      <Music2 size={11} style={{ color: 'var(--accent)' }} /> Background Music
                    </span>
                    <button
                      type="button"
                      disabled={!activeProject}
                      onClick={handlePickBGM}
                      className="px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 disabled:opacity-40"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    >
                      {bgm.path ? 'Swap' : '+ Pick'}
                    </button>
                  </div>
                  {bgm.path ? (
                    <div className="space-y-1 text-[10px]">
                      <div className="flex items-center justify-between gap-1">
                        <span className="truncate font-medium" title={bgm.path}>
                          {bgm.name || basename(bgm.path)}
                        </span>
                        <button
                          type="button"
                          onClick={() => handleSaveBGM({ volumeDb: bgm.volumeDb, enabled: false })}
                          className="p-0.5 hover:text-rose-400"
                          title="Remove background music"
                        >
                          <Trash2 size={10} />
                        </button>
                      </div>
                      <label className="flex items-center gap-2 text-[9px]" style={{ color: 'var(--text-muted)' }}>
                        <span>{bgm.volumeDb} dB</span>
                        <input
                          type="range"
                          min={-36}
                          max={0}
                          step={1}
                          value={bgm.volumeDb}
                          onChange={(e) => handleSaveBGM({ ...bgm, volumeDb: Number(e.target.value) })}
                          className="flex-1"
                        />
                      </label>
                    </div>
                  ) : (
                    <div className="space-y-1">
                      <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                        {pulseState.bgmRecommendation || 'No music track attached yet.'}
                      </div>
                      <button
                        type="button"
                        disabled={!activeProject || chatBusy}
                        onClick={() =>
                          handleChatTurn(
                            'Recommend 2 license-safe background music options (genre, BPM, mood, and where to drop to silence) that match these clips and my format.'
                          )
                        }
                        className="text-[9px] underline hover:opacity-80 disabled:opacity-40"
                        style={{ color: 'var(--accent)' }}
                      >
                        Ask AI to recommend BGM
                      </button>
                    </div>
                  )}
                </div>

                {/* AI Staged Assets */}
                <div className="space-y-1.5">
                  <div className="flex items-center justify-between">
                    <span
                      className="text-[10px] font-semibold uppercase tracking-wider"
                      style={{ color: 'var(--text-muted)' }}
                    >
                      AI Staged (assets/drafts)
                    </span>
                    <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                      {draftAssets.length}
                    </span>
                  </div>
                  {draftAssets.length === 0 ? (
                    <div
                      className="rounded-lg border p-2 text-[10px]"
                      style={{
                        background: 'var(--bg-app)',
                        borderColor: 'var(--border-main)',
                        color: 'var(--text-muted)',
                      }}
                    >
                      No staged memes/GIFs/SFX in <code>assets/drafts/</code> yet.
                    </div>
                  ) : (
                    draftAssets.map((item) => {
                      const dec = stagedDecision[item.key];
                      return (
                        <div
                          key={item.key}
                          className="rounded-lg border p-2 space-y-1.5"
                          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                        >
                          <div className="text-[11px] font-medium truncate" title={item.fileName}>
                            {item.fileName}
                          </div>
                          <div className="flex items-center justify-between gap-1">
                            <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                              {item.previewKind}
                            </span>
                            <div className="flex items-center gap-1">
                              <button
                                type="button"
                                onClick={() => handleStagedAction(item, 'approved')}
                                className="px-1.5 py-0.5 rounded border text-[10px] flex items-center gap-0.5"
                                style={{
                                  borderColor: dec === 'approved' ? '#34d399' : 'var(--border-main)',
                                  color: dec === 'approved' ? '#34d399' : 'var(--text-muted)',
                                }}
                              >
                                <Check size={10} /> Keep
                              </button>
                              <button
                                type="button"
                                onClick={() => handleStagedAction(item, 'swapped')}
                                className="px-1.5 py-0.5 rounded border text-[10px] flex items-center gap-0.5"
                                style={{
                                  borderColor: dec === 'swapped' ? '#fb7185' : 'var(--border-main)',
                                  color: dec === 'swapped' ? '#fb7185' : 'var(--text-muted)',
                                }}
                              >
                                <X size={10} /> Swap
                              </button>
                            </div>
                          </div>
                        </div>
                      );
                    })
                  )}
                </div>
              </div>
            </>
          )}
        </div>

        {/* Left Drag Handle */}
        <div
          onMouseDown={(e) => startResize('left', e)}
          className="w-1 shrink-0 cursor-col-resize hover:bg-sky-400/50 transition-colors border-l"
          style={{ borderColor: 'var(--border-main)' }}
          title="Drag to resize Media Bin"
        />

        {/* Center Pane: Dual-tab Player + Notes/Captions */}
        <div className="flex-1 flex flex-col min-w-0 min-h-0 p-2.5 gap-2 overflow-hidden">
          <div className="flex items-center justify-between gap-2 shrink-0 flex-wrap">
            <div
              className="flex items-center rounded-lg border p-0.5 text-[11px]"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <button
                type="button"
                onClick={async () => {
                  setPlayerTab('draft');
                  if (activeProject) {
                    const url = await api.editorGetDraftPreviewURL(activeProject.id, activeVersion);
                    setDraftPreviewUrl(url || '');
                  }
                }}
                className="px-2.5 py-1 rounded font-medium flex items-center gap-1"
                style={{
                  background: playerTab === 'draft' ? 'var(--accent-soft)' : 'transparent',
                  color: playerTab === 'draft' ? 'var(--accent)' : 'var(--text-muted)',
                }}
              >
                <Film size={11} /> Draft v{activeVersion}
              </button>
              <button
                type="button"
                onClick={() => setPlayerTab('clip')}
                className="px-2.5 py-1 rounded font-medium flex items-center gap-1"
                style={{
                  background: playerTab === 'clip' ? 'var(--accent-soft)' : 'transparent',
                  color: playerTab === 'clip' ? 'var(--accent)' : 'var(--text-muted)',
                }}
              >
                <Play size={11} /> Source Clip
                {activeClip ? `: ${activeClip.label.slice(0, 18)}` : ''}
              </button>
            </div>

            <div className="flex items-center gap-1.5">
              {playerTab === 'clip' && clipCaptions.length > 0 && (
                <button
                  type="button"
                  onClick={() => setCcEnabled((v) => !v)}
                  className="px-2 py-1 rounded-lg border text-[11px] flex items-center gap-1"
                  style={{
                    background: ccEnabled ? 'var(--accent-soft)' : 'var(--bg-card)',
                    borderColor: ccEnabled ? 'var(--accent)' : 'var(--border-main)',
                    color: ccEnabled ? 'var(--accent)' : 'var(--text-muted)',
                  }}
                  title="Toggle synced Clips Studio captions overlay"
                >
                  <Subtitles size={12} /> CC ({clipCaptions.length})
                </button>
              )}
              <button
                type="button"
                onClick={() => setSafeZoneOn((v) => !v)}
                className="px-2 py-1 rounded-lg border text-[11px] flex items-center gap-1"
                style={{
                  background: safeZoneOn ? 'var(--accent-soft)' : 'var(--bg-card)',
                  borderColor: safeZoneOn ? 'var(--accent)' : 'var(--border-main)',
                  color: safeZoneOn ? 'var(--accent)' : 'var(--text-muted)',
                }}
              >
                {safeZoneOn ? <Eye size={12} /> : <EyeOff size={12} />}
                Safe-Zone
              </button>
            </div>
          </div>

          {/* Video Viewport (Exact Aspect-Ratio Fit — Full Center Height) */}
          <div
            ref={viewportRef}
            className="flex-1 min-h-0 rounded-xl border flex items-center justify-center overflow-hidden relative p-2"
            style={{ background: '#09090b', borderColor: 'var(--border-main)' }}
          >
            <div
              className="relative flex items-center justify-center rounded-lg overflow-hidden"
              style={
                fittedFrame
                  ? {
                      width: fittedFrame.width,
                      height: fittedFrame.height,
                      background: '#000',
                      boxShadow: '0 0 0 1px rgba(255,255,255,0.12)',
                    }
                  : {
                      aspectRatio: `${activeRatio.w} / ${activeRatio.h}`,
                      maxWidth: '100%',
                      maxHeight: '100%',
                      background: '#000',
                    }
              }
            >
              {activePreviewUrl ? (
                <>
                  <video
                    key={activePreviewUrl}
                    ref={videoRef}
                    src={activePreviewUrl}
                    controls
                    onLoadedMetadata={(e) => setVideoDuration(e.currentTarget.duration || 0)}
                    onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime || 0)}
                    onError={(e) => {
                      const code = e.currentTarget.error?.code;
                      const msg =
                        e.currentTarget.error?.message ||
                        `Media decode error (code ${code ?? 'unknown'})`;
                      setErrorMsg(`Video playback failed: ${msg}`);
                      pushPulseEvent(`Video playback error: ${msg}`, 'Playback error');
                    }}
                    className="w-full h-full object-contain"
                  />
                  {activeCaptionLine && (
                    <div className="pointer-events-none absolute inset-x-3 bottom-12 flex justify-center">
                      <div className="px-2.5 py-1 rounded-md bg-black/75 text-white text-xs font-bold text-center shadow-lg max-w-[92%]">
                        {activeCaptionLine.text}
                      </div>
                    </div>
                  )}
                </>
              ) : (
                <div className="text-center space-y-2 p-4" style={{ color: 'var(--text-muted)' }}>
                  <div className="flex justify-center opacity-60">
                    <AspectRatioIcon w={activeRatio.w} h={activeRatio.h} size={28} dashed />
                  </div>
                  <div className="text-[11px] font-mono opacity-80">{activeRatio.label}</div>
                  <div className="text-[11px] max-w-[240px]">
                    {playerTab === 'draft'
                      ? activeProject
                        ? `No rendered draft for v${activeVersion} yet. Switch to Source Clip or run Edit / Render.`
                        : 'Create a project to begin editing.'
                      : clipPreviewErr
                        ? clipPreviewErr
                        : 'Select or import a clip to preview it.'}
                  </div>
                </div>
              )}

              {safeZoneOn && isPortrait && (
                <div className="pointer-events-none absolute inset-0 rounded-lg overflow-hidden">
                  <div
                    className="absolute top-0 left-0 right-0 bg-rose-500/20 border-b border-dashed border-rose-400/70"
                    style={{ height: `${safeTop}%` }}
                  />
                  <div
                    className="absolute bottom-0 left-0 right-0 bg-rose-500/20 border-t border-dashed border-rose-400/70"
                    style={{ height: `${safeBottom}%` }}
                  />
                  <div
                    className="absolute right-0 bg-amber-500/15 border-l border-dashed border-amber-400/70"
                    style={{
                      top: `${safeTop}%`,
                      bottom: `${safeBottom}%`,
                      width: `${safeRight}%`,
                    }}
                  />
                </div>
              )}
            </div>
          </div>

          {/* Note Timeline Markers */}
          {notes.length > 0 && videoDuration > 0 && (
            <div
              className="relative h-3.5 rounded border shrink-0"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              {notes.map((n) => {
                const pct = Math.max(0, Math.min(100, (n.timestampSec / videoDuration) * 100));
                return (
                  <button
                    key={n.id}
                    type="button"
                    onClick={() => {
                      if (videoRef.current) videoRef.current.currentTime = n.timestampSec;
                    }}
                    title={`@${fmtTime(n.timestampSec)} [${n.author}/${n.kind}] ${n.text}`}
                    className={`absolute top-0.5 w-2 h-2 rounded-sm -translate-x-1/2 ${
                      n.author === 'ai' ? 'bg-purple-400' : 'bg-amber-400'
                    }`}
                    style={{ left: `${pct}%` }}
                  />
                );
              })}
            </div>
          )}
        </div>

        {/* Right Drag Handle */}
        <div
          onMouseDown={(e) => startResize('right', e)}
          className="w-1 shrink-0 cursor-col-resize hover:bg-sky-400/50 transition-colors border-r"
          style={{ borderColor: 'var(--border-main)' }}
          title="Drag to resize Right pane"
        />

        {/* Right Pane: Chat | Notes | Captions | Tweaks */}
        <div
          className="flex flex-col shrink-0 min-h-0 overflow-hidden"
          style={{ width: layout.rightW, background: 'var(--bg-sidebar)' }}
        >
          <div
            className="p-1 border-b grid grid-cols-4 gap-0.5 shrink-0"
            style={{ borderColor: 'var(--border-main)' }}
          >
            {(
              [
                { id: 'chat', label: 'Chat', icon: <MessageSquare size={10} /> },
                { id: 'notes', label: `Notes (${notes.length})`, icon: <Paperclip size={10} /> },
                { id: 'captions', label: `CC (${clipCaptions.length})`, icon: <Subtitles size={10} /> },
                { id: 'tweaks', label: 'Tweaks', icon: <Sliders size={10} /> },
              ] as const
            ).map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => setRightTab(t.id)}
                className="px-1 py-1.5 rounded-md text-[10px] font-medium flex items-center justify-center gap-1 truncate"
                style={{
                  background: rightTab === t.id ? 'var(--bg-card)' : 'transparent',
                  color: rightTab === t.id ? 'var(--accent)' : 'var(--text-muted)',
                }}
              >
                {t.icon}
                <span className="truncate">{t.label}</span>
              </button>
            ))}
          </div>

          {rightTab === 'notes' ? (
            <div className="flex-1 flex flex-col min-h-0">
              <div
                className="p-2 border-b space-y-1.5 shrink-0"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              >
                <div className="flex items-center gap-1">
                  <select
                    value={noteKind}
                    onChange={(e) => setNoteKind(e.target.value)}
                    className="px-1.5 py-1 rounded border text-[10px] outline-none shrink-0"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <option value="feedback">feedback</option>
                    <option value="meme">meme</option>
                    <option value="caption">caption</option>
                    <option value="sfx">sfx</option>
                    <option value="cut">cut</option>
                  </select>
                  <button
                    type="button"
                    disabled={!activeProject}
                    onClick={handlePickNoteAttachment}
                    title="Attach GIF, image, audio, or file to this note"
                    className="px-1.5 py-1 rounded border text-[10px] flex items-center gap-1 hover:opacity-85 disabled:opacity-40 shrink-0"
                    style={{
                      background: noteAttachPath ? 'var(--accent-soft)' : 'var(--bg-card)',
                      borderColor: noteAttachPath ? 'var(--accent)' : 'var(--border-main)',
                      color: noteAttachPath ? 'var(--accent)' : 'var(--text-muted)',
                    }}
                  >
                    <Paperclip size={11} /> File
                  </button>
                  <span className="ml-auto text-[10px] font-mono" style={{ color: 'var(--accent)' }}>
                    @{fmtTime(currentTime)}
                  </span>
                </div>
                {noteAttachPath && (
                  <div
                    className="px-2 py-1 rounded border flex items-center gap-2 text-[10px]"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    {isImagePath(noteAttachPath) && noteThumbs[noteAttachPath] ? (
                      <img
                        src={noteThumbs[noteAttachPath]}
                        alt={basename(noteAttachPath)}
                        className="w-6 h-6 rounded object-cover border shrink-0"
                        style={{ borderColor: 'var(--border-main)' }}
                      />
                    ) : (
                      <FileIcon size={12} className="shrink-0" style={{ color: 'var(--accent)' }} />
                    )}
                    <span className="truncate flex-1" title={noteAttachPath}>
                      {basename(noteAttachPath)}
                    </span>
                    <button
                      type="button"
                      onClick={() => setNoteAttachPath('')}
                      className="hover:text-rose-400"
                    >
                      <X size={11} />
                    </button>
                  </div>
                )}
                <div className="flex items-center gap-1">
                  <input
                    type="text"
                    value={noteText}
                    disabled={!activeProject}
                    onChange={(e) => setNoteText(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') handleAddNote();
                    }}
                    placeholder={`Add note at ${fmtTime(currentTime)}...`}
                    className="flex-1 min-w-0 px-2 py-1 rounded border text-[11px] outline-none"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  />
                  <button
                    type="button"
                    disabled={!activeProject || (!noteText.trim() && !noteAttachPath)}
                    onClick={handleAddNote}
                    className="px-2.5 py-1 rounded text-[10px] font-semibold disabled:opacity-40 shrink-0"
                    style={{ background: 'var(--accent)', color: '#111' }}
                  >
                    + Add
                  </button>
                </div>
              </div>
              <div className="flex-1 overflow-y-auto p-2 space-y-1.5">
                {notes.length === 0 ? (
                  <div className="text-[11px] p-1" style={{ color: 'var(--text-muted)' }}>
                    No timestamped notes yet. Attach GIFs/files from the picker or the Assets tab.
                  </div>
                ) : (
                  notes.map((n) => (
                    <div
                      key={n.id}
                      className="w-full px-2 py-1.5 rounded-lg border text-[11px] flex items-start gap-2"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    >
                      <button
                        type="button"
                        onClick={() => {
                          if (videoRef.current) videoRef.current.currentTime = n.timestampSec;
                        }}
                        className="flex-1 min-w-0 text-left space-y-1 hover:opacity-85"
                      >
                        <div className="flex items-center gap-1.5">
                          <span
                            className="font-mono text-[10px] shrink-0"
                            style={{ color: 'var(--accent)' }}
                          >
                            {fmtTime(n.timestampSec)}
                          </span>
                          <span
                            className={`text-[9px] uppercase px-1 rounded shrink-0 ${
                              n.author === 'ai'
                                ? 'bg-purple-500/20 text-purple-300'
                                : 'bg-amber-500/20 text-amber-300'
                            }`}
                          >
                            {n.author}/{n.kind}
                          </span>
                        </div>
                        <div className="flex items-center gap-2 min-w-0">
                          {n.assetPath && (
                            <span
                              onClick={(e) => {
                                e.stopPropagation();
                                onOpenPath(n.assetPath!);
                              }}
                              title={`Open attachment: ${n.assetPath}`}
                              className="shrink-0 cursor-pointer"
                            >
                              {isImagePath(n.assetPath) && noteThumbs[n.assetPath] ? (
                                <img
                                  src={noteThumbs[n.assetPath]}
                                  alt={basename(n.assetPath)}
                                  className="w-8 h-8 rounded object-cover border"
                                  style={{ borderColor: 'var(--border-main)' }}
                                />
                              ) : /\.(mp3|wav|m4a|ogg)$/i.test(n.assetPath) ? (
                                <span
                                  className="w-8 h-8 rounded border flex items-center justify-center"
                                  style={{
                                    borderColor: 'var(--border-main)',
                                    background: 'var(--bg-app)',
                                  }}
                                >
                                  <FileAudio size={13} style={{ color: 'var(--accent)' }} />
                                </span>
                              ) : (
                                <span
                                  className="px-1.5 py-0.5 rounded border text-[9px] flex items-center gap-1"
                                  style={{
                                    borderColor: 'var(--border-main)',
                                    background: 'var(--bg-app)',
                                  }}
                                >
                                  <FileIcon size={10} /> {basename(n.assetPath).slice(0, 12)}
                                </span>
                              )}
                            </span>
                          )}
                          <span className="break-words text-[11px]">{n.text}</span>
                        </div>
                      </button>
                      <button
                        type="button"
                        onClick={() => handleDeleteNote(n.id)}
                        title="Remove note"
                        className="p-0.5 rounded opacity-60 hover:opacity-100 hover:text-rose-400 shrink-0"
                      >
                        <Trash2 size={11} />
                      </button>
                    </div>
                  ))
                )}
              </div>
            </div>
          ) : rightTab === 'captions' ? (
            <div className="flex-1 overflow-y-auto p-2 space-y-1">
              {clipCaptions.length === 0 ? (
                <div className="text-[11px] p-1" style={{ color: 'var(--text-muted)' }}>
                  No Clips Studio captions attached to this clip. Create captions in Clips Studio
                  before importing.
                </div>
              ) : (
                clipCaptions.map((ln) => {
                  const active = currentTime >= ln.startSec && currentTime <= ln.endSec;
                  return (
                    <button
                      key={ln.id}
                      type="button"
                      onClick={() => {
                        setPlayerTab('clip');
                        if (videoRef.current) videoRef.current.currentTime = ln.startSec;
                      }}
                      className="w-full text-left px-2 py-1.5 rounded-lg text-[11px] flex items-start gap-2 hover:opacity-85 border"
                      style={{
                        background: active ? 'var(--accent-soft)' : 'var(--bg-card)',
                        borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                      }}
                    >
                      <span
                        className="font-mono text-[10px] shrink-0 mt-0.5"
                        style={{ color: 'var(--accent)' }}
                      >
                        {fmtTime(ln.startSec)}
                      </span>
                      <span className="min-w-0 break-words">
                        {ln.speaker && (
                          <span className="text-[10px] mr-1 font-semibold" style={{ color: 'var(--text-muted)' }}>
                            {ln.speaker}:
                          </span>
                        )}
                        {ln.text}
                      </span>
                    </button>
                  );
                })
              )}
            </div>
          ) : rightTab === 'chat' ? (
            <div className="flex-1 flex flex-col min-h-0">
              {/* AI Studio-style Pulse Box */}
              <div
                className="border-b shrink-0 text-[10px]"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <div className="px-2.5 py-1.5 flex items-center justify-between gap-1.5">
                  <button
                    type="button"
                    onClick={() => setPulseOpen((v) => !v)}
                    className="inline-flex items-center gap-1.5 font-semibold hover:opacity-85"
                  >
                    <span
                      className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                        pulseRunning
                          ? 'bg-amber-400 animate-pulse'
                          : errorMsg
                            ? 'bg-rose-400'
                            : 'bg-sky-400'
                      }`}
                    />
                    <Activity size={11} style={{ color: 'var(--accent)' }} />
                    <span>AI Pulse</span>
                    {pulseOpen ? <ChevronDown size={10} /> : <ChevronRight size={10} />}
                  </button>
                  <div className="flex items-center gap-1">
                    {pulseEvents.length > 0 && (
                      <button
                        type="button"
                        onClick={() => setPulseTraceOpen((v) => !v)}
                        className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                        title="Toggle live activity trace"
                      >
                        {pulseTraceOpen ? <ChevronDown size={9} /> : <ChevronRight size={9} />}
                        {pulseEvents.length}
                      </button>
                    )}
                    {pulseRunning && activeTaskId && (
                      <button
                        type="button"
                        onClick={() => api.cancelTask(activeTaskId)}
                        className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border border-rose-500/40 bg-rose-500/15 text-rose-300 text-[9px] font-medium hover:opacity-85"
                        title="Stop AI Director turn"
                      >
                        <Square size={8} /> Stop
                      </button>
                    )}
                    <button
                      type="button"
                      disabled={!activeProject || chatBusy}
                      onClick={() =>
                        handleChatTurn('Resolve 3-layer context', {
                          id: 'act-resolve',
                          label: 'Resolve Context',
                          value: 'resolve_context',
                          kind: 'action',
                        })
                      }
                      className="px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      title="Resolve 3-Layer Director Context into chat"
                    >
                      <RefreshCw size={10} />
                    </button>
                    <button
                      type="button"
                      disabled={!activeProject}
                      onClick={handleClearChat}
                      className="px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                      title="Reset Brief Chat"
                    >
                      <RotateCcw size={10} />
                    </button>
                  </div>
                </div>

                {pulseOpen && (
                  <div className="px-2.5 pb-2 space-y-1.5 border-t pt-1.5" style={{ borderColor: 'var(--border-main)' }}>
                    <div>
                      <div className="text-[9px] uppercase tracking-wider font-semibold opacity-65">
                        Understands
                      </div>
                      <div className="leading-snug opacity-90">{pulseUnderstanding}</div>
                    </div>
                    <div>
                      <div className="text-[9px] uppercase tracking-wider font-semibold opacity-65">
                        Doing
                      </div>
                      <div
                        className="leading-snug font-medium"
                        style={{ color: pulseRunning ? 'var(--accent)' : 'inherit' }}
                      >
                        {pulseDoing}
                      </div>
                    </div>
                    <div>
                      <div className="text-[9px] uppercase tracking-wider font-semibold opacity-65">
                        Next
                      </div>
                      <div className="leading-snug opacity-80">{pulseNext}</div>
                    </div>
                    {pulseTraceOpen && pulseEvents.length > 0 && (
                      <div
                        className="pt-1.5 border-t space-y-1 max-h-24 overflow-y-auto font-mono text-[9px]"
                        style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                      >
                        {pulseEvents
                          .slice()
                          .reverse()
                          .map((ev) => (
                            <div key={ev.id} className="flex items-start justify-between gap-1.5">
                              <span className="break-words">{ev.detail}</span>
                              <span className="shrink-0 opacity-65">
                                {new Date(ev.timestamp).toLocaleTimeString([], {
                                  hour: '2-digit',
                                  minute: '2-digit',
                                  second: '2-digit',
                                })}
                              </span>
                            </div>
                          ))}
                      </div>
                    )}
                  </div>
                )}
              </div>

              {/* Compact Live Brief pill */}
              {activeProject?.brief && (
                <div
                  className="px-2.5 py-1.5 border-b text-[10px] shrink-0 flex items-start gap-1.5"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <Sparkles size={10} className="shrink-0 mt-0.5" style={{ color: 'var(--accent)' }} />
                  <span
                    className="line-clamp-2 whitespace-pre-wrap"
                    style={{ color: 'var(--text-muted)' }}
                    title={activeProject.brief}
                  >
                    {activeProject.brief}
                  </span>
                </div>
              )}

              {/* Chat Thread with Option Chips */}
              <div className="flex-1 overflow-y-auto p-2.5 space-y-2.5">
                {!activeProject ? (
                  <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    Create or select a project to start shaping your edit brief.
                  </div>
                ) : (
                  chatMsgs.map((msg) => (
                    <div
                      key={msg.id}
                      className={`flex flex-col ${
                        msg.role === 'user' ? 'items-end' : 'items-start'
                      } gap-1.5`}
                    >
                      <div
                        className={`rounded-xl px-2.5 py-2 text-[11px] max-w-[95%] whitespace-pre-wrap border ${
                          msg.tag === 'context_resolved' ? 'font-mono text-[10px]' : ''
                        }`}
                        style={{
                          background:
                            msg.role === 'user' ? 'var(--accent-soft)' : 'var(--bg-card)',
                          borderColor:
                            msg.role === 'user' ? 'var(--accent)' : 'var(--border-main)',
                        }}
                      >
                        {msg.text}
                      </div>
                      {msg.options && msg.options.length > 0 && (
                        <div className="flex flex-wrap gap-1.5 max-w-[95%]">
                          {msg.options.map((opt) => (
                            <button
                              key={opt.id}
                              type="button"
                              disabled={chatBusy}
                              onClick={() => handleChatTurn(opt.label, opt)}
                              className="px-2 py-1 rounded-full border text-[10px] font-medium hover:opacity-85 disabled:opacity-40"
                              style={{
                                background: opt.recommended
                                  ? 'var(--accent-soft)'
                                  : 'var(--bg-app)',
                                borderColor: opt.recommended
                                  ? 'var(--accent)'
                                  : 'var(--border-main)',
                                color: opt.recommended ? 'var(--accent)' : 'inherit',
                              }}
                            >
                              {opt.label}
                            </button>
                          ))}
                        </div>
                      )}
                    </div>
                  ))
                )}
                <div ref={chatEndRef} />
              </div>

              {/* Chat Reference Chips from Assets Explorer */}
              {chatRefs.length > 0 && (
                <div
                  className="px-2 py-1 border-t flex flex-wrap gap-1 shrink-0"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                >
                  {chatRefs.map((r) => (
                    <span
                      key={r.path}
                      className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[9px]"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--accent)' }}
                    >
                      <span className="truncate max-w-[120px]">{r.name}</span>
                      <button
                        type="button"
                        onClick={() => setChatRefs((prev) => prev.filter((x) => x.path !== r.path))}
                        className="hover:text-rose-400"
                      >
                        <X size={9} />
                      </button>
                    </span>
                  ))}
                </div>
              )}

              {/* Chat Composer */}
              <div
                className="p-2 border-t flex items-center gap-1.5 shrink-0"
                style={{ borderColor: 'var(--border-main)' }}
              >
                <button
                  type="button"
                  disabled={!activeProject || chatBusy}
                  onClick={() =>
                    handleChatTurn(
                      `Start editing the video now. Analyze my clips/captions, place AI timeline markers, write versions/v${activeVersion}.workflow.json, and render the draft if Kinocut is installed.`,
                      {
                        id: 'act-edit-now',
                        label: 'Edit Now',
                        value: 'start_edit',
                        kind: 'start_edit',
                      }
                    )
                  }
                  className="px-2 py-1.5 rounded-lg border text-[10px] font-semibold flex items-center gap-1 shrink-0 hover:opacity-90 disabled:opacity-40"
                  style={{
                    background: 'var(--accent-soft)',
                    borderColor: 'var(--accent)',
                    color: 'var(--accent)',
                  }}
                  title="Jump straight into editing & building the workflow spec"
                >
                  <Play size={10} /> Edit
                </button>
                <input
                  type="text"
                  value={chatInput}
                  disabled={!activeProject || chatBusy}
                  onChange={(e) => setChatInput(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && chatInput.trim()) handleChatTurn(chatInput);
                  }}
                  placeholder="Tell AI Director what to cut..."
                  className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border text-[11px] outline-none"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                />
                <button
                  type="button"
                  disabled={!activeProject || chatBusy || !chatInput.trim()}
                  onClick={() => handleChatTurn(chatInput)}
                  className="p-1.5 rounded-lg disabled:opacity-40"
                  style={{ background: 'var(--accent)', color: '#111' }}
                >
                  {chatBusy ? <Loader2 size={13} className="animate-spin" /> : <Send size={13} />}
                </button>
              </div>
            </div>
          ) : (
            <div className="flex-1 overflow-y-auto p-3 space-y-3 text-xs">
              <div
                className="rounded-lg border p-2.5 space-y-2"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                <div className="font-semibold text-[11px]">
                  Selected Clip Trim {activeClip ? `(${activeClip.label})` : ''}
                </div>
                {activeClip ? (
                  <>
                    <label className="block space-y-1">
                      <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                        Trim Start: {activeClip.trimStartSec.toFixed(1)}s
                      </span>
                      <input
                        type="range"
                        min={0}
                        max={Math.max(30, activeClip.durationSec || 60)}
                        step={0.1}
                        value={activeClip.trimStartSec}
                        onChange={(e) =>
                          handleUpdateClipTrim(activeClip.id, 'trimStartSec', Number(e.target.value))
                        }
                        className="w-full"
                      />
                    </label>
                    <label className="block space-y-1">
                      <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                        Trim End:{' '}
                        {activeClip.trimEndSec === 0
                          ? 'Full'
                          : `${activeClip.trimEndSec.toFixed(1)}s`}
                      </span>
                      <input
                        type="range"
                        min={0}
                        max={Math.max(30, activeClip.durationSec || 60)}
                        step={0.1}
                        value={activeClip.trimEndSec}
                        onChange={(e) =>
                          handleUpdateClipTrim(activeClip.id, 'trimEndSec', Number(e.target.value))
                        }
                        className="w-full"
                      />
                    </label>
                  </>
                ) : (
                  <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    Select a clip card in the storyboard below to adjust trim.
                  </div>
                )}
              </div>

              {baseStyle && (
                <div
                  className="rounded-lg border p-2.5 space-y-2.5"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <div className="font-semibold text-[11px]">Channel DNA Quick Tweaks</div>
                  <label className="block space-y-1">
                    <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      Caption Y-Position: {baseStyle.constants.captions.yPositionPct}%
                    </span>
                    <input
                      type="range"
                      min={20}
                      max={85}
                      step={1}
                      value={baseStyle.constants.captions.yPositionPct}
                      onChange={(e) =>
                        handleSaveBaseStyleTweak({ yPositionPct: Number(e.target.value) })
                      }
                      className="w-full"
                    />
                  </label>
                  <label className="block space-y-1">
                    <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      BGM Ducking Volume: {baseStyle.constants.audio.bgmDuckDb} dB
                    </span>
                    <input
                      type="range"
                      min={-30}
                      max={-4}
                      step={1}
                      value={baseStyle.constants.audio.bgmDuckDb}
                      onChange={(e) =>
                        handleSaveBaseStyleTweak({ bgmDuckDb: Number(e.target.value) })
                      }
                      className="w-full"
                    />
                  </label>
                </div>
              )}
            </div>
          )}
        </div>
      </div>

      {/* Storyboard horizontal drag handle (hidden while folded) */}
      {!layout.storyboardCollapsed && (
        <div
          onMouseDown={(e) => startResize('storyboard', e)}
          className="h-1.5 shrink-0 cursor-row-resize border-t hover:bg-sky-400/50 transition-colors"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
          title="Drag to resize Storyboard height"
        />
      )}

      {/* Bottom Storyboard Strip (Foldable & Resizable) */}
      <div
        className={`px-2.5 flex flex-col shrink-0 min-h-0 ${
          layout.storyboardCollapsed ? 'py-1 border-t' : 'py-1.5 gap-1'
        }`}
        style={{
          height: layout.storyboardCollapsed ? undefined : layout.storyboardH,
          background: 'var(--bg-sidebar)',
          borderColor: 'var(--border-main)',
        }}
      >
        <div className="flex items-center justify-between shrink-0">
          <button
            type="button"
            onClick={() =>
              setLayout((cur) => ({ ...cur, storyboardCollapsed: !cur.storyboardCollapsed }))
            }
            className="text-[10px] font-semibold uppercase tracking-wider flex items-center gap-1 hover:opacity-85"
            style={{ color: 'var(--text-muted)' }}
            title={layout.storyboardCollapsed ? 'Expand Storyboard' : 'Collapse Storyboard'}
          >
            {layout.storyboardCollapsed ? <ChevronRight size={12} /> : <ChevronDown size={12} />}
            Storyboard ({totalClipCount})
            {!layout.storyboardCollapsed && (
              <span className="normal-case font-normal opacity-75">
                · click to play · drag to reorder
              </span>
            )}
          </button>
          {!layout.storyboardCollapsed && activeProject && activeProject.format === '16:9' && (
            <button
              type="button"
              onClick={handleAddScene}
              className="px-2 py-0.5 rounded border text-[10px] flex items-center gap-1"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
            >
              <Plus size={10} /> Add Chapter
            </button>
          )}
        </div>

        {!layout.storyboardCollapsed && (
        <div className="flex-1 flex gap-2 overflow-x-auto pb-0.5 min-h-0">
          {(activeProject?.scenes ?? []).map((scene) => (
            <div
              key={scene.id}
              onClick={() => setActiveSceneId(scene.id)}
              className="rounded-lg border px-2 py-1.5 flex flex-col gap-1 shrink-0 min-w-[200px]"
              style={{
                background: 'var(--bg-app)',
                borderColor: activeSceneId === scene.id ? 'var(--accent)' : 'var(--border-main)',
              }}
            >
              <div className="text-[10px] font-semibold flex items-center justify-between gap-2 shrink-0">
                <span>{scene.title}</span>
                <span className="font-normal" style={{ color: 'var(--text-muted)' }}>
                  {scene.clips?.length ?? 0}
                </span>
              </div>
              <div className="flex gap-1.5 overflow-x-auto items-center">
                {(scene.clips ?? []).length === 0 ? (
                  <div className="text-[10px] px-1 py-1" style={{ color: 'var(--text-muted)' }}>
                    Empty — add clips from Media Bin.
                  </div>
                ) : (
                  (scene.clips ?? []).map((clip) => {
                    const selected = clip.id === selectedClipId;
                    return (
                      <div
                        key={clip.id}
                        draggable
                        onDragStart={() => setDragState({ sceneId: scene.id, clipId: clip.id })}
                        onDragOver={(e) => e.preventDefault()}
                        onDrop={() => handleDropClip(scene.id, clip.id)}
                        onClick={(e) => {
                          e.stopPropagation();
                          setSelectedClipId(clip.id);
                          setActiveSceneId(scene.id);
                          setPlayerTab('clip');
                        }}
                        className="group relative w-44 rounded-md border px-2 py-1 cursor-grab active:cursor-grabbing shrink-0"
                        style={{
                          background: 'var(--bg-card)',
                          borderColor: selected ? 'var(--accent)' : 'var(--border-main)',
                        }}
                      >
                        <div className="flex items-center justify-between gap-1">
                          <span className="flex items-center gap-1 min-w-0">
                            <GripVertical
                              size={10}
                              className="shrink-0"
                              style={{ color: 'var(--text-muted)' }}
                            />
                            <span className="text-[11px] font-medium truncate">{clip.label}</span>
                          </span>
                          <span className="flex items-center gap-1 shrink-0">
                            <span className="text-[9px] font-mono" style={{ color: 'var(--accent)' }}>
                              {clip.durationSec > 0 ? `${clip.durationSec.toFixed(1)}s` : '—'}
                            </span>
                            <button
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation();
                                handleRemoveClip(scene.id, clip.id);
                              }}
                              title="Remove clip from storyboard"
                              className="p-0.5 rounded opacity-60 hover:opacity-100 hover:text-rose-400"
                            >
                              <Trash2 size={10} />
                            </button>
                          </span>
                        </div>
                        <div className="text-[9px] truncate" style={{ color: 'var(--text-muted)' }}>
                          {clip.transcript ||
                            (clip.sourceOrigin === 'clips_studio' ? 'Clips Studio' : 'Local')}
                        </div>
                      </div>
                    );
                  })
                )}
              </div>
            </div>
          ))}
        </div>
        )}
      </div>

      {/* Selective Clips Studio Import Modal */}
      {importModalOpen && (
        <div className="fixed inset-0 bg-black/65 z-50 flex items-center justify-center p-4">
          <div
            className="w-full max-w-2xl max-h-[82vh] rounded-2xl border p-4 flex flex-col gap-3"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center justify-between shrink-0">
              <div className="flex items-center gap-2">
                <Clapperboard size={15} style={{ color: 'var(--accent)' }} />
                <h3 className="text-sm font-semibold">Import Clips from Clips Studio</h3>
              </div>
              <button type="button" onClick={() => setImportModalOpen(false)}>
                <X size={15} />
              </button>
            </div>

            <div className="flex items-center gap-2 shrink-0">
              <select
                value={importProjectId}
                onChange={(e) => {
                  if (e.target.value) inspectImportProject(e.target.value);
                }}
                className="flex-1 px-2.5 py-1.5 rounded-lg border text-xs outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                {(clipsScan?.projects ?? []).length === 0 && (
                  <option value="">No Clips Studio projects found</option>
                )}
                {(clipsScan?.projects ?? []).map((cp) => (
                  <option key={cp.id} value={cp.id}>
                    {cp.title} ({cp.clipCount} clips)
                  </option>
                ))}
              </select>
              <button
                type="button"
                onClick={() => {
                  const sel: Record<string, boolean> = {};
                  for (const c of importClips) if (c.localExists) sel[c.id] = true;
                  setImportSelected(sel);
                }}
                className="px-2.5 py-1.5 rounded-lg border text-[11px]"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                Select Ready
              </button>
              <button
                type="button"
                onClick={() => setImportSelected({})}
                className="px-2.5 py-1.5 rounded-lg border text-[11px]"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                Clear
              </button>
            </div>

            <div className="flex-1 overflow-y-auto space-y-1.5 min-h-[160px] pr-1">
              {importLoading ? (
                <div className="flex items-center justify-center py-10 text-xs gap-2" style={{ color: 'var(--text-muted)' }}>
                  <Loader2 size={14} className="animate-spin" /> Checking local video files...
                </div>
              ) : importErr ? (
                <div className="text-xs text-rose-300 p-3">{importErr}</div>
              ) : importClips.length === 0 ? (
                <div className="text-xs p-3" style={{ color: 'var(--text-muted)' }}>
                  No clips inside this Clips Studio project.
                </div>
              ) : (
                importClips.map((c) => {
                  const checked = Boolean(importSelected[c.id]);
                  return (
                    <label
                      key={c.id}
                      className={`rounded-lg border p-2.5 flex items-start gap-2.5 ${
                        c.localExists ? 'cursor-pointer' : 'opacity-65 cursor-not-allowed'
                      }`}
                      style={{
                        background: 'var(--bg-app)',
                        borderColor:
                          checked && c.localExists ? 'var(--accent)' : 'var(--border-main)',
                      }}
                    >
                      <input
                        type="checkbox"
                        disabled={!c.localExists}
                        checked={checked && c.localExists}
                        onChange={(e) =>
                          setImportSelected((prev) => ({ ...prev, [c.id]: e.target.checked }))
                        }
                        className="mt-0.5"
                      />
                      <div className="flex-1 min-w-0 space-y-1">
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-xs font-medium truncate">{c.title}</span>
                          <span className="text-[10px] font-mono shrink-0" style={{ color: 'var(--accent)' }}>
                            {c.durationSec > 0 ? `${c.durationSec.toFixed(1)}s` : '—'}
                          </span>
                        </div>
                        <div className="flex items-center gap-2 flex-wrap text-[10px]">
                          {c.localExists ? (
                            <span className="px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300 flex items-center gap-1">
                              <CheckCircle2 size={10} /> Local ready{' '}
                              {fmtSizeMB(c.sizeBytes) ? `(${fmtSizeMB(c.sizeBytes)})` : ''}
                            </span>
                          ) : (
                            <span className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-300 flex items-center gap-1">
                              <AlertTriangle size={10} /> Video not downloaded locally
                            </span>
                          )}
                          {c.captionCount > 0 && (
                            <span className="px-1.5 py-0.5 rounded bg-purple-500/15 text-purple-300 flex items-center gap-1">
                              <Subtitles size={10} /> {c.captionCount} caption lines
                            </span>
                          )}
                        </div>
                        {c.localPath && (
                          <div
                            className="text-[10px] font-mono truncate"
                            style={{ color: 'var(--text-muted)' }}
                            title={c.localPath}
                          >
                            {c.localPath}
                          </div>
                        )}
                      </div>
                    </label>
                  );
                })
              )}
            </div>

            <div className="flex items-center justify-between pt-2 border-t shrink-0" style={{ borderColor: 'var(--border-main)' }}>
              <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                Only clips with local video files can be imported.
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setImportModalOpen(false)}
                  className="px-3 py-1.5 rounded-lg border text-xs"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  Cancel
                </button>
                <button
                  type="button"
                  disabled={readyImportCount === 0}
                  onClick={handleConfirmImportClips}
                  className="px-3 py-1.5 rounded-lg text-xs font-semibold disabled:opacity-40"
                  style={{ background: 'var(--accent)', color: '#111' }}
                >
                  Import Selected ({readyImportCount})
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* New Project Modal */}
      {newProjOpen && (
        <div className="fixed inset-0 bg-black/60 z-50 flex items-center justify-center p-4">
          <div
            className="w-full max-w-md rounded-2xl border p-4 space-y-3"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold">New AI Editor Project</h3>
              <button type="button" onClick={() => setNewProjOpen(false)}>
                <X size={14} />
              </button>
            </div>
            <div className="space-y-2">
              <input
                type="text"
                value={newProjTitle}
                onChange={(e) => setNewProjTitle(e.target.value)}
                placeholder="Project title (e.g., Valorant Clutch Fail)"
                className="w-full px-3 py-1.5 rounded-lg border text-xs outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
              <div className="space-y-1">
                <div className="text-[10px] uppercase tracking-wider font-semibold" style={{ color: 'var(--text-muted)' }}>
                  Project Location
                </div>
                <div className="flex items-center gap-1.5">
                  <div
                    className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg border text-[11px] font-mono truncate flex items-center gap-1.5"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                    title={newProjLocation || defaultProjectsDir}
                  >
                    <FolderOpen size={12} className="shrink-0" />
                    <span className="truncate">{newProjLocation || defaultProjectsDir || 'Default location'}</span>
                  </div>
                  <button
                    type="button"
                    onClick={async () => {
                      try {
                        const chosen = await api.editorPickProjectDir(
                          newProjLocation || defaultProjectsDir
                        );
                        if (chosen) setNewProjLocation(chosen);
                      } catch (err: any) {
                        setErrorMsg(err?.message || String(err));
                      }
                    }}
                    className="px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 shrink-0"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    Browse
                  </button>
                  {defaultProjectsDir && newProjLocation && newProjLocation !== defaultProjectsDir && (
                    <button
                      type="button"
                      onClick={() => setNewProjLocation(defaultProjectsDir)}
                      className="p-1.5 rounded-lg border hover:opacity-85 shrink-0"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      title="Reset to default projects folder"
                    >
                      <RotateCcw size={12} />
                    </button>
                  )}
                </div>
              </div>
              <div className="space-y-2">
                <div className="text-[10px] uppercase tracking-wider font-semibold" style={{ color: 'var(--text-muted)' }}>
                  Aspect Ratio
                </div>
                <div className="grid grid-cols-3 gap-1.5">
                  {ASPECT_PRESETS.map((pr) => {
                    const active = !newProjCustomMode && newProjFormat === pr.id;
                    return (
                      <button
                        key={pr.id}
                        type="button"
                        onClick={() => {
                          setNewProjCustomMode(false);
                          setNewProjFormat(pr.id);
                        }}
                        className="px-2 py-2 rounded-lg border flex flex-col items-center gap-1 text-[11px] hover:opacity-90"
                        style={{
                          background: active ? 'var(--accent-soft)' : 'var(--bg-app)',
                          borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                          color: active ? 'var(--accent)' : 'var(--text-muted)',
                        }}
                      >
                        <AspectRatioIcon w={pr.w} h={pr.h} size={20} />
                        <span className="font-semibold leading-none">{pr.label}</span>
                        <span className="text-[9px] opacity-75 leading-none">{pr.sub}</span>
                      </button>
                    );
                  })}
                  <button
                    type="button"
                    onClick={() => setNewProjCustomMode(true)}
                    className="px-2 py-2 rounded-lg border flex flex-col items-center gap-1 text-[11px] hover:opacity-90"
                    style={{
                      background: newProjCustomMode ? 'var(--accent-soft)' : 'var(--bg-app)',
                      borderColor: newProjCustomMode ? 'var(--accent)' : 'var(--border-main)',
                      color: newProjCustomMode ? 'var(--accent)' : 'var(--text-muted)',
                    }}
                  >
                    <AspectRatioIcon
                      w={Number(newProjCustomW) || 1}
                      h={Number(newProjCustomH) || 1}
                      size={20}
                      dashed
                    />
                    <span className="font-semibold leading-none">Custom</span>
                    <span className="text-[9px] opacity-75 leading-none">W : H</span>
                  </button>
                </div>
                {newProjCustomMode && (
                  <div className="flex items-center gap-2 pt-1 text-xs">
                    <span style={{ color: 'var(--text-muted)' }}>Ratio:</span>
                    <input
                      type="number"
                      min={1}
                      value={newProjCustomW}
                      onChange={(e) => setNewProjCustomW(e.target.value)}
                      placeholder="W"
                      className="w-20 px-2 py-1 rounded border text-xs outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                    <span>:</span>
                    <input
                      type="number"
                      min={1}
                      value={newProjCustomH}
                      onChange={(e) => setNewProjCustomH(e.target.value)}
                      placeholder="H"
                      className="w-20 px-2 py-1 rounded border text-xs outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                    <span className="ml-auto flex items-center gap-1.5 text-[10px]" style={{ color: 'var(--text-muted)' }}>
                      <AspectRatioIcon
                        w={Number(newProjCustomW) || 1}
                        h={Number(newProjCustomH) || 1}
                        size={18}
                      />
                      {newProjCustomW}:{newProjCustomH}
                    </span>
                  </div>
                )}
              </div>
              <textarea
                rows={4}
                value={newProjBrief}
                onChange={(e) => setNewProjBrief(e.target.value)}
                placeholder="Optional initial brief..."
                className="w-full px-3 py-2 rounded-lg border text-xs outline-none resize-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setNewProjOpen(false)}
                className="px-3 py-1.5 rounded-lg border text-xs"
                style={{ borderColor: 'var(--border-main)' }}
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={!newProjTitle.trim()}
                onClick={handleCreateProject}
                className="px-3 py-1.5 rounded-lg text-xs font-semibold disabled:opacity-40"
                style={{ background: 'var(--accent)', color: '#111' }}
              >
                Create Project
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
