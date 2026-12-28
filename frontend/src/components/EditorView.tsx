import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { X } from 'lucide-react';
import { liveTime, usePlayerStore } from '@hyperframes/studio';
import '@hyperframes/studio/styles.css';
import { api, onWailsEvent } from '../api';
import type {
  AssetItem,
  AssetsScanState,
  ClipCaptionLine,
  ClipsScanState,
  EditorBGMConfig,
  EditorBGMHistoryItem,
  EditorBGMSuggestion,
  EditorCaptionProgressEvent,
  EditorChatMessage,
  EditorChatOption,
  EditorClipItem,
  EditorCueSuggestion,
  EditorDirectorState,
  EditorDraftStatus,
  EditorEditScope,
  EditorExportDefaults,
  EditorFormatMode,
  EditorImportableClip,
  EditorHyperFramesStatus,
  EditorIntelProgressEvent,
  EditorKinocutStatus,
  EditorLiveContext,
  EditorNote,
  EditorProgressEvent,
  EditorProject,
  EditorStyleImport,
  EditorStyleProfile,
  LocalFileInfo,
  StudioLocalBrowseResult,
  StudioTurnAttachment,
  WhisperStatus,
} from '../types';
import {
  basename,
  DEFAULT_EDIT_SCOPE,
  EDIT_SCOPE_ITEMS,
  fmtTime,
  formatScopeSummary,
  isImagePath,
  parseAspectRatio,
  resolveEditScope,
  type EditorPulseEvent,
  type PlayerTab,
  type RightTab,
} from './editor/helpers';
import { useEditorLayout } from './editor/useEditorLayout';
import { AspectRatioModal, StyleMixModal } from './editor/EditorTopBar';
import { EditorMediaBin } from './editor/EditorMediaBin';
import { EditorPulse } from './editor/EditorPulse';
import { EditorPreviewPane } from './editor/EditorPreviewPane';
import { EditorRightPane } from './editor/EditorRightPane';
import { EditorStoryboard } from './editor/EditorStoryboard';
import { NewProjectModal, SelectiveClipsImportModal } from './editor/EditorModals';
import { EditorExportModal } from './editor/EditorExportModal';
import { EditorAssetSwapModal } from './editor/EditorAssetSwapModal';
import { useAudioAudition } from './editor/useAudioAudition';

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
  onOpenExport: (files?: LocalFileInfo[]) => void;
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
  const [projects, setProjects] = useState<EditorProject[]>([]);
  const [activeProject, setActiveProject] = useState<EditorProject | null>(null);
  const activeRatio = useMemo(
    () => parseAspectRatio(activeProject?.format),
    [activeProject?.format]
  );
  const isPortrait = activeRatio.h > activeRatio.w;
  const layoutProfile = activeRatio.w > activeRatio.h ? 'landscape' : 'portrait';
  const { layout, setLayout, startResize, resetSplit } = useEditorLayout(layoutProfile);
  const activeScope = useMemo(() => resolveEditScope(activeProject), [activeProject]);
  const [notes, setNotes] = useState<EditorNote[]>([]);
  const [chatMsgs, setChatMsgs] = useState<EditorChatMessage[]>([]);
  const [chatInput, setChatInput] = useState('');
  const [chatBusy, setChatBusy] = useState(false);

  const [styles, setStyles] = useState<EditorStyleProfile[]>([]);
  const [kinocut, setKinocut] = useState<EditorKinocutStatus | null>(null);
  const [hfStatus, setHfStatus] = useState<EditorHyperFramesStatus | null>(null);
  const [hfLaunching, setHfLaunching] = useState(false);
  const [workspaceMode, setWorkspaceMode] = useState<'editor' | 'hyperframes'>('editor');
  const [rightExpanded, setRightExpanded] = useState(false);
  const [ratioModalOpen, setRatioModalOpen] = useState(false);
  const [styleMixModalOpen, setStyleMixModalOpen] = useState(false);
  const [exportModalOpen, setExportModalOpen] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [exportDefaults, setExportDefaults] = useState<EditorExportDefaults | null>(null);
  const [swapModalCue, setSwapModalCue] = useState<EditorNote | null>(null);
  const audition = useAudioAudition(activeProject?.id);
  const [intelStageByClip, setIntelStageByClip] = useState<Record<string, EditorIntelProgressEvent>>({});
  const intelAutoTriggeredRef = useRef<string>('');
  const [studioKey, setStudioKey] = useState(0);
  const [syncingClips, setSyncingClips] = useState(false);
  const lastSyncedSigRef = useRef('');
  const [activeVersion, setActiveVersion] = useState(1);

  const [playerTab, setPlayerTab] = useState<PlayerTab>('clip');
  const [draftPreviewUrl, setDraftPreviewUrl] = useState('');
  const [draftStatus, setDraftStatus] = useState<EditorDraftStatus | null>(null);
  const [clipPreviewUrl, setClipPreviewUrl] = useState('');
  const [clipPreviewErr, setClipPreviewErr] = useState('');
  const [clipCaptions, setClipCaptions] = useState<ClipCaptionLine[]>([]);
  const [captionProgressByClip, setCaptionProgressByClip] = useState<Record<string, EditorCaptionProgressEvent>>({});
  const [whisperStatus, setWhisperStatus] = useState<WhisperStatus | null>(null);

  const [videoDuration, setVideoDuration] = useState(0);
  const [currentTime, setCurrentTime] = useState(0);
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
  const [newProjScope, setNewProjScope] = useState<EditorEditScope>({ ...DEFAULT_EDIT_SCOPE });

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
  const [liveContextDismissed, setLiveContextDismissed] = useState(false);
  const [bgm, setBgm] = useState<EditorBGMConfig>({ volumeDb: -18, enabled: false });
  const [bgmHistory, setBgmHistory] = useState<EditorBGMHistoryItem[]>([]);
  const [rendering, setRendering] = useState(false);
  const [statusMsg, setStatusMsg] = useState('');
  const [errorMsg, setErrorMsg] = useState('');
  const [stagedDecision, setStagedDecision] = useState<Record<string, 'approved' | 'swapped'>>({});

  // Studio-style AI Pulse state
  const [pulseDoing, setPulseDoing] = useState('Idle');
  const [pulseState, setPulseState] = useState<EditorDirectorState>({});
  const [pulseEvents, setPulseEvents] = useState<EditorPulseEvent[]>([]);
  const [pulseProgress, setPulseProgress] = useState<EditorProgressEvent | null>(null);
  const [activeTaskId, setActiveTaskId] = useState('');

  useEffect(() => {
    if (!statusMsg) return;
    const t = window.setTimeout(() => setStatusMsg(''), 3500);
    return () => window.clearTimeout(t);
  }, [statusMsg]);

  useEffect(() => {
    if (!errorMsg) return;
    const t = window.setTimeout(() => setErrorMsg(''), 6000);
    return () => window.clearTimeout(t);
  }, [errorMsg]);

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
  const chatEndRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [chatMsgs.length]);

  useEffect(() => {
    return onWailsEvent<EditorProgressEvent>('shortflow:editor-progress', (ev) => {
      if (!ev || (activeProject && ev.projectId && ev.projectId !== activeProject.id)) return;
      if (ev.stepType === 'captions' || ev.stepType === 'sync' || ev.stepType === 'sync_error') return;
      if (ev.taskId) setActiveTaskId(ev.taskId);
      setPulseProgress(ev);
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

  const draftAssets = useMemo<AssetItem[]>(() => {
    const groups = assets?.drafts ?? [];
    const attached = new Set(
      notes.map((n) => (n.assetPath || '').toLowerCase()).filter(Boolean)
    );
    const out: AssetItem[] = [];
    for (const g of groups) {
      for (const item of g.items ?? []) {
        const key = (item.key || '').replace(/\\/g, '/').toLowerCase();
        const loc = (item.localPath || '').replace(/\\/g, '/').toLowerCase();
        if (
          key.startsWith('drafts/editor/') ||
          loc.includes('/drafts/editor/') ||
          (loc && attached.has(loc))
        ) {
          out.push(item);
        }
      }
    }
    return out;
  }, [assets, notes]);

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

  // Auto-reset live context dismissal when the selected clip changes.
  useEffect(() => {
    setLiveContextDismissed(false);
  }, [activeClip?.id]);

  const collectLiveContext = useCallback((): EditorLiveContext | null => {
    if (liveContextDismissed) return null;
    let playheadSec = 0;
    let durationSec = 0;
    let selectedTimelineClipId: string | undefined;

    if (workspaceMode === 'hyperframes') {
      const ps = usePlayerStore.getState();
      if (ps.duration > 0 || ps.selectedElementId) {
        playheadSec = liveTime.latest() || ps.currentTime || 0;
        durationSec = ps.duration || 0;
        selectedTimelineClipId = ps.selectedElementId || undefined;
      }
    } else {
      const el = videoRef.current;
      playheadSec = el && Number.isFinite(el.currentTime) ? el.currentTime : currentTime || 0;
      durationSec =
        el && Number.isFinite(el.duration) ? el.duration : videoDuration || 0;
      selectedTimelineClipId =
        playerTab === 'draft' ? `v${activeVersion}` : activeClip?.id || undefined;
    }

    if (playheadSec < 0) playheadSec = 0;
    if (durationSec < 0) durationSec = 0;

    if (!(playheadSec > 0 || durationSec > 0 || selectedTimelineClipId)) {
      return null;
    }
    const ctx: EditorLiveContext = {};
    if (playheadSec > 0) ctx.playheadSec = Math.round(playheadSec * 100) / 100;
    if (durationSec > 0) ctx.durationSec = Math.round(durationSec * 100) / 100;
    if (selectedTimelineClipId) ctx.selectedTimelineClipId = selectedTimelineClipId;
    return ctx;
  }, [
    liveContextDismissed,
    workspaceMode,
    playerTab,
    activeVersion,
    currentTime,
    videoDuration,
    activeClip?.id,
  ]);

  useEffect(() => {
    return onWailsEvent<EditorIntelProgressEvent>('editor:intel-progress', (ev) => {
      if (!ev || (activeProject && ev.projectId && ev.projectId !== activeProject.id)) return;
      setIntelStageByClip((prev) => ({ ...prev, [ev.clipId]: ev }));
      setActiveProject((cur) => {
        if (!cur || cur.id !== ev.projectId) return cur;
        return {
          ...cur,
          scenes: (cur.scenes ?? []).map((sc) => ({
            ...sc,
            clips: (sc.clips ?? []).map((c) =>
              c.id === ev.clipId ? { ...c, intelStatus: ev.status } : c
            ),
          })),
        };
      });
      if (ev.status === 'ready' && ev.stage === 'done') {
        api
          .editorLoadProject(ev.projectId)
          .then((fresh) => {
            if (fresh) setActiveProject(fresh);
          })
          .catch(() => {});
        if (activeClip?.id && ev.clipId === activeClip.id) {
          api
            .editorLoadClipCaptions(ev.projectId, ev.clipId)
            .then((lines) => {
              if (Array.isArray(lines) && lines.length > 0) {
                setClipCaptions(lines);
              }
            })
            .catch(() => {});
        }
      }
    });
  }, [activeProject?.id, activeClip?.id]);

  const handleAnalyzeIntel = useCallback(
    async (force = false) => {
      if (!activeProject) return;
      try {
        await api.editorAnalyzeProjectIntel(activeProject.id, force);
      } catch (err: any) {
        setErrorMsg(err?.message || String(err));
      }
    },
    [activeProject]
  );

  useEffect(() => {
    if (!activeProject) return;
    const allClips = (activeProject.scenes ?? []).flatMap((sc) => sc.clips ?? []);
    const unanalyzed = allClips.filter((c) => c.sourcePath && !c.intelStatus);
    if (unanalyzed.length === 0) return;
    const sig = `${activeProject.id}:${unanalyzed.map((c) => c.id).join(',')}`;
    if (intelAutoTriggeredRef.current === sig) return;
    intelAutoTriggeredRef.current = sig;
    void api.editorAnalyzeProjectIntel(activeProject.id, false).catch(() => {});
  }, [activeProject]);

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

  // Subscribe to decoupled CC progress stream (`editor:caption-progress`) and stream partial chunks live
  useEffect(() => {
    return onWailsEvent<EditorCaptionProgressEvent>('editor:caption-progress', (ev) => {
      if (!ev || !ev.clipId) return;
      if (activeProject?.id && ev.projectId && ev.projectId !== activeProject.id) return;
      setCaptionProgressByClip((prev) => ({ ...prev, [ev.clipId]: ev }));
      if (ev.clipId === activeClip?.id && Array.isArray(ev.lines)) {
        setClipCaptions(ev.lines);
      }
      if (ev.phase === 'canceled' && ev.clipId === activeClip?.id) {
        setStatusMsg(ev.detail || 'Caption generation canceled');
      }
    });
  }, [activeProject?.id, activeClip?.id]);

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
      setPulseProgress(null);
      setCaptionProgressByClip({});
      pushPulseEvent(`Loading project ${projectId}...`, 'Loading project');
      const [proj, loadedNotes, loadedChat, dState, loadedBgm, loadedHist] = await Promise.all([
        api.editorLoadProject(projectId),
        api.editorLoadNotes(projectId),
        api.editorLoadChat(projectId),
        api.editorLoadDirectorState(projectId),
        api.editorGetBGM(projectId),
        api.editorLoadBGMHistory(projectId).catch(() => [] as EditorBGMHistoryItem[]),
      ]);
      const ver = preferredVersion ?? (proj.activeVersion > 0 ? proj.activeVersion : 1);
      setActiveProject(proj);
      setPulseState(dState || {});
      setBgm(loadedBgm || { volumeDb: -18, enabled: false });
      setBgmHistory(Array.isArray(loadedHist) ? loadedHist : []);
      setActiveSceneId(proj.scenes?.[0]?.id || 'scene-1');
      const firstClip = proj.scenes?.[0]?.clips?.[0];
      setSelectedClipId(firstClip?.id || '');
      setNotes(Array.isArray(loadedNotes) ? loadedNotes : []);
      setChatMsgs(Array.isArray(loadedChat) ? loadedChat : []);
      setActiveVersion(ver);
      const [draftUrl, dStatus] = await Promise.all([
        api.editorGetDraftPreviewURL(proj.id, ver),
        api.editorGetDraftStatus(proj.id, ver).catch(() => null),
      ]);
      setDraftPreviewUrl(draftUrl || '');
      setDraftStatus(dStatus);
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
      const [projList, styleList, kino, defDir, wst] = await Promise.all([
        api.editorListProjects(),
        api.editorListStyles(),
        api.editorGetKinocutStatus(),
        api.editorGetDefaultProjectsDir(),
        api.getWhisperStatus().catch(() => null),
      ]);
      setProjects(Array.isArray(projList) ? projList : []);
      setStyles(Array.isArray(styleList) ? styleList : []);
      setKinocut(kino);
      if (wst) setWhisperStatus(wst);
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
      let created = await api.editorCreateProjectAt(
        title,
        fmt,
        newProjBrief.trim(),
        newProjLocation.trim()
      );
      const isCustomScope = !EDIT_SCOPE_ITEMS.every((it) => newProjScope[it.key]);
      if (isCustomScope) {
        created = { ...created, scope: { ...newProjScope } };
        await api.editorSaveProject(created);
      }
      setNewProjOpen(false);
      setNewProjTitle('');
      setNewProjBrief('');
      setNewProjCustomMode(false);
      setNewProjLocation(defaultProjectsDir);
      setNewProjScope({ ...DEFAULT_EDIT_SCOPE });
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
    const [url, dStatus] = await Promise.all([
      api.editorGetDraftPreviewURL(activeProject.id, ver),
      api.editorGetDraftStatus(activeProject.id, ver).catch(() => null),
    ]);
    setDraftPreviewUrl(url || '');
    setDraftStatus(dStatus);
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
      const dStatus = await api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null);
      setDraftStatus(dStatus);
      setPlayerTab('draft');
      setStatusMsg(`Draft v${activeVersion} ready (127.0.0.1 HTTP Range stream).`);
      pushPulseEvent(`Draft v${activeVersion} rendered and mounted on loopback server`, 'Idle');
      if (notes.length > 0 || bgm.enabled) {
        void handleLaunchHyperFrames();
      }
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
      setStatusMsg('');
      pushPulseEvent(`Render failed: ${err?.message || String(err)}`, 'Render error');
    } finally {
      setRendering(false);
    }
  };

  const handleLaunchHyperFrames = async () => {
    if (!activeProject) return;
    setHfLaunching(true);
    setErrorMsg('');
    pushPulseEvent('Starting HyperFrames Studio preview server...', 'Launching HyperFrames');
    try {
      const st = await api.editorStartHyperFramesPreview(activeProject.id);
      setHfStatus(st);
      if (st.previewUrl) {
        setStudioKey((k) => k + 1);
        pushPulseEvent(`HyperFrames Studio ready at ${st.previewUrl}`, 'Idle');
      } else {
        pushPulseEvent(st.detail || 'HyperFrames Studio did not return a preview URL', 'Idle');
      }
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
      pushPulseEvent(`HyperFrames error: ${err?.message || String(err)}`, 'Error');
    } finally {
      setHfLaunching(false);
    }
  };

  const handleOpenHyperFrames = () => {
    setWorkspaceMode('hyperframes');
    if (activeProject && !hfStatus?.previewUrl && !hfLaunching) {
      void handleLaunchHyperFrames();
    }
  };

  const handleSyncHyperFrames = useCallback(async (quiet = false) => {
    if (!activeProject) return;
    setSyncingClips(true);
    if (!quiet) setErrorMsg('');
    try {
      const count = await api.editorSyncHyperFrames(activeProject.id);
      setStudioKey((k) => k + 1);
      if (!quiet) setStatusMsg(`Synced ${count} clip(s) + captions into HyperFrames Studio.`);
      pushPulseEvent(
        `${quiet ? 'Auto-synced' : 'Synced'} ${count} clip(s) + captions into HyperFrames Studio`,
        'Idle'
      );
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    } finally {
      setSyncingClips(false);
    }
  }, [activeProject, pushPulseEvent]);

  const hfClipSignature = useMemo(() => {
    if (!activeProject) return '';
    const clipsSig = (activeProject.scenes ?? [])
      .map((sc) =>
        (sc.clips ?? [])
          .map((c) => `${c.id}:${c.sourcePath}:${c.trimStartSec ?? 0}:${c.trimEndSec ?? 0}`)
          .join(',')
      )
      .join('|');
    const notesSig = notes
      .map(
        (n) =>
          `${n.id}:${n.kind}:${n.label || ''}:${n.text || ''}:${n.timestampSec}:${n.durationSec || 0}:${n.assetPath || ''}:${n.placement || ''}:${n.scalePct || 0}:${n.zoomScale || 0}:${n.volume ?? ''}:${n.muted ?? ''}:${n.removeBg ? 1 : 0}:${n.effect || ''}`
      )
      .join(',');
    const capsSig = clipCaptions
      .map((c) => `${c.id}:${c.startSec}-${c.endSec}:${c.effect || ''}:${c.placement || ''}:${c.text}`)
      .join('|');
    const bgmSegsSig = (bgm.segments ?? [])
      .map((s) => `${s.startSec}-${s.endSec}:${s.path}:${s.volumeDb}:${s.startOffsetSec ?? 0}`)
      .join(';');
    const bgmSig = `${bgm.enabled ? 1 : 0}:${bgm.path || ''}:${bgm.volumeDb}:${bgm.autoDuck ?? true}:${bgm.cutOnPunchline ?? true}:${bgm.startOffsetSec ?? 0}:${bgmSegsSig}`;
    return `${activeProject.id}::${activeProject.format}::${clipsSig}::${notesSig}::${capsSig}::${bgmSig}`;
  }, [activeProject, notes, clipCaptions, bgm]);

  // Auto-sync clips/captions into HyperFrames Studio when open and project clips/format/trims change.
  useEffect(() => {
    if (workspaceMode !== 'hyperframes' || !hfStatus?.previewUrl || !activeProject || !hfClipSignature) {
      return;
    }
    if (hfClipSignature === lastSyncedSigRef.current) return;
    const t = window.setTimeout(() => {
      lastSyncedSigRef.current = hfClipSignature;
      void handleSyncHyperFrames(true);
    }, 350);
    return () => window.clearTimeout(t);
  }, [workspaceMode, hfStatus?.previewUrl, activeProject, hfClipSignature, handleSyncHyperFrames]);

  const handlePullHyperFrames = useCallback(async (quiet = false) => {
    if (!activeProject) return;
    try {
      const updated = await api.editorPullHyperFrames(activeProject.id);
      if (updated > 0) {
        const refreshedNotes = await api.editorLoadNotes(activeProject.id);
        setNotes(Array.isArray(refreshedNotes) ? refreshedNotes : []);
        setStatusMsg(`Pulled ${updated} edited note(s) from HyperFrames Studio.`);
        pushPulseEvent(`Pulled ${updated} edited note(s) back from HyperFrames`, 'Idle');
      } else if (!quiet) {
        setStatusMsg('No note edits to pull from HyperFrames Studio.');
      }
    } catch (err: any) {
      if (!quiet) setErrorMsg(err?.message || String(err));
    }
  }, [activeProject, pushPulseEvent]);

  const handleExitHyperFrames = useCallback(() => {
    void handlePullHyperFrames(true);
    setWorkspaceMode('editor');
  }, [handlePullHyperFrames]);

  const handleRenderHyperFrames = async () => {
    if (!activeProject) return;
    setRendering(true);
    setErrorMsg('');
    pushPulseEvent(`Rendering HyperFrames v${activeVersion} MP4...`, 'Rendering MP4');
    try {
      const url = await api.editorRenderHyperFrames(activeProject.id, activeVersion);
      if (url) {
        setDraftPreviewUrl(url);
        setPlayerTab('draft');
        setWorkspaceMode('editor');
      }
      const dStatus = await api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null);
      setDraftStatus(dStatus);
      setStatusMsg(`Rendered HyperFrames v${activeVersion} MP4.`);
      pushPulseEvent(`HyperFrames v${activeVersion} render complete`, 'Idle');
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
      pushPulseEvent(`HyperFrames render error: ${err?.message || String(err)}`, 'Error');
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

  const [auditionLineKey, setAuditionLineKey] = useState<string>('');
  const auditionRangeRef = useRef<{ key: string; startSec: number; endSec: number } | null>(null);

  useEffect(() => {
    auditionRangeRef.current = null;
    setAuditionLineKey('');
  }, [activeClip?.id]);

  useEffect(() => {
    if (!auditionLineKey) return undefined;
    let raf = 0;
    const poll = () => {
      const target = auditionRangeRef.current;
      const el = videoRef.current;
      if (!target || !el) return;
      if (el.currentTime >= target.endSec) {
        if (!el.paused) el.pause();
        auditionRangeRef.current = null;
        setAuditionLineKey('');
        return;
      }
      if (!el.paused && el.currentTime > target.startSec + 0.05) {
        raf = window.requestAnimationFrame(poll);
        return;
      }
      raf = window.requestAnimationFrame(poll);
    };
    raf = window.requestAnimationFrame(poll);
    return () => window.cancelAnimationFrame(raf);
  }, [auditionLineKey]);

  const handleAuditionCaptionRange = useCallback(
    (lineKey: string, startSec: number, endSec: number) => {
      const curEl = videoRef.current;
      if (auditionLineKey === lineKey && curEl && !curEl.paused) {
        curEl.pause();
        auditionRangeRef.current = null;
        setAuditionLineKey('');
        return;
      }
      const safeStart = Math.max(0, startSec - 0.05);
      const safeEnd = Math.max(safeStart + 0.15, endSec);
      auditionRangeRef.current = { key: lineKey, startSec: safeStart, endSec: safeEnd };
      setAuditionLineKey(lineKey);
      setPlayerTab('clip');
      const tryPlay = (attempt = 0) => {
        const el = videoRef.current;
        if (!el) {
          if (attempt < 8) window.requestAnimationFrame(() => tryPlay(attempt + 1));
          return;
        }
        el.currentTime = safeStart;
        setCurrentTime(safeStart);
        void el.play().catch(() => {});
      };
      window.requestAnimationFrame(() => tryPlay(0));
    },
    [auditionLineKey]
  );

  const handleSeekTo = useCallback((sec: number) => {
    auditionRangeRef.current = null;
    setAuditionLineKey('');
    if (videoRef.current) {
      videoRef.current.currentTime = sec;
      setCurrentTime(sec);
    }
  }, []);

  const handleUpdateCue = async (note: EditorNote) => {
    if (!activeProject) return;
    try {
      const updated = await api.editorUpdateNote(activeProject.id, note);
      setNotes(Array.isArray(updated) ? updated : []);
      api.editorGetDraftStatus(activeProject.id, activeVersion).then(setDraftStatus).catch(() => {});
      setStatusMsg('Updated Blueprint cue.');
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleToggleCueLock = async (noteId: string, locked: boolean) => {
    if (!activeProject) return;
    try {
      const updated = await api.editorToggleNoteLock(activeProject.id, noteId, locked);
      setNotes(Array.isArray(updated) ? updated : []);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleApplyBGMSuggestion = async (bg: EditorBGMSuggestion) => {
    if (!activeProject || !bg.assetPath) return;
    await handleSaveBGM({
      path: bg.assetPath,
      name: bg.title || basename(bg.assetPath),
      volumeDb: bg.volumeDb ?? -18,
      enabled: true,
      license: bg.license,
      attributionText: bg.attributionText,
      artist: bg.artist,
      source: bg.source || 'local',
    });
    setStatusMsg(`Set BGM to ${bg.title}`);
  };

  const handleCopyBGMCredit = async (text: string) => {
    const clean = (text || '').trim();
    if (!clean) return;
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(clean).catch(() => {});
      setStatusMsg('Copied CC BY 4.0 credit to clipboard');
    }
  };

  const handleDownloadFreeBGM = async (bg: EditorBGMSuggestion) => {
    if (!activeProject || !bg.downloadUrl) return;
    try {
      const localPath = await api.editorDownloadFreeBGM(
        activeProject.id,
        bg.downloadUrl,
        bg.title,
        bg.artist || 'Kevin MacLeod',
        bg.attributionText || '',
        bg.volumeDb ?? -18,
      );
      const nextBgm = await api.editorGetBGM(activeProject.id);
      setBgm(nextBgm);
      api.editorLoadBGMHistory(activeProject.id).then((h) => setBgmHistory(Array.isArray(h) ? h : [])).catch(() => {});
      setChatMsgs((prev) =>
        prev.map((m) =>
          m.bgmSuggestions?.length
            ? {
                ...m,
                bgmSuggestions: m.bgmSuggestions.map((item) =>
                  item.id === bg.id || (bg.downloadUrl && item.downloadUrl === bg.downloadUrl)
                    ? { ...item, assetPath: localPath, source: 'local' }
                    : item
                ),
              }
            : m
        )
      );
      setStatusMsg(`Downloaded "${bg.title}" to Assets/BGM and set as active BGM`);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleAttachLocalBGMForSuggestion = async (bg: EditorBGMSuggestion) => {
    if (!activeProject) return;
    try {
      const chosen = await api.editorPickBGM();
      if (!chosen) return;
      await handleSaveBGM({
        path: chosen,
        name: bg.title || basename(chosen),
        volumeDb: bg.volumeDb ?? -18,
        enabled: true,
      });
      setStatusMsg(`Attached ${basename(chosen)} as BGM`);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleOpenYouTubeAudioLibrary = async (bg: EditorBGMSuggestion) => {
    const query = bg.searchQuery || bg.title || '';
    if (query && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(query).catch(() => {});
      setStatusMsg(`Copied "${query}" — paste in YouTube Audio Library search`);
    }
    await api.openExternalUrl('https://studio.youtube.com/channel/UC/music');
  };

  const handleSetHumorLevel = async (level: number) => {
    try {
      const updated = await api.editorSetHumorLevel(level);
      setStyles((prev) => {
        const idx = prev.findIndex((s) => s.id === updated.id);
        if (idx >= 0) {
          return prev.map((s, i) => (i === idx ? updated : s));
        }
        return [updated, ...prev];
      });
      const labels = ['Chill', 'Witty', 'Sarcastic', 'Roast'];
      setStatusMsg(`Humor Dial set to ${labels[Math.max(0, Math.min(3, level - 1))]}`);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleUpdateScope = async (nextScope: EditorEditScope) => {
    if (!activeProject) return;
    await saveProject(
      { ...activeProject, scope: nextScope },
      `Edit Scope: ${formatScopeSummary(nextScope)}`
    );
    const dStatus = await api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null);
    setDraftStatus(dStatus);
  };

  const handleRemoveBGMHistoryItem = async (id: string) => {
    if (!activeProject) return;
    try {
      const next = await api.editorRemoveBGMHistoryItem(activeProject.id, id);
      setBgmHistory(Array.isArray(next) ? next : []);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleSaveClipCaptions = async (lines: ClipCaptionLine[]) => {
    if (!activeProject || !activeClip) return;
    try {
      await api.editorSaveClipCaptions(activeProject.id, activeClip.id, lines);
      const reloaded = await api.editorLoadClipCaptions(activeProject.id, activeClip.id);
      setClipCaptions(Array.isArray(reloaded) ? reloaded : lines);
      const dStatus = await api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null);
      setDraftStatus(dStatus);
      setStatusMsg('Saved captions & synced HyperFrames');
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleRealignClipCaptions = async (language = 'hinglish') => {
    if (!activeProject || !activeClip) return;
    const clipId = activeClip.id;
    setErrorMsg('');
    setCaptionProgressByClip((prev) => ({
      ...prev,
      [clipId]: {
        projectId: activeProject.id,
        clipId,
        action: 'sync',
        phase: 'analyzing',
        stage: 'sync',
        percent: 2,
        startedAt: new Date().toISOString(),
        detail: 'Extracting audio for timing sync...',
        timestamp: new Date().toISOString(),
      },
    }));
    try {
      const aligned = await api.editorRealignClipCaptions(activeProject.id, clipId, language);
      if (Array.isArray(aligned)) {
        setClipCaptions(aligned);
      }
      const dStatus = await api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null);
      setDraftStatus(dStatus);
      setStatusMsg('Synced caption word timings to Whisper audio.');
    } catch (err: any) {
      const msg = err?.message || String(err);
      if (/cancel/i.test(msg)) {
        setStatusMsg('Caption timing sync canceled');
      } else {
        setErrorMsg(msg);
        setCaptionProgressByClip((prev) => ({
          ...prev,
          [clipId]: {
            projectId: activeProject.id,
            clipId,
            action: 'sync',
            phase: 'error',
            detail: msg,
            error: msg,
            timestamp: new Date().toISOString(),
          },
        }));
      }
    }
  };

  const handleGenerateClipCaptions = async (mode: string, language: string, resume = false) => {
    if (!activeProject || !activeClip) return;
    const clipId = activeClip.id;
    setErrorMsg('');
    setCaptionProgressByClip((prev) => ({
      ...prev,
      [clipId]: {
        projectId: activeProject.id,
        clipId,
        action: 'generate',
        phase: 'analyzing',
        stage: 'stage1',
        percent: 1,
        startedAt: new Date().toISOString(),
        detail: resume ? 'Resuming remaining captions...' : 'Starting caption generation...',
        timestamp: new Date().toISOString(),
      },
    }));
    try {
      const generated = await api.editorGenerateClipCaptions(
        activeProject.id,
        clipId,
        mode,
        language,
        resume
      );
      if (Array.isArray(generated)) {
        setClipCaptions(generated);
      }
      const [fresh, dStatus] = await Promise.all([
        api.editorLoadProject(activeProject.id).catch(() => null),
        api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null),
      ]);
      if (fresh) setActiveProject(fresh);
      setDraftStatus(dStatus);
      setStatusMsg(`Generated ${generated?.length ?? 0} caption line(s) & synced HyperFrames`);
    } catch (err: any) {
      const msg = err?.message || String(err);
      if (/cancel/i.test(msg)) {
        const [reloaded, fresh, dStatus] = await Promise.all([
          api.editorLoadClipCaptions(activeProject.id, clipId).catch(() => null),
          api.editorLoadProject(activeProject.id).catch(() => null),
          api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null),
        ]);
        if (Array.isArray(reloaded)) setClipCaptions(reloaded);
        if (fresh) setActiveProject(fresh);
        setDraftStatus(dStatus);
        const keptCount = Array.isArray(reloaded) ? reloaded.length : 0;
        setStatusMsg(
          keptCount > 0
            ? `Caption generation canceled (kept ${keptCount} lines)`
            : 'Caption generation canceled'
        );
      } else {
        setErrorMsg(msg);
        setCaptionProgressByClip((prev) => ({
          ...prev,
          [clipId]: {
            projectId: activeProject.id,
            clipId,
            action: 'generate',
            phase: 'error',
            detail: msg,
            error: msg,
            timestamp: new Date().toISOString(),
          },
        }));
      }
    }
  };

  const handleCancelClipCaptions = async () => {
    if (!activeProject || !activeClip) return;
    try {
      await api.editorCancelClipCaptions(activeProject.id, activeClip.id);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleTriageClipCaptions = async (mode: string, language: string) => {
    if (!activeProject || !activeClip) return;
    const clipId = activeClip.id;
    setErrorMsg('');
    setCaptionProgressByClip((prev) => ({
      ...prev,
      [clipId]: {
        projectId: activeProject.id,
        clipId,
        action: mode,
        phase: 'planning',
        detail:
          mode === 'fix_unclear'
            ? 'Extracting unclear audio windows...'
            : 'Polishing Hinglish spelling (text-only)...',
        timestamp: new Date().toISOString(),
      },
    }));
    try {
      const updated = await api.editorTriageClipCaptions(
        activeProject.id,
        clipId,
        mode,
        language
      );
      if (Array.isArray(updated)) {
        setClipCaptions(updated);
      }
      const [fresh, dStatus] = await Promise.all([
        api.editorLoadProject(activeProject.id).catch(() => null),
        api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null),
      ]);
      if (fresh) setActiveProject(fresh);
      setDraftStatus(dStatus);
      if (mode === 'fix_unclear') {
        const rem = (updated ?? []).filter((ln) => ln.unclear).length;
        setStatusMsg(
          rem === 0
            ? 'Repaired unclear captions & synced HyperFrames'
            : `Repaired unclear captions (${rem} unclear remaining) & synced HyperFrames`
        );
      } else {
        setStatusMsg(`Polished ${updated?.length ?? 0} caption line(s) & synced HyperFrames`);
      }
    } catch (err: any) {
      const msg = err?.message || String(err);
      if (/cancel/i.test(msg)) {
        const reloaded = await api.editorLoadClipCaptions(activeProject.id, clipId).catch(() => null);
        if (Array.isArray(reloaded)) setClipCaptions(reloaded);
        setStatusMsg('Caption triage canceled');
      } else {
        setErrorMsg(msg);
        setCaptionProgressByClip((prev) => ({
          ...prev,
          [clipId]: {
            projectId: activeProject.id,
            clipId,
            action: mode,
            phase: 'error',
            detail: msg,
            error: msg,
            timestamp: new Date().toISOString(),
          },
        }));
      }
    }
  };

  const handleAddCueSuggestion = async (cs: EditorCueSuggestion) => {
    if (!activeProject) return;
    try {
      const updated = await api.editorAddNote(activeProject.id, {
        id: '',
        timestampSec: cs.timestampSec,
        durationSec: cs.durationSec,
        author: 'user',
        origin: 'user',
        locked: true,
        kind: cs.kind,
        text: cs.title,
        assetPath: cs.assetPath,
        placement: cs.placement,
        reason: cs.reason,
        suggestedQuery: cs.suggestedQuery,
        resolved: false,
        createdAt: new Date().toISOString(),
      });
      setNotes(Array.isArray(updated) ? updated : []);
      setStatusMsg(`Added "${cs.title}" to Blueprint`);
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
    }
  };

  const handleAskAIForBGM = async () => {
    setRightTab('chat');
    await handleChatTurn(
      'Recommend 2-3 BGM tracks for this project in `bgmSuggestions` — prioritize any matching local `[bgm]` tracks in my Vault first, and suggest YouTube Audio Library tracks if local music is missing. Include mood, reason, and volumeDb.'
    );
  };

  const handleDeleteNote = async (noteId: string) => {
    if (!activeProject) return;
    try {
      const updated = await api.editorDeleteNote(activeProject.id, noteId);
      setNotes(Array.isArray(updated) ? updated : []);
      api.editorGetDraftStatus(activeProject.id, activeVersion).then(setDraftStatus).catch(() => {});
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
      api.editorLoadBGMHistory(activeProject.id).then((h) => setBgmHistory(Array.isArray(h) ? h : [])).catch(() => {});
      api.editorGetDraftStatus(activeProject.id, activeVersion).then(setDraftStatus).catch(() => {});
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
    const fromComposer = !opt;
    const prevInput = chatInput;
    if (chatRefs.length > 0) {
      const refLine = chatRefs.map((r) => `${r.name}: ${r.path}`).join('; ');
      sendText = `${sendText}\n[Referenced assets: ${refLine}]`.trim();
      setChatRefs([]);
    }
    const optimisticId = `tmp-${Date.now()}`;
    setChatMsgs((prev) => [
      ...prev,
      {
        id: optimisticId,
        role: 'user',
        text: sendText,
        timestamp: new Date().toISOString(),
      },
    ]);
    if (fromComposer) setChatInput('');
    setChatBusy(true);
    setErrorMsg('');
    pushPulseEvent(`Starting AI Director turn: "${sendText.slice(0, 72)}"`, 'Running AI Director...');
    try {
      const liveCtx = collectLiveContext();
      const res = await api.editorSendBriefTurn(
        activeProject.id,
        sendText,
        opt?.kind || 'free',
        opt?.value || sendText,
        liveCtx
      );
      setChatMsgs(Array.isArray(res.messages) ? res.messages : []);
      if (res.project) {
        setActiveProject(res.project);
        if (res.project.activeVersion > 0) setActiveVersion(res.project.activeVersion);
      }
      if (Array.isArray(res.notes)) setNotes(res.notes);
      api.editorLoadBGMHistory(activeProject.id).then((h) => setBgmHistory(Array.isArray(h) ? h : [])).catch(() => {});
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
      const nextVer = res.project?.activeVersion && res.project.activeVersion > 0 ? res.project.activeVersion : activeVersion;
      api.editorGetDraftStatus(activeProject.id, nextVer).then(setDraftStatus).catch(() => {});
      if (activeClip) {
        api
          .editorLoadClipCaptions(activeProject.id, activeClip.id)
          .then((caps) => {
            if (Array.isArray(caps)) setClipCaptions(caps);
          })
          .catch(() => {});
      }
    } catch (err: any) {
      setChatMsgs((prev) => prev.filter((m) => m.id !== optimisticId));
      if (fromComposer) setChatInput(prevInput);
      setPulseProgress(null);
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


  useEffect(() => {
    if (!activeProject) {
      setExportDefaults(null);
      return;
    }
    let cancelled = false;
    api
      .editorGetExportDefaults(activeProject.id, activeVersion)
      .then((defs) => {
        if (!cancelled) setExportDefaults(defs);
      })
      .catch(() => {
        if (!cancelled) setExportDefaults(null);
      });
    return () => {
      cancelled = true;
    };
  }, [activeProject?.id, activeProject?.updatedAt, activeVersion, rendering, chatBusy]);

  const studioOpen = workspaceMode === 'hyperframes';
  const hideLeft = studioOpen && rightExpanded;
  const hideCenter = studioOpen || rightExpanded;
  const showStoryboard =
    totalClipCount > 1 || (activeProject?.scenes?.length ?? 0) > 1;

  return (
    <div className="h-full flex min-h-0 overflow-hidden select-none relative">
      {/* LEFT COLUMN: Media / Assets + Bottom-Docked AI Pulse */}
      {!hideLeft && (
        <div
          className="flex flex-col min-h-0 shrink-0 select-text"
          style={{ width: layout.leftW }}
        >
          <div className="flex-1 min-h-0 overflow-hidden">
            <EditorMediaBin
              projects={projects}
              activeProject={activeProject}
              activeRatio={activeRatio}
              activeSceneId={activeSceneId}
              selectedClipId={selectedClipId}
              assets={assets}
              draftAssets={draftAssets}
              bgm={bgm}
              audition={audition}
              scope={activeScope}
              onUpdateScope={handleUpdateScope}
              humorLevel={baseStyle?.pacing?.humorLevel ?? 2}
              onSetHumorLevel={handleSetHumorLevel}
              pulseState={pulseState}
              chatBusy={chatBusy}
              rightTab={rightTab}
              noteAttachPath={noteAttachPath}
              chatRefs={chatRefs}
              stagedDecision={stagedDecision}
              intelStageByClip={intelStageByClip}
              loadProjectDetails={loadProjectDetails}
              onOpenNewProject={() => {
                setNewProjLocation((prev) => prev || defaultProjectsDir);
                setNewProjOpen(true);
              }}
              onOpenRatioModal={() => setRatioModalOpen(true)}
              setActiveSceneId={setActiveSceneId}
              setSelectedClipId={setSelectedClipId}
              setPlayerTab={setPlayerTab}
              handleRemoveClip={handleRemoveClip}
              handleAnalyzeIntel={handleAnalyzeIntel}
              handleAddLocalClips={handleAddLocalClips}
              openImportModal={openImportModal}
              handlePickBGM={handlePickBGM}
              handleSaveBGM={handleSaveBGM}
              onAskAIForBGM={handleAskAIForBGM}
              onCopyBGMCredit={handleCopyBGMCredit}
              handleStagedAction={handleStagedAction}
              handleAttachFromExplorer={handleAttachFromExplorer}
              onRefreshMergedAssets={onRefreshMergedAssets}
              onBrowseLocalFolder={onBrowseLocalFolder}
              onPickLocalFolder={onPickLocalFolder}
              onHydrateAsset={onHydrateAsset}
              onResolveLocalURL={onResolveLocalURL}
              onResolveBatchURLs={onResolveBatchURLs}
              onOpenPath={onOpenPath}
            />
          </div>

          <div
            onMouseDown={(e) => startResize('pulse', e)}
            onDoubleClick={() => resetSplit('pulse')}
            className="h-1.5 shrink-0 cursor-row-resize border-y hover:bg-sky-500/30 transition-colors"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            title="Drag to resize Media vs Pulse · Double-click to reset"
          />

          <div className="shrink-0 overflow-hidden" style={{ height: layout.pulseH }}>
            <EditorPulse
              chatBusy={chatBusy}
              pulseDoing={pulseDoing}
              pulseState={pulseState}
              pulseEvents={pulseEvents}
              progressEvent={pulseProgress}
              activeTaskId={activeTaskId}
              onStopRun={async () => {
                if (activeTaskId) await api.cancelTask(activeTaskId);
                setPulseProgress(null);
                setPulseDoing('Idle');
              }}
            />
          </div>
        </div>
      )}

      {!hideLeft && (
        <div
          onMouseDown={(e) => startResize('left', e)}
          onDoubleClick={() => resetSplit('left')}
          className="w-1.5 shrink-0 cursor-col-resize border-x hover:bg-sky-500/30 transition-colors"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          title="Drag to resize left panel · Double-click to reset"
        />
      )}

      {/* CENTER COLUMN: AI Director Workspace (Chat | Notes | CC | Tweaks) + Optional Storyboard */}
      {!hideCenter && (
        <div className="flex-1 min-w-[240px] flex flex-col min-h-0 overflow-hidden select-text">
          <EditorRightPane
            rightTab={rightTab}
            setRightTab={setRightTab}
            workspaceMode={workspaceMode}
            playerTab={playerTab}
            activeProject={activeProject}
            scope={activeScope}
            onUpdateScope={handleUpdateScope}
            activeClip={activeClip}
            activeVersion={activeVersion}
            versionNumbers={versionNumbers}
            baseStyle={baseStyle}
            notes={notes}
            noteText={noteText}
            setNoteText={setNoteText}
            noteKind={noteKind}
            setNoteKind={setNoteKind}
            noteAttachPath={noteAttachPath}
            setNoteAttachPath={setNoteAttachPath}
            noteThumbs={noteThumbs}
            clipCaptions={clipCaptions}
            captionProgress={activeClip ? captionProgressByClip[activeClip.id] ?? null : null}
            whisperStatus={whisperStatus}
            currentTime={currentTime}
            videoDuration={videoDuration}
            videoRef={videoRef}
            setPlayerTab={setPlayerTab}
            chatMsgs={chatMsgs}
            chatInput={chatInput}
            setChatInput={setChatInput}
            chatBusy={chatBusy}
            chatRefs={chatRefs}
            setChatRefs={setChatRefs}
            liveContextDismissed={liveContextDismissed}
            setLiveContextDismissed={setLiveContextDismissed}
            chatEndRef={chatEndRef}
            handleSwitchVersion={handleSwitchVersion}
            onOpenStyleMix={() => setStyleMixModalOpen(true)}
            bgm={bgm}
            bgmHistory={bgmHistory}
            audition={audition}
            onSeekTo={handleSeekTo}
            onUpdateCue={handleUpdateCue}
            onToggleLock={handleToggleCueLock}
            onOpenSwapModal={(cue) => setSwapModalCue(cue)}
            onSaveBGM={handleSaveBGM}
            onApplyBGMSuggestion={handleApplyBGMSuggestion}
            onDownloadFreeBGM={handleDownloadFreeBGM}
            onRemoveBGMHistoryItem={handleRemoveBGMHistoryItem}
            onCopyBGMCredit={handleCopyBGMCredit}
            onAttachLocalBGMForSuggestion={handleAttachLocalBGMForSuggestion}
            onOpenYouTubeAudioLibrary={handleOpenYouTubeAudioLibrary}
            onAddCueSuggestion={handleAddCueSuggestion}
            onSaveClipCaptions={handleSaveClipCaptions}
            onRealignClipCaptions={handleRealignClipCaptions}
            onGenerateClipCaptions={handleGenerateClipCaptions}
            onCancelClipCaptions={handleCancelClipCaptions}
            onTriageClipCaptions={handleTriageClipCaptions}
            auditionLineKey={auditionLineKey}
            onAuditionCaptionRange={handleAuditionCaptionRange}
            handleAddNote={handleAddNote}
            handleDeleteNote={handleDeleteNote}
            handlePickNoteAttachment={handlePickNoteAttachment}
            handleChatTurn={handleChatTurn}
            handleClearChat={handleClearChat}
            handleUpdateClipTrim={handleUpdateClipTrim}
            handleSaveBaseStyleTweak={handleSaveBaseStyleTweak}
            onOpenPath={onOpenPath}
          />

          {showStoryboard && (
            <>
              {!layout.storyboardCollapsed && (
                <div
                  onMouseDown={(e) => startResize('storyboard', e)}
                  onDoubleClick={() => resetSplit('storyboard')}
                  className="h-1.5 shrink-0 cursor-row-resize border-t hover:bg-sky-500/30 transition-colors"
                  style={{ borderColor: 'var(--border-main)' }}
                  title="Drag to resize storyboard · Double-click to reset"
                />
              )}
              <EditorStoryboard
                layout={layout}
                setLayout={setLayout}
                activeProject={activeProject}
                activeSceneId={activeSceneId}
                setActiveSceneId={setActiveSceneId}
                selectedClipId={selectedClipId}
                setSelectedClipId={setSelectedClipId}
                totalClipCount={totalClipCount}
                setPlayerTab={setPlayerTab}
                setDragState={setDragState}
                handleAddScene={handleAddScene}
                handleDropClip={handleDropClip}
                handleRemoveClip={handleRemoveClip}
              />
            </>
          )}
        </div>
      )}

      {!hideCenter && (
        <div
          onMouseDown={(e) => startResize('right', e)}
          onDoubleClick={() => resetSplit('right')}
          className="w-1.5 shrink-0 cursor-col-resize border-x hover:bg-sky-500/30 transition-colors"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          title="Drag to resize right monitor panel · Double-click to reset"
        />
      )}

      {/* RIGHT COLUMN: Monitor / HyperFrames Studio & Export */}
      <div
        className={`flex flex-col min-h-0 overflow-hidden select-text ${
          hideCenter ? 'flex-1 min-w-0' : 'shrink-0'
        }`}
        style={hideCenter ? undefined : { width: layout.rightW }}
      >
        <EditorPreviewPane
          activeProject={activeProject}
          activeClip={activeClip}
          activeVersion={activeVersion}
          activeRatio={activeRatio}
          isPortrait={isPortrait}
          workspaceMode={workspaceMode}
          expanded={rightExpanded}
          onToggleExpanded={() => setRightExpanded((v) => !v)}
          onToggleWorkspaceMode={(mode) => {
            if (mode === 'hyperframes') void handleOpenHyperFrames();
            else void handleExitHyperFrames();
          }}
          kinocut={kinocut}
          rendering={rendering}
          exporting={exporting}
          exportDefaults={exportDefaults}
          handleRender={handleRender}
          onOpenExportModal={() => setExportModalOpen(true)}
          hfStatus={hfStatus}
          hfLaunching={hfLaunching}
          studioKey={studioKey}
          syncingClips={syncingClips}
          handleSyncHyperFrames={handleSyncHyperFrames}
          handlePullHyperFrames={handlePullHyperFrames}
          handleRenderHyperFrames={handleRenderHyperFrames}
          handleLaunchHyperFrames={handleLaunchHyperFrames}
          playerTab={playerTab}
          setPlayerTab={setPlayerTab}
          draftPreviewUrl={draftPreviewUrl}
          draftStatus={draftStatus}
          setDraftPreviewUrl={setDraftPreviewUrl}
          setDraftStatus={setDraftStatus}
          clipPreviewUrl={clipPreviewUrl}
          clipPreviewErr={clipPreviewErr}
          clipCaptions={clipCaptions}
          notes={notes}
          videoRef={videoRef}
          videoDuration={videoDuration}
          setVideoDuration={setVideoDuration}
          currentTime={currentTime}
          setCurrentTime={setCurrentTime}
          safeTop={safeTop}
          safeBottom={safeBottom}
          safeRight={safeRight}
          pushPulseEvent={pushPulseEvent}
          setErrorMsg={setErrorMsg}
        />
      </div>

      {/* Non-layout-shifting floating notice/error toast */}
      {(errorMsg || statusMsg) && (
        <div
          className="absolute bottom-3 right-3 z-40 max-w-sm px-2.5 py-1.5 rounded-lg border shadow-xl text-[11px] flex items-center gap-2"
          style={{
            background: errorMsg ? 'rgba(127,29,29,0.92)' : 'var(--bg-card)',
            borderColor: errorMsg ? '#f43f5e' : 'var(--border-main)',
            color: errorMsg ? '#fecdd3' : 'var(--text-main)',
          }}
        >
          <span className="truncate">{errorMsg || statusMsg}</span>
          <button
            type="button"
            onClick={() => {
              setErrorMsg('');
              setStatusMsg('');
            }}
            className="p-0.5 hover:opacity-75 shrink-0"
          >
            <X size={11} />
          </button>
        </div>
      )}

      <AspectRatioModal
        open={ratioModalOpen}
        onClose={() => setRatioModalOpen(false)}
        activeProject={activeProject}
        activeRatio={activeRatio}
        saveProject={saveProject}
      />

      <StyleMixModal
        open={styleMixModalOpen}
        onClose={() => setStyleMixModalOpen(false)}
        activeProject={activeProject}
        styles={styles}
        referenceStyles={referenceStyles}
        saveProject={saveProject}
        toggleBorrowSlot={toggleBorrowSlot}
      />

      <EditorExportModal
        open={exportModalOpen}
        onClose={() => setExportModalOpen(false)}
        activeProject={activeProject}
        activeVersion={activeVersion}
        defaults={exportDefaults}
        bgm={bgm}
        exporting={exporting}
        setExporting={setExporting}
        onOpenDriveUpload={(files) => onOpenExport(files)}
      />

      <EditorAssetSwapModal
        open={Boolean(swapModalCue)}
        cue={swapModalCue}
        onClose={() => setSwapModalCue(null)}
        audition={audition}
        onSelectAsset={async (localPath) => {
          if (!swapModalCue) return;
          await handleUpdateCue({ ...swapModalCue, assetPath: localPath });
        }}
      />

      <SelectiveClipsImportModal
        importModalOpen={importModalOpen}
        setImportModalOpen={setImportModalOpen}
        clipsScan={clipsScan}
        importProjectId={importProjectId}
        importLoading={importLoading}
        importClips={importClips}
        importSelected={importSelected}
        setImportSelected={setImportSelected}
        importErr={importErr}
        readyImportCount={readyImportCount}
        inspectImportProject={inspectImportProject}
        handleConfirmImportClips={handleConfirmImportClips}
      />

      <NewProjectModal
        newProjOpen={newProjOpen}
        setNewProjOpen={setNewProjOpen}
        newProjTitle={newProjTitle}
        setNewProjTitle={setNewProjTitle}
        newProjFormat={newProjFormat}
        setNewProjFormat={setNewProjFormat}
        newProjCustomMode={newProjCustomMode}
        setNewProjCustomMode={setNewProjCustomMode}
        newProjCustomW={newProjCustomW}
        setNewProjCustomW={setNewProjCustomW}
        newProjCustomH={newProjCustomH}
        setNewProjCustomH={setNewProjCustomH}
        newProjBrief={newProjBrief}
        setNewProjBrief={setNewProjBrief}
        defaultProjectsDir={defaultProjectsDir}
        newProjLocation={newProjLocation}
        setNewProjLocation={setNewProjLocation}
        newProjScope={newProjScope}
        setNewProjScope={setNewProjScope}
        setErrorMsg={setErrorMsg}
        handleCreateProject={handleCreateProject}
      />
    </div>
  );
}
