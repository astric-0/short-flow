import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Loader2, Sparkles } from 'lucide-react';
import { StudioApp, liveTime, usePlayerStore } from '@hyperframes/studio';
import '@hyperframes/studio/styles.css';
import { api, onWailsEvent } from '../api';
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
  EditorHyperFramesStatus,
  EditorKinocutStatus,
  EditorLiveContext,
  EditorNote,
  EditorProgressEvent,
  EditorProject,
  EditorStyleImport,
  EditorStyleProfile,
  StudioLocalBrowseResult,
  StudioTurnAttachment,
} from '../types';
import {
  basename,
  fmtTime,
  isImagePath,
  parseAspectRatio,
  type EditorPulseEvent,
  type PlayerTab,
  type RightTab,
} from './editor/helpers';
import { useEditorLayout } from './editor/useEditorLayout';
import { EditorTopBar } from './editor/EditorTopBar';
import { EditorMediaBin } from './editor/EditorMediaBin';
import { EditorPreviewPane } from './editor/EditorPreviewPane';
import { EditorRightPane } from './editor/EditorRightPane';
import { EditorStoryboard } from './editor/EditorStoryboard';
import { NewProjectModal, SelectiveClipsImportModal } from './editor/EditorModals';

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
  const { layout, setLayout, startResize } = useEditorLayout();

  const [projects, setProjects] = useState<EditorProject[]>([]);
  const [activeProject, setActiveProject] = useState<EditorProject | null>(null);
  const [notes, setNotes] = useState<EditorNote[]>([]);
  const [chatMsgs, setChatMsgs] = useState<EditorChatMessage[]>([]);
  const [chatInput, setChatInput] = useState('');
  const [chatBusy, setChatBusy] = useState(false);

  const [styles, setStyles] = useState<EditorStyleProfile[]>([]);
  const [kinocut, setKinocut] = useState<EditorKinocutStatus | null>(null);
  const [hfStatus, setHfStatus] = useState<EditorHyperFramesStatus | null>(null);
  const [hfLaunching, setHfLaunching] = useState(false);
  const [workspaceMode, setWorkspaceMode] = useState<'editor' | 'hyperframes'>('editor');
  const [studioKey, setStudioKey] = useState(0);
  const [syncingClips, setSyncingClips] = useState(false);
  const lastSyncedSigRef = useRef('');
  const [activeVersion, setActiveVersion] = useState(1);

  const [playerTab, setPlayerTab] = useState<PlayerTab>('clip');
  const [draftPreviewUrl, setDraftPreviewUrl] = useState('');
  const [clipPreviewUrl, setClipPreviewUrl] = useState('');
  const [clipPreviewErr, setClipPreviewErr] = useState('');
  const [clipCaptions, setClipCaptions] = useState<ClipCaptionLine[]>([]);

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
  const [rendering, setRendering] = useState(false);
  const [statusMsg, setStatusMsg] = useState('');
  const [errorMsg, setErrorMsg] = useState('');
  const [stagedDecision, setStagedDecision] = useState<Record<string, 'approved' | 'swapped'>>({});

  // Studio-style AI Pulse state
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
  const chatEndRef = useRef<HTMLDivElement | null>(null);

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

  // Auto-reset live context dismissal when the selected clip changes.
  useEffect(() => {
    setLiveContextDismissed(false);
  }, [activeClip?.id]);

  const collectLiveContext = useCallback((): EditorLiveContext | null => {
    if (liveContextDismissed) return null;
    const ps = usePlayerStore.getState();
    let playheadSec = 0;
    let durationSec = 0;
    let selectedTimelineClipId: string | undefined;

    if (ps.duration > 0 || ps.selectedElementId) {
      playheadSec = liveTime.latest() || ps.currentTime || 0;
      durationSec = ps.duration || 0;
      selectedTimelineClipId = ps.selectedElementId || undefined;
    } else {
      const el = videoRef.current;
      playheadSec = el && Number.isFinite(el.currentTime) ? el.currentTime : currentTime || 0;
      durationSec =
        el && Number.isFinite(el.duration) ? el.duration : videoDuration || 0;
      selectedTimelineClipId = activeClip?.id || undefined;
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
  }, [liveContextDismissed, currentTime, videoDuration, activeClip?.id]);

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
    return `${activeProject.id}::${activeProject.format}::${clipsSig}`;
  }, [activeProject]);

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
    setPulseTraceOpen(true);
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
    } catch (err: any) {
      setChatMsgs((prev) => prev.filter((m) => m.id !== optimisticId));
      if (fromComposer) setChatInput(prevInput);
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


  return (
    <div className="h-full flex flex-col min-h-0">
      <EditorTopBar
        projects={projects}
        activeProject={activeProject}
        activeRatio={activeRatio}
        activeVersion={activeVersion}
        versionNumbers={versionNumbers}
        baseStyle={baseStyle}
        styles={styles}
        referenceStyles={referenceStyles}
        kinocut={kinocut}
        rendering={rendering}
        workspaceMode={workspaceMode}
        hfLaunching={hfLaunching}
        onToggleWorkspaceMode={(mode) => {
          if (mode === 'hyperframes') handleOpenHyperFrames();
          else handleExitHyperFrames();
        }}
        statusMsg={statusMsg}
        errorMsg={errorMsg}
        loadProjectDetails={loadProjectDetails}
        saveProject={saveProject}
        handleSwitchVersion={handleSwitchVersion}
        handleRender={handleRender}
        toggleBorrowSlot={toggleBorrowSlot}
        onOpenNewProject={() => {
          setNewProjLocation((prev) => prev || defaultProjectsDir);
          setNewProjOpen(true);
        }}
        onOpenExport={onOpenExport}
        setStatusMsg={setStatusMsg}
        setErrorMsg={setErrorMsg}
      />

      {workspaceMode === 'hyperframes' ? (
        <div className="flex-1 flex flex-col min-w-0 min-h-0 overflow-hidden">
          <div
            className="px-3 py-1.5 border-b flex items-center justify-between gap-2 text-[11px] shrink-0"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
          >
            <div className="flex items-center gap-2 min-w-0">
              <span
                className={`w-2 h-2 rounded-full shrink-0 ${
                  hfStatus?.previewUrl ? 'bg-emerald-400' : hfLaunching ? 'bg-amber-400 animate-pulse' : 'bg-zinc-500'
                }`}
              />
              <span className="font-medium truncate" style={{ color: hfStatus?.previewUrl ? '#6ee7b7' : 'var(--text-muted)' }}>
                {hfStatus?.previewUrl
                  ? 'HyperFrames Studio Live — Full Workspace'
                  : hfLaunching
                    ? 'Starting HyperFrames Studio...'
                    : hfStatus?.detail || 'HyperFrames Studio not started'}
              </span>
            </div>
            <div className="flex items-center gap-1.5 shrink-0">
              <button
                type="button"
                disabled={!activeProject || syncingClips || !hfStatus?.previewUrl}
                onClick={() => void handleSyncHyperFrames(false)}
                className="px-2.5 py-1 rounded-md border hover:opacity-90 disabled:opacity-45 font-medium"
                style={{ borderColor: 'var(--border-main)', color: 'var(--text-main)' }}
                title="Push latest Kinocut draft (or clips), captions, and notes into HyperFrames Studio"
              >
                {syncingClips ? 'Syncing...' : 'Sync Clips'}
              </button>
              <button
                type="button"
                disabled={!activeProject || !hfStatus?.previewUrl}
                onClick={() => void handlePullHyperFrames(false)}
                className="px-2.5 py-1 rounded-md border hover:opacity-90 disabled:opacity-45 font-medium"
                style={{ borderColor: 'var(--border-main)', color: 'var(--text-main)' }}
                title="Pull edited note text and timing back from HyperFrames Studio into ShortFlow"
              >
                Pull Edits
              </button>
              <button
                type="button"
                disabled={!activeProject || rendering || !hfStatus?.previewUrl}
                onClick={() => void handleRenderHyperFrames()}
                className="px-2.5 py-1 rounded-md border hover:opacity-90 disabled:opacity-45 font-medium"
                style={{ borderColor: 'var(--border-main)', color: 'var(--accent)' }}
              >
                {rendering ? 'Rendering...' : 'Render MP4'}
              </button>
              <button
                type="button"
                disabled={!activeProject || hfLaunching}
                onClick={() => void handleLaunchHyperFrames()}
                className="px-2.5 py-1 rounded-md border hover:opacity-90 disabled:opacity-45"
                style={{ borderColor: 'var(--border-main)', color: 'var(--text-secondary)' }}
              >
                {hfLaunching ? 'Starting...' : 'Reconnect'}
              </button>
              <button
                type="button"
                onClick={handleExitHyperFrames}
                className="px-2.5 py-1 rounded-md border hover:opacity-90 font-medium"
                style={{
                  borderColor: 'var(--accent)',
                  background: 'var(--accent-soft)',
                  color: 'var(--accent)',
                }}
              >
                Back to AI Editor
              </button>
            </div>
          </div>

          {hfStatus?.previewUrl ? (
            <div className="flex-1 min-w-0 min-h-0 w-full h-full overflow-hidden">
              <StudioApp key={`${activeProject?.id || 'hf'}-${studioKey}`} />
            </div>
          ) : (
            <div className="flex-1 flex items-center justify-center p-6" style={{ background: '#09090b' }}>
              <div className="text-center max-w-md space-y-3">
                <div className="text-base font-semibold" style={{ color: 'var(--text-primary)' }}>
                  {hfLaunching ? 'Launching HyperFrames Studio...' : 'HyperFrames Studio'}
                </div>
                <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
                  {hfStatus?.detail ||
                    'Launch the local HyperFrames Studio server for the full timeline, layers, properties, captions, and preview workspace.'}
                </p>
                <div className="flex items-center justify-center gap-2 pt-1">
                  <button
                    type="button"
                    disabled={!activeProject || hfLaunching}
                    onClick={() => void handleLaunchHyperFrames()}
                    className="px-3.5 py-1.5 rounded-lg text-xs font-semibold inline-flex items-center gap-1.5 disabled:opacity-50"
                    style={{ background: 'var(--accent)', color: '#0f172a' }}
                  >
                    {hfLaunching ? <Loader2 size={13} className="animate-spin" /> : <Sparkles size={13} />}
                    {hfLaunching ? 'Starting Studio...' : 'Launch HyperFrames Studio'}
                  </button>
                  <button
                    type="button"
                    onClick={() => setWorkspaceMode('editor')}
                    className="px-3 py-1.5 rounded-lg border text-xs font-medium"
                    style={{ borderColor: 'var(--border-main)', color: 'var(--text-secondary)' }}
                  >
                    Back to AI Editor
                  </button>
                </div>
              </div>
            </div>
          )}
        </div>
      ) : (
        <>
          {/* Main 3-Pane Body (Resizable) */}
          <div className="flex-1 flex min-h-0 overflow-hidden">
        <EditorMediaBin
          layout={layout}
          activeProject={activeProject}
          assets={assets}
          draftAssets={draftAssets}
          bgm={bgm}
          pulseState={pulseState}
          chatBusy={chatBusy}
          rightTab={rightTab}
          noteAttachPath={noteAttachPath}
          chatRefs={chatRefs}
          stagedDecision={stagedDecision}
          handleAddLocalClips={handleAddLocalClips}
          openImportModal={openImportModal}
          handlePickBGM={handlePickBGM}
          handleSaveBGM={handleSaveBGM}
          handleChatTurn={handleChatTurn}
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

        {/* Left Drag Handle */}
        <div
          onMouseDown={(e) => startResize('left', e)}
          className="w-1 shrink-0 cursor-col-resize hover:bg-sky-400/50 transition-colors border-l"
          style={{ borderColor: 'var(--border-main)' }}
          title="Drag to resize left panel"
        />

        <EditorPreviewPane
          activeProject={activeProject}
          activeClip={activeClip}
          activeVersion={activeVersion}
          activeRatio={activeRatio}
          isPortrait={isPortrait}
          playerTab={playerTab}
          setPlayerTab={setPlayerTab}
          draftPreviewUrl={draftPreviewUrl}
          setDraftPreviewUrl={setDraftPreviewUrl}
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
          onOpenHyperFramesWorkspace={handleOpenHyperFrames}
          pushPulseEvent={pushPulseEvent}
          setErrorMsg={setErrorMsg}
        />

        {/* Right Drag Handle */}
        <div
          onMouseDown={(e) => startResize('right', e)}
          className="w-1 shrink-0 cursor-col-resize hover:bg-sky-400/50 transition-colors border-r"
          style={{ borderColor: 'var(--border-main)' }}
          title="Drag to resize right panel"
        />

        <EditorRightPane
          layout={layout}
          rightTab={rightTab}
          setRightTab={setRightTab}
          activeProject={activeProject}
          activeClip={activeClip}
          activeVersion={activeVersion}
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
          currentTime={currentTime}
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
          pulseRunning={pulseRunning}
          pulseDoing={pulseDoing}
          pulseUnderstanding={pulseUnderstanding}
          pulseNext={pulseNext}
          pulseEvents={pulseEvents}
          pulseTraceOpen={pulseTraceOpen}
          setPulseTraceOpen={setPulseTraceOpen}
          activeTaskId={activeTaskId}
          errorMsg={errorMsg}
          handleAddNote={handleAddNote}
          handleDeleteNote={handleDeleteNote}
          handlePickNoteAttachment={handlePickNoteAttachment}
          handleChatTurn={handleChatTurn}
          handleClearChat={handleClearChat}
          handleUpdateClipTrim={handleUpdateClipTrim}
          handleSaveBaseStyleTweak={handleSaveBaseStyleTweak}
          onOpenPath={onOpenPath}
        />
      </div>

      {/* Storyboard horizontal drag handle (hidden while folded) */}
      {!layout.storyboardCollapsed && (
        <div
          onMouseDown={(e) => startResize('storyboard', e)}
          className="h-1.5 shrink-0 cursor-row-resize border-t hover:bg-sky-400/50 transition-colors"
          style={{ borderColor: 'var(--border-main)' }}
          title="Drag to resize storyboard"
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
        setErrorMsg={setErrorMsg}
        handleCreateProject={handleCreateProject}
      />
    </div>
  );
}
