import { useEffect, useMemo, useState, type ClipboardEvent } from 'react';
import {
  AlertTriangle,
  Check,
  CheckCircle2,
  Copy,
  ExternalLink,
  FolderOpen,
  FolderPlus,
  ImagePlus,
  Plus,
  Search,
  Sparkles,
  Star,
  StickyNote,
  Trash2,
  X,
} from 'lucide-react';
import { MarkdownRenderer } from './MarkdownRenderer';
import type {
  DriveItem,
  NoteCard,
  NotesActionResult,
  NotesCreateRequest,
  NotesSaveRequest,
  NotesScanState,
  NoteSectionPin,
  NoteStatus,
  NoteTrashTarget,
} from '../types';
import { FolderMappingCard } from './FolderMappingCard';
import { FolderPinPill } from './FolderPinPill';
import { SyncPageHeader } from './SyncSharedBars';

interface NotesViewProps {
  scan: NotesScanState;
  driveConnected: boolean;
  scanning: boolean;
  onRefreshScan: () => Promise<void>;
  onPickLocalDir: () => Promise<void>;
  onSaveConfig: (localDir: string, driveFolderId: string, driveFolderName: string) => Promise<void>;
  onConnectDriveFolder: (folderName: string) => Promise<void>;
  onCreateSection: (name: string) => Promise<void>;
  onSetSectionPin: (section: string, pin: NoteSectionPin) => Promise<void>;
  onSetNotePin: (
    noteId: string,
    pin: NoteSectionPin,
    cleanupOppositeSide: boolean
  ) => Promise<NotesActionResult>;
  onBrowseFolders: (parentId: string) => Promise<DriveItem[]>;
  onCreateDriveFolder: (parentId: string, name: string) => Promise<DriveItem>;
  onCreateNote: (req: NotesCreateRequest) => Promise<NoteCard>;
  onSaveNote: (req: NotesSaveRequest) => Promise<NoteCard>;
  onSetNoteStatus: (noteId: string, status: NoteStatus) => Promise<NoteCard>;
  onPickAttachImages: (noteId: string) => Promise<NoteCard>;
  onSavePastedImage: (noteId: string, fileName: string, base64Data: string) => Promise<NoteCard>;
  onRemoveImage: (noteId: string, fileName: string) => Promise<NoteCard>;
  onSetCoverImage: (noteId: string, fileName: string) => Promise<NoteCard>;
  onDeleteNote: (noteId: string, target: NoteTrashTarget) => Promise<NotesActionResult>;
  onPushNotes: (noteIds: string[]) => Promise<NotesActionResult>;
  onPullNotes: (noteIds: string[], confirmOverwrite: boolean) => Promise<NotesActionResult>;
  onOpenInStudio: (note: NoteCard) => Promise<void>;
  onOpenPath: (path: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
  onJumpToSetup: () => void;
}

const STATUS_META: Record<NoteStatus, { label: string; cls: string }> = {
  draft: { label: 'Draft', cls: 'bg-amber-500/15 text-amber-300 border-amber-400/30' },
  ready: { label: 'Ready', cls: 'bg-sky-500/15 text-sky-300 border-sky-400/30' },
  used: { label: 'Used', cls: 'bg-emerald-500/15 text-emerald-300 border-emerald-400/30' },
};

const SYNC_BADGE: Record<string, { label: string; cls: string; title: string }> = {
  synced: {
    label: 'Synced',
    cls: 'bg-emerald-500/15 text-emerald-300',
    title: 'Synced with Google Drive',
  },
  local_only: {
    label: 'Local Only',
    cls: 'bg-purple-500/15 text-purple-300',
    title: 'Pinned Local Only (kept local without uploading)',
  },
  drive_only: {
    label: 'Drive Only',
    cls: 'bg-purple-500/15 text-purple-300',
    title: 'Pinned Drive Only (local copy omitted)',
  },
  modified: {
    label: 'Modified',
    cls: 'bg-purple-500/15 text-purple-300',
    title: 'Modified since last sync',
  },
  conflict: {
    label: 'Conflict',
    cls: 'bg-rose-500/15 text-rose-300',
    title: 'Edited on both Local and Google Drive',
  },
};

function getNoteSyncBadge(card: NoteCard): { label: string; cls: string; title: string } {
  if (card.syncStatus === 'local_only' && card.effectivePin !== 'local_only') {
    return {
      label: 'To Push',
      cls: 'bg-amber-500/15 text-amber-300',
      title: 'Waiting to push to Google Drive (2-Way sync)',
    };
  }
  if (card.syncStatus === 'drive_only' && card.effectivePin !== 'drive_only') {
    return {
      label: 'To Pull',
      cls: 'bg-sky-500/15 text-sky-300',
      title: 'Available on Google Drive — pull to sync locally (2-Way sync)',
    };
  }
  return SYNC_BADGE[card.syncStatus] ?? SYNC_BADGE.local_only;
}

export function NotesView({
  scan,
  driveConnected,
  scanning,
  onRefreshScan,
  onPickLocalDir,
  onSaveConfig,
  onConnectDriveFolder,
  onCreateSection,
  onSetSectionPin,
  onSetNotePin,
  onBrowseFolders,
  onCreateDriveFolder,
  onCreateNote,
  onSaveNote,
  onSetNoteStatus,
  onPickAttachImages,
  onSavePastedImage,
  onRemoveImage,
  onSetCoverImage,
  onDeleteNote,
  onPushNotes,
  onPullNotes,
  onOpenInStudio,
  onOpenPath,
  onOpenExternalUrl,
  onJumpToSetup,
}: NotesViewProps) {
  const [activeSection, setActiveSection] = useState<string>('all');
  const [statusFilter, setStatusFilter] = useState<'active' | 'all' | NoteStatus>('active');
  const [query, setQuery] = useState('');
  const [busyAction, setBusyAction] = useState('');
  const [feedback, setFeedback] = useState('');
  const [copiedId, setCopiedId] = useState('');

  // Create Note / Section dialogs
  const [newSectionOpen, setNewSectionOpen] = useState(false);
  const [newSectionName, setNewSectionName] = useState('');
  const [createOpen, setCreateOpen] = useState(false);
  const [createSection, setCreateSection] = useState('streams');
  const [createTitle, setCreateTitle] = useState('');
  const [createContext, setCreateContext] = useState('');
  const [createStatus, setCreateStatus] = useState<NoteStatus>('draft');
  const [createBody, setCreateBody] = useState('');

  // Card Editor Modal
  const [editingId, setEditingId] = useState('');
  const [editTitle, setEditTitle] = useState('');
  const [editContext, setEditContext] = useState('');
  const [editStatus, setEditStatus] = useState<NoteStatus>('draft');
  const [editBody, setEditBody] = useState('');
  const [editTab, setEditTab] = useState<'edit' | 'preview' | 'copy'>('edit');
  const [dirty, setDirty] = useState(false);
  const [lightbox, setLightbox] = useState<{ title: string; url: string; path?: string } | null>(null);

  // Delete Note Folder Confirmation Modal
  const [deleteTargetNote, setDeleteTargetNote] = useState<NoteCard | null>(null);
  const [pinConfirm, setPinConfirm] = useState<{
    card: NoteCard;
    nextPin: 'drive_only' | 'local_only';
  } | null>(null);

  const handleCardPinChange = async (card: NoteCard, nextPin: NoteSectionPin) => {
    if (!scan?.driveConnected) {
      setFeedback('Connect Google Drive Notes folder in the Mapping bar above first.');
      return;
    }
    if (nextPin === 'drive_only' && card.hasLocal) {
      setPinConfirm({ card, nextPin: 'drive_only' });
      return;
    }
    if (nextPin === 'local_only' && card.hasDrive) {
      setPinConfirm({ card, nextPin: 'local_only' });
      return;
    }
    await runBatch('pin-note', () => onSetNotePin(card.id, nextPin, false));
  };

  const sections = scan?.sections ?? [];
  const allNotes = scan?.notes ?? [];

  const editingNote = useMemo(
    () => allNotes.find((n) => n.id === editingId) ?? null,
    [allNotes, editingId]
  );

  useEffect(() => {
    if (!editingNote && !lightbox && !createOpen && !newSectionOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      if (lightbox) {
        setLightbox(null);
      } else if (newSectionOpen) {
        setNewSectionOpen(false);
      } else if (createOpen) {
        setCreateOpen(false);
      } else if (editingNote && !dirty) {
        setEditingId('');
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [editingNote, lightbox, createOpen, newSectionOpen, dirty]);

  useEffect(() => {
    if (editingNote && !dirty) {
      setEditTitle(editingNote.title);
      setEditContext(editingNote.context ?? '');
      setEditStatus(editingNote.status);
      setEditBody(editingNote.bodyMarkdown);
    }
  }, [editingNote?.id, editingNote?.updatedAt, dirty]);

  const openEditor = (note: NoteCard) => {
    setEditingId(note.id);
    setEditTitle(note.title);
    setEditContext(note.context ?? '');
    setEditStatus(note.status);
    setEditBody(note.bodyMarkdown);
    setEditTab('preview');
    setDirty(false);
  };

  const handleSaveEditor = async () => {
    if (!editingNote) return;
    setBusyAction('save');
    try {
      const updated = await onSaveNote({
        id: editingNote.id,
        title: editTitle.trim() || editingNote.title,
        context: editContext.trim(),
        status: editStatus,
        coverImage: editingNote.coverImage,
        bodyMarkdown: editBody,
        sessionId: editingNote.sessionId,
      });
      setDirty(false);
      setFeedback(`Saved "${updated.title}".`);
    } catch (err: any) {
      setFeedback(err?.message || String(err));
    } finally {
      setBusyAction('');
    }
  };

  const handlePasteInEditor = async (e: ClipboardEvent<HTMLDivElement>) => {
    if (!editingNote || !editingNote.hasLocal) return;
    const items = e.clipboardData?.items;
    if (!items) return;
    for (let i = 0; i < items.length; i++) {
      const it = items[i];
      if (!it.type.startsWith('image/')) continue;
      const file = it.getAsFile();
      if (!file) continue;
      e.preventDefault();
      const reader = new FileReader();
      reader.onload = async () => {
        if (typeof reader.result !== 'string') return;
        setBusyAction('paste');
        try {
          const ext = file.type.includes('jpeg') ? 'jpg' : file.type.includes('webp') ? 'webp' : 'png';
          await onSavePastedImage(editingNote.id, `pasted-${Date.now()}.${ext}`, reader.result);
          setFeedback('Attached clipboard image into note folder.');
        } catch (err: any) {
          setFeedback(err?.message || String(err));
        } finally {
          setBusyAction('');
        }
      };
      reader.readAsDataURL(file);
      break;
    }
  };

  const copyText = (key: string, val: string) => {
    navigator.clipboard.writeText(val).catch(() => {});
    setCopiedId(key);
    setTimeout(() => setCopiedId((prev) => (prev === key ? '' : prev)), 1500);
  };

  const currentSectionObj = useMemo(
    () => sections.find((s) => s.name.toLowerCase() === activeSection.toLowerCase()) ?? null,
    [sections, activeSection]
  );

  const filteredNotes = useMemo(() => {
    const q = query.trim().toLowerCase();
    return allNotes.filter((n) => {
      if (activeSection !== 'all' && n.section.toLowerCase() !== activeSection.toLowerCase()) {
        return false;
      }
      if (statusFilter === 'active' && n.status === 'used') return false;
      if (
        statusFilter !== 'all' &&
        statusFilter !== 'active' &&
        n.status !== statusFilter
      ) {
        return false;
      }
      if (!q) return true;
      return (
        n.title.toLowerCase().includes(q) ||
        (n.context ?? '').toLowerCase().includes(q) ||
        n.section.toLowerCase().includes(q) ||
        n.bodyMarkdown.toLowerCase().includes(q)
      );
    });
  }, [allNotes, activeSection, statusFilter, query]);

  const pushCount = useMemo(
    () =>
      allNotes.filter(
        (n) => n.hasLocal && (n.syncStatus === 'local_only' || n.syncStatus === 'modified')
      ).length,
    [allNotes]
  );

  const pullCount = useMemo(
    () =>
      allNotes.filter(
        (n) => n.hasDrive && (n.syncStatus === 'drive_only' || n.syncStatus === 'modified')
      ).length,
    [allNotes]
  );

  const runBatch = async (name: string, fn: () => Promise<NotesActionResult>) => {
    setBusyAction(name);
    try {
      const res = await fn();
      setFeedback(res.message);
    } catch (err: any) {
      setFeedback(err?.message || String(err));
    } finally {
      setBusyAction('');
    }
  };

  return (
    <div className="flex flex-col h-full min-h-0 overflow-hidden select-none text-xs">
      {scanning && <div className="sf-net-bar shrink-0" />}
      {/* Top Bar */}
      <div
        className="px-5 py-4 border-b space-y-3 shrink-0"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
      >
        <SyncPageHeader
          icon={<StickyNote size={18} />}
          title="Notes Library Sync"
          subtitle={`${scan?.totalNotes ?? 0} total · ${(scan?.totalNotes ?? 0) - (scan?.usedCount ?? 0)} active · Folder-backed Markdown + images across streams, clip-caption & custom sections`}
          driveScanned={Boolean(scan?.driveConnected)}
          refreshing={scanning}
          rescanDisabled={scanning || Boolean(busyAction)}
          rescanTitle="Rescan: Refresh local Notes folders and Google Drive notes"
          onRescan={onRefreshScan}
          pullCount={pullCount}
          pullDisabled={!scan?.driveConnected || Boolean(busyAction) || pullCount === 0}
          pullTitle="Pull Notes: Download Drive-only note folders into local Notes workspace"
          onPull={() => runBatch('pull', () => onPullNotes([], false))}
          pushCount={pushCount}
          pushDisabled={!scan?.driveConnected || Boolean(busyAction) || pushCount === 0}
          pushTitle="Push Notes: Upload local modified/new notes and images to Google Drive"
          onPush={() => runBatch('push', () => onPushNotes([]))}
          secondaryActions={
            <>
              <button
                type="button"
                onClick={() => {
                  setNewSectionName('');
                  setNewSectionOpen(true);
                }}
                className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 cursor-pointer"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                title="New Folder Section: Create a custom folder for notes"
              >
                <FolderPlus size={12} />
              </button>
              <button
                type="button"
                onClick={() => {
                  const sec =
                    activeSection !== 'all'
                      ? activeSection
                      : sections[0]?.name || 'streams';
                  setCreateSection(sec);
                  setCreateTitle('');
                  setCreateContext('');
                  setCreateStatus('draft');
                  setCreateBody('');
                  setCreateOpen(true);
                }}
                className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-medium hover:opacity-85 cursor-pointer"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                title="New Note: Create a new note folder + Markdown card"
              >
                <Plus size={12} />
                <span>Note</span>
              </button>
              <FolderMappingCard
                mode="button"
                title="Notes Folder ↔ Drive Mapping"
                localLabel="Local Notes Folder"
                localPlaceholder="Choose or create local Notes root"
                localDir={scan?.localDir || ''}
                driveFolderId={scan?.driveFolderId || ''}
                driveFolderName={scan?.driveFolderName || ''}
                driveConnected={driveConnected}
                onPickLocalDir={onPickLocalDir}
                onSelectDriveFolder={(id, name) => onSaveConfig(scan?.localDir || '', id, name)}
                onBrowseFolders={onBrowseFolders}
                onCreateFolder={onCreateDriveFolder}
                onOpenLocalPath={onOpenPath}
                onOpenExternalUrl={onOpenExternalUrl}
                onJumpToSetup={onJumpToSetup}
                extraExpandedContent={
                  driveConnected && !scan?.driveFolderId ? (
                    <div className="flex items-center justify-between gap-2 pt-1 text-[11px]">
                      <span style={{ color: 'var(--text-muted)' }}>
                        Quick setup: auto-create <span className="font-mono">notes</span> under your ShortFlow Drive root
                      </span>
                      <button
                        type="button"
                        onClick={() => onConnectDriveFolder('notes')}
                        className="px-2.5 py-1 rounded-lg text-[11px] font-medium text-white cursor-pointer hover:opacity-90"
                        style={{ background: 'var(--accent)' }}
                      >
                        Auto-Create & Link "notes"
                      </button>
                    </div>
                  ) : undefined
                }
              />
            </>
          }
        />

        {/* Section Tabs + Anti-Clutter Filters */}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-1.5 overflow-x-auto pb-0.5">
            <button
              type="button"
              onClick={() => setActiveSection('all')}
              className={`px-2.5 py-1 rounded-full border text-[11px] font-medium cursor-pointer ${
                activeSection === 'all' ? 'border-sky-400/60 bg-sky-500/15 text-sky-200' : 'opacity-75 hover:opacity-100'
              }`}
              style={activeSection !== 'all' ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
            >
              All ({allNotes.length})
            </button>

            {sections.map((sec) => {
              const active = activeSection.toLowerCase() === sec.name.toLowerCase();
              return (
                <button
                  key={sec.name}
                  type="button"
                  onClick={() => setActiveSection(sec.name)}
                  className={`px-2.5 py-1 rounded-full border text-[11px] font-medium cursor-pointer flex items-center gap-1.5 shrink-0 ${
                    active ? 'border-sky-400/60 bg-sky-500/15 text-sky-200' : 'opacity-80 hover:opacity-100'
                  }`}
                  style={!active ? { borderColor: 'var(--border-main)', background: 'var(--bg-app)' } : undefined}
                >
                  <span>{sec.displayName}</span>
                  <span className="text-[10px] opacity-75">({sec.noteCount})</span>
                  {sec.outOfSyncCount > 0 && (
                    <span className="w-1.5 h-1.5 rounded-full bg-amber-400" title={`${sec.outOfSyncCount} out of sync`} />
                  )}
                </button>
              );
            })}

            {/* Unified 3-Way Section Mode Pill when one section is active */}
            {currentSectionObj && scan?.driveConnected && (
              <div className="ml-2">
                <FolderPinPill
                  effectivePin={currentSectionObj.pin || ''}
                  disabled={Boolean(busyAction)}
                  onChange={(nextPin) => onSetSectionPin(currentSectionObj.name, nextPin)}
                />
              </div>
            )}
          </div>

          <div className="flex items-center gap-2">
            {/* Status Filter Pills */}
            <div
              className="inline-flex rounded-lg border p-0.5 text-[10px]"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              {(
                [
                  { id: 'active', label: 'Active' },
                  { id: 'draft', label: 'Draft' },
                  { id: 'ready', label: 'Ready' },
                  { id: 'used', label: 'Used' },
                  { id: 'all', label: 'All' },
                ] as const
              ).map((st) => (
                <button
                  key={st.id}
                  type="button"
                  onClick={() => setStatusFilter(st.id)}
                  className={`px-2 py-0.5 rounded-md cursor-pointer ${
                    statusFilter === st.id ? 'bg-white/10 font-semibold text-white' : 'opacity-65 hover:opacity-100'
                  }`}
                >
                  {st.label}
                </button>
              ))}
            </div>

            {/* Search */}
            <div className="relative">
              <Search size={12} className="absolute left-2.5 top-1/2 -translate-y-1/2 opacity-50" />
              <input
                type="text"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Filter notes..."
                className="pl-7 pr-2.5 py-1 rounded-lg border text-[11px] w-44 outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
            </div>
          </div>
        </div>

        {(feedback || scan?.error) && (
          <div
            className="px-3 py-1.5 rounded-lg border text-[11px] flex items-center justify-between gap-2"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          >
            <span className={scan?.error ? 'text-amber-300' : 'text-emerald-300'}>
              {scan?.error || feedback}
            </span>
            <button
              type="button"
              onClick={() => setFeedback('')}
              className="opacity-60 hover:opacity-100 cursor-pointer"
            >
              <X size={11} />
            </button>
          </div>
        )}
      </div>

      {/* Google Keep-Style Compact Card Grid */}
      <div className="flex-1 min-h-0 overflow-y-auto p-4 select-text">
        {filteredNotes.length === 0 ? (
          <div className="h-full flex flex-col items-center justify-center text-center max-w-md mx-auto space-y-2.5 opacity-80">
            <StickyNote size={34} className="opacity-40" />
            <div className="text-sm font-medium">No notes matching this filter</div>
            <p className="text-xs leading-relaxed" style={{ color: 'var(--text-muted)' }}>
              Create a note manually, paste screenshots directly inside a card, or generate a stream/clip package in AI Studio and save it straight into Notes.
            </p>
          </div>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4 2xl:grid-cols-5 gap-2.5 items-start">
            {filteredNotes.map((card) => {
              const stMeta = STATUS_META[card.status] ?? STATUS_META.draft;
              const syncMeta = getNoteSyncBadge(card);
              const imgCount = card.images?.length ?? 0;
              return (
                <div
                  key={card.id}
                  onClick={() => openEditor(card)}
                  className="group rounded-xl border overflow-hidden cursor-pointer transition-all hover:border-sky-400/50 flex flex-col"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                >
                  {/* Compact cover image strip (anti-clutter) */}
                  {card.coverUrl && (
                    <div
                      className="relative w-full h-20 bg-black/30 overflow-hidden border-b"
                      style={{ borderColor: 'var(--border-main)' }}
                    >
                      <img
                        src={card.coverUrl}
                        alt={card.title}
                        className="w-full h-full object-cover group-hover:scale-[1.02] transition-transform"
                      />
                      {imgCount > 1 && (
                        <span className="absolute bottom-1 right-1 text-[8px] px-1.5 py-0.5 rounded-full bg-black/75 text-white border border-white/15">
                          +{imgCount - 1}
                        </span>
                      )}
                    </div>
                  )}

                  <div className="p-2 space-y-1 flex flex-col">
                    {/* Header row: Done/Used checkbox + Title + Status/Sync chips */}
                    <div className="flex items-start justify-between gap-1">
                      <div className="flex items-start gap-1.5 min-w-0">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            onSetNoteStatus(card.id, card.status === 'used' ? 'ready' : 'used');
                          }}
                          className={`mt-0.5 w-3.5 h-3.5 rounded border flex items-center justify-center shrink-0 cursor-pointer transition-colors ${
                            card.status === 'used'
                              ? 'border-emerald-400 bg-emerald-500 text-white'
                              : 'hover:border-sky-400'
                          }`}
                          style={card.status !== 'used' ? { borderColor: 'var(--border-main)' } : undefined}
                          title={card.status === 'used' ? 'Mark Ready (uncheck Used)' : 'Mark as Used'}
                        >
                          {card.status === 'used' && <Check size={9} />}
                        </button>
                        <h3
                          className={`text-[11px] font-semibold leading-tight line-clamp-2 ${
                            card.status === 'used' ? 'line-through opacity-60' : ''
                          }`}
                        >
                          {card.title}
                        </h3>
                      </div>

                      <div className="flex items-center gap-0.5 shrink-0">
                        <span className={`text-[8px] px-1 py-0.5 rounded-full border font-medium leading-none ${stMeta.cls}`}>
                          {stMeta.label}
                        </span>
                        <span
                          className={`text-[8px] px-1 py-0.5 rounded-full leading-none ${syncMeta.cls}`}
                          title={syncMeta.title}
                        >
                          {syncMeta.label}
                        </span>
                      </div>
                    </div>

                    {/* Compact Meta Row */}
                    {(card.dateTime || card.context || activeSection === 'all' || (!card.coverUrl && imgCount > 0)) && (
                      <div className="flex items-center gap-1 flex-wrap text-[9px] leading-tight" style={{ color: 'var(--text-muted)' }}>
                        {card.dateTime && <span>{card.dateTime}</span>}
                        {card.context && (
                          <span className="px-1.5 py-0 rounded-full bg-purple-500/15 text-purple-300">
                            {card.context}
                          </span>
                        )}
                        {activeSection === 'all' && (
                          <span
                            className="px-1.5 py-0 rounded-full border"
                            style={{ borderColor: 'var(--border-main)' }}
                          >
                            {card.section}
                          </span>
                        )}
                        {!card.coverUrl && imgCount > 0 && <span>🖼 {imgCount}</span>}
                      </div>
                    )}

                    {/* Compact Text Snippet */}
                    {card.snippet && (
                      <p
                        className="text-[10px] leading-snug line-clamp-1"
                        style={{ color: 'var(--text-muted)' }}
                      >
                        {card.snippet}
                      </p>
                    )}

                    {/* Drive-only quick indicator when not yet pulled */}
                    {!card.hasLocal && card.hasDrive && (
                      <div className="flex items-center justify-between gap-2 rounded-md border px-2 py-0.5 text-[9px] border-sky-400/30 bg-sky-500/10 text-sky-200">
                        <span>Drive only — Pull to edit</span>
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            runBatch('pull-one', () => onPullNotes([card.id], false));
                          }}
                          className="underline font-medium cursor-pointer"
                        >
                          Pull
                        </button>
                      </div>
                    )}

                    {/* Compact 1-click Copy Pills (up to 2 on card; full set inside editor) */}
                    {card.copyBlocks && card.copyBlocks.length > 0 && (
                      <div className="flex flex-wrap gap-1">
                        {card.copyBlocks.slice(0, 2).map((blk) => {
                          const ck = `${card.id}::${blk.label}`;
                          const done = copiedId === ck;
                          return (
                            <button
                              key={blk.label}
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation();
                                copyText(ck, blk.value);
                              }}
                              className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[9px] hover:border-sky-400/50 cursor-pointer"
                              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                              title={`Copy ${blk.label}`}
                            >
                              {done ? <Check size={8} className="text-emerald-400" /> : <Copy size={8} />}
                              <span className="truncate max-w-[80px]">{done ? 'Copied' : blk.label}</span>
                            </button>
                          );
                        })}
                      </div>
                    )}

                    {/* Single Compact Footer Row: 3-Way Pill + Quick Actions */}
                    <div
                      className="pt-1 border-t flex items-center justify-between gap-1"
                      style={{ borderColor: 'var(--border-main)' }}
                      onClick={(e) => e.stopPropagation()}
                    >
                      <FolderPinPill
                        effectivePin={card.effectivePin}
                        inheritedFrom={card.inheritedFrom}
                        disabled={Boolean(busyAction)}
                        onChange={(nextPin) => {
                          handleCardPinChange(card, nextPin).catch(() => {});
                        }}
                      />

                      <div className="flex items-center gap-0.5 shrink-0 opacity-75 group-hover:opacity-100">
                        <button
                          type="button"
                          onClick={() => onOpenInStudio(card)}
                          className="p-1 rounded hover:bg-white/10 cursor-pointer"
                          title="Open in AI Studio"
                        >
                          <Sparkles size={11} style={{ color: 'var(--accent)' }} />
                        </button>
                        {card.localDir && (
                          <button
                            type="button"
                            onClick={() => onOpenPath(card.localDir!)}
                            className="p-1 rounded hover:bg-white/10 cursor-pointer"
                            title="Open Note Folder"
                          >
                            <FolderOpen size={11} />
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => setDeleteTargetNote(card)}
                          className="p-1 rounded text-rose-300/80 hover:text-rose-300 hover:bg-rose-500/15 cursor-pointer"
                          title="Delete Entire Note Folder"
                        >
                          <Trash2 size={11} />
                        </button>
                      </div>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* Note Editor Modal */}
      {editingNote && (
        <div
          className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4"
          onPaste={handlePasteInEditor}
          onClick={() => setEditingId('')}
        >
          <div
            className="w-full max-w-4xl max-h-[88vh] rounded-2xl border shadow-2xl flex flex-col overflow-hidden"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            onClick={(e) => e.stopPropagation()}
          >
            {/* Modal Top Header */}
            <div
              className="px-4 py-3 border-b flex flex-wrap items-center justify-between gap-2 shrink-0"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
            >
              <div className="flex items-center gap-2 flex-1 min-w-[220px]">
                <input
                  type="text"
                  value={editTitle}
                  disabled={!editingNote.hasLocal}
                  onChange={(e) => {
                    setEditTitle(e.target.value);
                    setDirty(true);
                  }}
                  placeholder="Note title..."
                  className="flex-1 bg-transparent border-b border-transparent focus:border-sky-400/60 text-sm font-semibold outline-none py-0.5"
                />
              </div>

              <div className="flex items-center gap-1.5 flex-wrap">
                <input
                  type="text"
                  value={editContext}
                  disabled={!editingNote.hasLocal}
                  onChange={(e) => {
                    setEditContext(e.target.value);
                    setDirty(true);
                  }}
                  placeholder="Game / Context"
                  className="px-2 py-1 rounded-lg border text-[11px] w-28 outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />

                {(['draft', 'ready', 'used'] as NoteStatus[]).map((st) => (
                  <button
                    key={st}
                    type="button"
                    disabled={!editingNote.hasLocal}
                    onClick={() => {
                      setEditStatus(st);
                      setDirty(true);
                    }}
                    className={`px-2 py-1 rounded-lg border text-[10px] font-medium cursor-pointer ${
                      editStatus === st ? STATUS_META[st].cls : 'opacity-55 hover:opacity-90'
                    }`}
                    style={editStatus !== st ? { borderColor: 'var(--border-main)' } : undefined}
                  >
                    {STATUS_META[st].label}
                  </button>
                ))}

                {editingNote.localDir && (
                  <button
                    type="button"
                    onClick={() => onOpenPath(editingNote.localDir!)}
                    className="p-1.5 rounded-lg border hover:bg-white/5 cursor-pointer"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                    title="Open Folder"
                  >
                    <FolderOpen size={13} />
                  </button>
                )}

                <button
                  type="button"
                  onClick={() => setDeleteTargetNote(editingNote)}
                  className="p-1.5 rounded-lg border border-rose-500/35 text-rose-300 hover:bg-rose-500/15 cursor-pointer"
                  title="Delete Entire Note Folder"
                >
                  <Trash2 size={13} />
                </button>

                <button
                  type="button"
                  onClick={() => setEditingId('')}
                  className="p-1.5 rounded-lg hover:bg-white/10 cursor-pointer"
                >
                  <X size={15} />
                </button>
              </div>
            </div>

            {/* Attached Images Strip */}
            <div
              className="px-4 py-2.5 border-b flex items-center gap-2.5 overflow-x-auto shrink-0"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              {editingNote.hasLocal && (
                <button
                  type="button"
                  disabled={Boolean(busyAction)}
                  onClick={() => onPickAttachImages(editingNote.id)}
                  className="h-16 px-3 rounded-xl border border-dashed flex flex-col items-center justify-center gap-1 text-[10px] hover:border-sky-400/60 cursor-pointer shrink-0"
                  style={{ borderColor: 'var(--border-main)' }}
                  title="Attach Images (or press Ctrl+V anywhere in this editor to paste a screenshot)"
                >
                  <ImagePlus size={14} />
                  <span>Add / Paste Img</span>
                </button>
              )}

              {(editingNote.images ?? []).map((img) => (
                <div
                  key={img.fileName}
                  className="relative group h-16 w-28 rounded-xl border overflow-hidden shrink-0 bg-black/30"
                  style={{ borderColor: img.isCover ? 'var(--accent)' : 'var(--border-main)' }}
                >
                  {img.previewUrl ? (
                    <img
                      src={img.previewUrl}
                      alt={img.fileName}
                      onClick={() =>
                        setLightbox({
                          title: img.fileName,
                          url: img.previewUrl!,
                          path: img.localPath,
                        })
                      }
                      className="w-full h-full object-cover cursor-pointer"
                    />
                  ) : (
                    <div className="w-full h-full flex items-center justify-center text-[9px] px-1 text-center opacity-70">
                      {img.fileName}
                    </div>
                  )}

                  <div className="absolute top-1 right-1 flex items-center gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity">
                    {!img.isCover && editingNote.hasLocal && (
                      <button
                        type="button"
                        onClick={() => onSetCoverImage(editingNote.id, img.fileName)}
                        className="p-0.5 rounded bg-black/75 text-amber-300 cursor-pointer"
                        title="Set as Card Cover"
                      >
                        <Star size={10} />
                      </button>
                    )}
                    {img.localExists && (
                      <button
                        type="button"
                        onClick={() => onRemoveImage(editingNote.id, img.fileName)}
                        className="p-0.5 rounded bg-black/75 text-rose-300 cursor-pointer"
                        title="Remove Image (Recycle Bin)"
                      >
                        <X size={10} />
                      </button>
                    )}
                  </div>
                </div>
              ))}
            </div>

            {/* Editor Mode Tabs */}
            <div
              className="px-4 py-1.5 border-b flex items-center justify-between gap-2 shrink-0"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <div className="flex items-center gap-1 text-[11px]">
                <button
                  type="button"
                  onClick={() => setEditTab('preview')}
                  className={`px-2.5 py-1 rounded-md cursor-pointer ${
                    editTab === 'preview' ? 'bg-white/10 font-medium' : 'opacity-65 hover:opacity-100'
                  }`}
                >
                  Markdown View
                </button>
                <button
                  type="button"
                  onClick={() => setEditTab('edit')}
                  className={`px-2.5 py-1 rounded-md cursor-pointer ${
                    editTab === 'edit' ? 'bg-white/10 font-medium' : 'opacity-65 hover:opacity-100'
                  }`}
                >
                  Edit Markdown
                </button>
                {(editingNote.copyBlocks?.length ?? 0) > 0 && (
                  <button
                    type="button"
                    onClick={() => setEditTab('copy')}
                    className={`px-2.5 py-1 rounded-md cursor-pointer ${
                      editTab === 'copy' ? 'bg-white/10 font-medium' : 'opacity-65 hover:opacity-100'
                    }`}
                  >
                    Quick Copy ({editingNote.copyBlocks!.length})
                  </button>
                )}
              </div>

              <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                {editingNote.section} / {editingNote.folderName}
              </span>
            </div>

            {/* Modal Main Body */}
            <div className="flex-1 min-h-0 overflow-y-auto p-4 select-text">
              {editTab === 'edit' && (
                <textarea
                  value={editBody}
                  disabled={!editingNote.hasLocal}
                  onChange={(e) => {
                    setEditBody(e.target.value);
                    setDirty(true);
                  }}
                  onKeyDown={(e) => {
                    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
                      e.preventDefault();
                      handleSaveEditor();
                    }
                  }}
                  placeholder="Write Markdown notes... Use ## Headings (e.g. ## Final Title, ## Description, ## Tags) to enable 1-click copy blocks."
                  className="w-full h-full min-h-[280px] rounded-xl border p-3 text-xs font-mono leading-relaxed outline-none resize-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
              )}

              {editTab === 'preview' && (
                <MarkdownRenderer
                  content={editBody}
                  onOpenExternalUrl={onOpenExternalUrl}
                />
              )}

              {editTab === 'copy' && (
                <div className="space-y-2.5">
                  {(editingNote.copyBlocks ?? []).map((blk) => {
                    const ck = `modal::${editingNote.id}::${blk.label}`;
                    const copied = copiedId === ck;
                    return (
                      <div
                        key={blk.label}
                        className="rounded-xl border p-3 space-y-1.5"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-[11px] font-semibold">{blk.label}</span>
                          <button
                            type="button"
                            onClick={() => copyText(ck, blk.value)}
                            className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md border text-[10px] hover:border-sky-400/60 cursor-pointer"
                            style={{ borderColor: 'var(--border-main)' }}
                          >
                            {copied ? (
                              <>
                                <CheckCircle2 size={10} className="text-emerald-400" />
                                Copied
                              </>
                            ) : (
                              <>
                                <Copy size={10} />
                                Copy
                              </>
                            )}
                          </button>
                        </div>
                        <pre className="text-[11px] whitespace-pre-wrap font-sans leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                          {blk.value}
                        </pre>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            {/* Modal Footer */}
            <div
              className="px-4 py-2.5 border-t flex items-center justify-between gap-2 shrink-0"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
            >
              <button
                type="button"
                onClick={() => {
                  const n = editingNote;
                  setEditingId('');
                  onOpenInStudio(n);
                }}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border text-xs hover:border-sky-400/50 cursor-pointer"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              >
                <Sparkles size={12} style={{ color: 'var(--accent)' }} />
                Open in AI Studio
              </button>

              <div className="flex items-center gap-2">
                {editingNote.hasLocal && (
                  <button
                    type="button"
                    disabled={Boolean(busyAction)}
                    onClick={handleSaveEditor}
                    className="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-xs font-medium text-white hover:opacity-90 cursor-pointer disabled:opacity-45"
                    style={{ background: 'var(--accent)' }}
                  >
                    <Check size={13} />
                    {dirty ? 'Save Changes' : 'Save'}
                  </button>
                )}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Lightbox Image Modal */}
      {lightbox && (
        <div
          className="fixed inset-0 z-[60] bg-black/85 flex items-center justify-center p-6"
          onClick={() => setLightbox(null)}
        >
          <div
            className="max-w-4xl w-full rounded-2xl border overflow-hidden shadow-2xl"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div
              className="px-4 py-2.5 border-b flex items-center justify-between gap-2"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-xs font-semibold truncate">{lightbox.title}</span>
              <div className="flex items-center gap-2">
                {lightbox.path && (
                  <button
                    type="button"
                    onClick={() => onOpenPath(lightbox.path!)}
                    className="inline-flex items-center gap-1 px-2 py-1 rounded border text-[11px] hover:bg-white/5 cursor-pointer"
                    style={{ borderColor: 'var(--border-main)' }}
                  >
                    <ExternalLink size={11} />
                    Open Externally
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => setLightbox(null)}
                  className="p-1 rounded hover:bg-white/10 cursor-pointer"
                >
                  <X size={14} />
                </button>
              </div>
            </div>
            <div className="p-3 flex items-center justify-center bg-black/50 max-h-[75vh]">
              <img src={lightbox.url} alt={lightbox.title} className="max-h-[70vh] object-contain rounded" />
            </div>
          </div>
        </div>
      )}

      {/* Create Note Modal */}
      {createOpen && (
        <div
          className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4"
          onClick={() => setCreateOpen(false)}
        >
          <div
            className="w-full max-w-lg rounded-2xl border p-4 space-y-3 shadow-2xl"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold">New Note Folder</h3>
              <button type="button" onClick={() => setCreateOpen(false)} className="cursor-pointer">
                <X size={15} />
              </button>
            </div>

            <div className="grid grid-cols-2 gap-2">
              <div className="space-y-1">
                <label className="text-[10px] uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                  Section Folder
                </label>
                <select
                  value={createSection}
                  onChange={(e) => setCreateSection(e.target.value)}
                  className="w-full rounded-lg border px-2.5 py-1.5 text-xs outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  {sections.map((s) => (
                    <option key={s.name} value={s.name}>
                      {s.displayName}
                    </option>
                  ))}
                </select>
              </div>

              <div className="space-y-1">
                <label className="text-[10px] uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                  Game / Context
                </label>
                <input
                  type="text"
                  value={createContext}
                  onChange={(e) => setCreateContext(e.target.value)}
                  placeholder="BGMI, Valorant..."
                  className="w-full rounded-lg border px-2.5 py-1.5 text-xs outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
              </div>
            </div>

            <div className="space-y-1">
              <label className="text-[10px] uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                Note Title
              </label>
              <input
                type="text"
                autoFocus
                value={createTitle}
                onChange={(e) => setCreateTitle(e.target.value)}
                placeholder="e.g. Chaos at Sunset — Day 9"
                className="w-full rounded-lg border px-2.5 py-1.5 text-xs outline-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
            </div>

            <div className="space-y-1">
              <label className="text-[10px] uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                Initial Markdown (optional — blank uses section template)
              </label>
              <textarea
                rows={4}
                value={createBody}
                onChange={(e) => setCreateBody(e.target.value)}
                placeholder="Leave blank for default section headings..."
                className="w-full rounded-lg border px-2.5 py-2 text-xs font-mono outline-none resize-none"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              />
            </div>

            <div className="flex items-center justify-between pt-1">
              <div className="flex items-center gap-1">
                {(['draft', 'ready'] as NoteStatus[]).map((st) => (
                  <button
                    key={st}
                    type="button"
                    onClick={() => setCreateStatus(st)}
                    className={`px-2 py-1 rounded border text-[10px] cursor-pointer ${
                      createStatus === st ? STATUS_META[st].cls : 'opacity-65'
                    }`}
                    style={createStatus !== st ? { borderColor: 'var(--border-main)' } : undefined}
                  >
                    {STATUS_META[st].label}
                  </button>
                ))}
              </div>
              <button
                type="button"
                disabled={!createTitle.trim() || Boolean(busyAction)}
                onClick={async () => {
                  setBusyAction('create');
                  try {
                    const card = await onCreateNote({
                      section: createSection,
                      title: createTitle.trim(),
                      context: createContext.trim(),
                      status: createStatus,
                      bodyMarkdown: createBody,
                    });
                    setCreateOpen(false);
                    openEditor(card);
                  } finally {
                    setBusyAction('');
                  }
                }}
                className="px-4 py-1.5 rounded-lg text-xs font-medium text-white cursor-pointer disabled:opacity-45"
                style={{ background: 'var(--accent)' }}
              >
                Create Note
              </button>
            </div>
          </div>
        </div>
      )}

      {/* New Custom Section Modal */}
      {newSectionOpen && (
        <div
          className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4"
          onClick={() => setNewSectionOpen(false)}
        >
          <div
            className="w-full max-w-sm rounded-2xl border p-4 space-y-3 shadow-2xl"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <h3 className="text-sm font-semibold">Create Custom Notes Folder</h3>
            <input
              type="text"
              autoFocus
              value={newSectionName}
              onChange={(e) => setNewSectionName(e.target.value)}
              placeholder="e.g. sponsors, collab-ideas, scripts"
              className="w-full rounded-lg border px-3 py-1.5 text-xs outline-none"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setNewSectionOpen(false)}
                className="px-3 py-1.5 rounded-lg border text-xs cursor-pointer"
                style={{ borderColor: 'var(--border-main)' }}
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={!newSectionName.trim()}
                onClick={async () => {
                  const name = newSectionName.trim();
                  await onCreateSection(name);
                  setActiveSection(name);
                  setNewSectionOpen(false);
                }}
                className="px-3.5 py-1.5 rounded-lg text-xs font-medium text-white cursor-pointer disabled:opacity-45"
                style={{ background: 'var(--accent)' }}
              >
                Create Folder
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Delete Note Folder Confirmation Modal */}
      {deleteTargetNote && (
        <div
          className="fixed inset-0 z-[65] bg-black/75 flex items-center justify-center p-4"
          onClick={() => setDeleteTargetNote(null)}
        >
          <div
            className="w-full max-w-sm rounded-2xl border p-4 space-y-3 shadow-2xl"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start gap-2.5">
              <AlertTriangle size={16} className="text-rose-400 shrink-0 mt-0.5" />
              <div className="space-y-1">
                <div className="text-xs font-semibold">Delete Note Folder?</div>
                <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                  Deletes <span className="font-medium text-white">{deleteTargetNote.title}</span> along with its entire folder (
                  <span className="font-mono">note.md</span>
                  {(deleteTargetNote.images?.length ?? 0) > 0
                    ? ` + ${deleteTargetNote.images!.length} image(s)`
                    : ''}
                  ) to Windows Recycle Bin{deleteTargetNote.hasDrive ? ' / Drive Trash' : ''}.
                </p>
              </div>
            </div>

            <div className="flex flex-col gap-1.5">
              {deleteTargetNote.hasLocal && (
                <button
                  type="button"
                  disabled={Boolean(busyAction)}
                  onClick={async () => {
                    const target = deleteTargetNote;
                    setDeleteTargetNote(null);
                    if (editingId === target.id) setEditingId('');
                    await runBatch('delete', () => onDeleteNote(target.id, 'local'));
                  }}
                  className="w-full py-2 rounded-lg border border-rose-500/35 text-xs text-rose-200 hover:bg-rose-500/15 cursor-pointer"
                >
                  Delete Local Folder (Recycle Bin)
                </button>
              )}

              {deleteTargetNote.hasDrive && (
                <button
                  type="button"
                  disabled={Boolean(busyAction)}
                  onClick={async () => {
                    const target = deleteTargetNote;
                    setDeleteTargetNote(null);
                    if (editingId === target.id) setEditingId('');
                    await runBatch('delete-both', () =>
                      onDeleteNote(target.id, target.hasLocal ? 'both' : 'drive')
                    );
                  }}
                  className="w-full py-2 rounded-lg border border-rose-500/50 bg-rose-500/15 text-xs font-medium text-rose-200 hover:bg-rose-500/25 cursor-pointer"
                >
                  {deleteTargetNote.hasLocal
                    ? 'Delete Local & Google Drive Folder'
                    : 'Trash Google Drive Folder'}
                </button>
              )}

              <button
                type="button"
                onClick={() => setDeleteTargetNote(null)}
                className="w-full py-1.5 rounded-lg border text-xs cursor-pointer"
                style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              >
                Cancel
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Per-Note 3-Way Pin Cleanup Confirmation Modal */}
      {pinConfirm && (
        <div
          className="fixed inset-0 z-[65] bg-black/75 flex items-center justify-center p-4"
          onClick={() => setPinConfirm(null)}
        >
          <div
            className="w-full max-w-md rounded-2xl border p-4 space-y-3 shadow-2xl"
            style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="space-y-1">
              <h3 className="text-xs font-semibold">
                {pinConfirm.nextPin === 'drive_only'
                  ? `Switch "${pinConfirm.card.title}" to Drive Only?`
                  : `Switch "${pinConfirm.card.title}" to Local Only?`}
              </h3>
              <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                {pinConfirm.nextPin === 'drive_only'
                  ? 'Clear the local folder (Recycle Bin) after verifying it is saved on Google Drive, or just pin it silently?'
                  : 'Remove the Google Drive folder (Trash) while keeping your local copy, or just pin it silently?'}
              </p>
            </div>

            <div className="flex flex-col gap-1.5">
              <button
                type="button"
                disabled={Boolean(busyAction)}
                onClick={async () => {
                  const target = pinConfirm;
                  setPinConfirm(null);
                  await runBatch('pin-cleanup', () =>
                    onSetNotePin(target.card.id, target.nextPin, true)
                  );
                }}
                className="w-full py-2 rounded-lg text-xs font-medium text-white cursor-pointer hover:opacity-90"
                style={{ background: 'var(--accent)' }}
              >
                {pinConfirm.nextPin === 'drive_only'
                  ? 'Sync to Drive & Clear Local Copy (Recycle Bin)'
                  : 'Keep Local & Trash Google Drive Copy'}
              </button>

              <button
                type="button"
                disabled={Boolean(busyAction)}
                onClick={async () => {
                  const target = pinConfirm;
                  setPinConfirm(null);
                  await runBatch('pin-quiet', () =>
                    onSetNotePin(target.card.id, target.nextPin, false)
                  );
                }}
                className="w-full py-2 rounded-lg border text-xs cursor-pointer hover:bg-white/5"
                style={{ borderColor: 'var(--border-main)' }}
              >
                {pinConfirm.nextPin === 'drive_only'
                  ? 'Pin Drive Only (Keep Local Copy)'
                  : 'Pin Local Only (Keep Drive Copy)'}
              </button>

              <button
                type="button"
                onClick={() => setPinConfirm(null)}
                className="w-full py-1.5 rounded-lg border text-xs cursor-pointer"
                style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              >
                Cancel
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
