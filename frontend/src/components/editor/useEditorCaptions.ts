import { useEffect, useRef, useState } from 'react';
import { api, onWailsEvent } from '../../api';
import type {
  ClipCaptionLine,
  EditorCaptionProgressEvent,
  EditorClipItem,
  EditorDraftStatus,
  EditorNote,
  EditorProject,
} from '../../types';

export interface UseEditorCaptionsParams {
  activeProject: EditorProject | null;
  activeClip?: EditorClipItem;
  activeVersion: number;
  setActiveProject: React.Dispatch<React.SetStateAction<EditorProject | null>>;
  setDraftStatus: React.Dispatch<React.SetStateAction<EditorDraftStatus | null>>;
  setNotes: React.Dispatch<React.SetStateAction<EditorNote[]>>;
  setStatusMsg: React.Dispatch<React.SetStateAction<string>>;
  setErrorMsg: React.Dispatch<React.SetStateAction<string>>;
}

export function useEditorCaptions({
  activeProject,
  activeClip,
  activeVersion,
  setActiveProject,
  setDraftStatus,
  setNotes,
  setStatusMsg,
  setErrorMsg,
}: UseEditorCaptionsParams) {
  const [clipCaptions, setClipCaptions] = useState<ClipCaptionLine[]>([]);
  const [captionProgressByClip, setCaptionProgressByClip] = useState<Record<string, EditorCaptionProgressEvent>>({});

  const activeClipIdRef = useRef<string | undefined>(activeClip?.id);
  useEffect(() => {
    activeClipIdRef.current = activeClip?.id;
  }, [activeClip?.id]);

  // Subscribe to decoupled CC progress stream (`editor:caption-progress`) and stream partial chunks live.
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
  }, [activeProject?.id, activeClip?.id, setStatusMsg]);

  const handleSaveClipCaptions = async (lines: ClipCaptionLine[]): Promise<boolean> => {
    if (!activeProject || !activeClip) return false;
    try {
      await api.editorSaveClipCaptions(activeProject.id, activeClip.id, lines);
      const reloaded = await api.editorLoadClipCaptions(activeProject.id, activeClip.id);
      setClipCaptions(Array.isArray(reloaded) ? reloaded : lines);
      const dStatus = await api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null);
      setDraftStatus(dStatus);
      setStatusMsg('Saved captions');
      return true;
    } catch (err: any) {
      setErrorMsg(err?.message || String(err));
      return false;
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
      if (Array.isArray(aligned)) setClipCaptions(aligned);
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

  const handleGenerateClipCaptions = async (
    mode: string,
    language = 'hinglish',
    resume = false,
    expressive = true,
    generateComments = true
  ) => {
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
      const generated = await api.editorGenerateClipCaptionsEx(
        activeProject.id,
        clipId,
        mode,
        language,
        resume,
        expressive,
        generateComments
      );
      if (Array.isArray(generated)) setClipCaptions(generated);
      const [fresh, dStatus, freshNotes] = await Promise.all([
        api.editorLoadProject(activeProject.id).catch(() => null),
        api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null),
        generateComments ? api.editorLoadNotes(activeProject.id).catch(() => null) : Promise.resolve(null),
      ]);
      if (fresh) setActiveProject(fresh);
      if (Array.isArray(freshNotes)) setNotes(freshNotes);
      setDraftStatus(dStatus);
      setStatusMsg(`Generated ${generated?.length ?? 0} caption line(s)`);
    } catch (err: any) {
      const msg = err?.message || String(err);
      const [reloaded, fresh, dStatus] = await Promise.all([
        api.editorLoadClipCaptions(activeProject.id, clipId).catch(() => null),
        api.editorLoadProject(activeProject.id).catch(() => null),
        api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null),
      ]);
      if (Array.isArray(reloaded)) setClipCaptions(reloaded);
      if (fresh) setActiveProject(fresh);
      setDraftStatus(dStatus);
      if (/cancel/i.test(msg)) {
        const keptCount = Array.isArray(reloaded) ? reloaded.length : 0;
        setStatusMsg(keptCount > 0 ? `Caption generation canceled (kept ${keptCount} lines)` : 'Caption generation canceled');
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

  const handleGenerateCommentsForClip = async () => {
    if (!activeProject || !activeClip) return;
    const clipId = activeClip.id;
    setErrorMsg('');
    try {
      const updatedNotes = await api.editorGenerateCommentsForClip(activeProject.id, clipId);
      if (Array.isArray(updatedNotes)) setNotes(updatedNotes);
      setStatusMsg('Generated contextual editor comments');
    } catch (err: any) {
      const msg = err?.message || String(err);
      setErrorMsg(msg);
      setCaptionProgressByClip((prev) => ({
        ...prev,
        [clipId]: {
          projectId: activeProject.id,
          clipId,
          action: 'comments',
          phase: /cancel/i.test(msg) ? 'canceled' : 'error',
          detail: msg,
          error: msg,
          timestamp: new Date().toISOString(),
        },
      }));
    }
  };

  const handleRegenerateLineExpression = async (lineId: string) => {
    if (!activeProject || !activeClip) return;
    const clipId = activeClip.id;
    setErrorMsg('');
    try {
      const updated = await api.editorRegenerateLineExpression(activeProject.id, clipId, lineId);
      if (Array.isArray(updated) && activeClipIdRef.current === clipId) {
        setClipCaptions(updated);
      }
      const dStatus = await api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null);
      setDraftStatus(dStatus);
      setStatusMsg('Updated line expression');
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
        detail: mode === 'fix_unclear' ? 'Extracting unclear audio windows...' : 'Polishing Hinglish text...',
        timestamp: new Date().toISOString(),
      },
    }));
    try {
      const updated = await api.editorTriageClipCaptions(activeProject.id, clipId, mode, language);
      if (Array.isArray(updated)) setClipCaptions(updated);
      const [fresh, dStatus] = await Promise.all([
        api.editorLoadProject(activeProject.id).catch(() => null),
        api.editorGetDraftStatus(activeProject.id, activeVersion).catch(() => null),
      ]);
      if (fresh) setActiveProject(fresh);
      setDraftStatus(dStatus);
      if (mode === 'fix_unclear') {
        const rem = (updated ?? []).filter((ln) => ln.unclear).length;
        setStatusMsg(rem === 0 ? 'Repaired unclear captions' : `Repaired unclear captions (${rem} unclear remaining)`);
      } else {
        setStatusMsg(`Polished ${updated?.length ?? 0} caption line(s)`);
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

  return {
    clipCaptions,
    setClipCaptions,
    captionProgressByClip,
    setCaptionProgressByClip,
    handleSaveClipCaptions,
    handleRealignClipCaptions,
    handleGenerateClipCaptions,
    handleCancelClipCaptions,
    handleGenerateCommentsForClip,
    handleRegenerateLineExpression,
    handleTriageClipCaptions,
  };
}
