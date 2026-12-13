import React, { useEffect, useState } from 'react';
import {
  AlertTriangle,
  ArrowDownToLine,
  Copy,
  Edit3,
  FolderSync,
  HardDrive,
  RefreshCw,
  Trash2,
  X,
} from 'lucide-react';
import type {
  OBSClipItem,
  OBSConflictItem,
  OBSConflictResolution,
  OBSFolderPin,
  OBSMigrationInfo,
  OBSTrashTarget,
} from '../types';

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function validateClientFilename(raw: string, oldName: string): { valid: boolean; finalName: string; err: string } {
  const trimmed = raw.trim();
  if (!trimmed) return { valid: false, finalName: '', err: 'Filename cannot be empty.' };
  if (/[<>:"/\\|?*]/.test(trimmed) || trimmed.includes('..')) {
    return { valid: false, finalName: '', err: 'Contains invalid Windows filename characters (< > : " / \\ | ? *).' };
  }
  if (trimmed.endsWith('.') || trimmed.endsWith(' ')) {
    return { valid: false, finalName: '', err: 'Filename cannot end with a space or dot.' };
  }
  const dotIdx = oldName.lastIndexOf('.');
  const oldExt = dotIdx > 0 ? oldName.slice(dotIdx) : '';
  const hasNewExt = trimmed.lastIndexOf('.') > 0;
  const finalName = !hasNewExt && oldExt ? trimmed + oldExt : trimmed;
  return { valid: true, finalName, err: '' };
}

export interface RenameModalProps {
  item: OBSClipItem | null;
  busy: boolean;
  onClose: () => void;
  onConfirm: (itemKey: string, newName: string) => Promise<void>;
}

export function OBSRenameModal({ item, busy, onClose, onConfirm }: RenameModalProps) {
  const [draftName, setDraftName] = useState('');
  const [submitErr, setSubmitErr] = useState('');

  useEffect(() => {
    if (item) {
      setDraftName(item.fileName);
      setSubmitErr('');
    }
  }, [item]);

  if (!item) return null;
  const check = validateClientFilename(draftName, item.fileName);
  const unchanged = check.finalName === item.fileName;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!check.valid || unchanged || busy) return;
    setSubmitErr('');
    try {
      await onConfirm(item.key, draftName);
      onClose();
    } catch (err: any) {
      setSubmitErr(err?.message || String(err));
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
      <form
        onSubmit={submit}
        className="w-full max-w-md rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between px-4 py-3 border-b" style={{ borderColor: 'var(--border-main)' }}>
          <div className="flex items-center gap-2 font-semibold text-sm">
            <Edit3 size={15} style={{ color: 'var(--accent)' }} />
            <span>Rename OBS File</span>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 space-y-3">
          <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
            Scope:{' '}
            <strong className="text-[var(--text-main)]">
              {item.localExists && item.driveExists
                ? 'Local + Google Drive (atomic 2-way rename with automatic rollback)'
                : item.localExists
                ? 'Local file only'
                : 'Google Drive file only'}
            </strong>
          </div>

          <div className="space-y-1">
            <label className="font-medium block">New Filename</label>
            <input
              type="text"
              autoFocus
              value={draftName}
              onChange={(e) => {
                setDraftName(e.target.value);
                setSubmitErr('');
              }}
              className="w-full px-3 py-2 rounded-lg border outline-none text-xs"
              style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
            />
            {check.valid && check.finalName !== draftName.trim() && (
              <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                Extension preserved: <code>{check.finalName}</code>
              </div>
            )}
          </div>

          {(!check.valid || submitErr) && (
            <div className="flex items-start gap-1.5 rounded-lg border border-rose-500/40 bg-rose-500/10 p-2 text-[11px] text-rose-300">
              <AlertTriangle size={13} className="shrink-0 mt-0.5" />
              <span>{check.err || submitErr}</span>
            </div>
          )}
        </div>

        <div className="flex items-center justify-end gap-2 px-4 py-3 border-t" style={{ borderColor: 'var(--border-main)' }}>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="px-3 py-1.5 rounded-lg border hover:opacity-85"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={busy || !check.valid || unchanged}
            className="px-3.5 py-1.5 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-45"
            style={{ background: 'var(--accent)' }}
          >
            {busy ? 'Validating & Renaming...' : 'Rename'}
          </button>
        </div>
      </form>
    </div>
  );
}

export interface TrashModalProps {
  item: OBSClipItem | null;
  busy: boolean;
  onClose: () => void;
  onConfirm: (itemKey: string, target: OBSTrashTarget) => Promise<void>;
}

export function OBSTrashModal({ item, busy, onClose, onConfirm }: TrashModalProps) {
  const [target, setTarget] = useState<OBSTrashTarget>('local');
  const [submitErr, setSubmitErr] = useState('');

  useEffect(() => {
    if (!item) return;
    if (item.localExists && item.driveExists) setTarget('both');
    else if (item.localExists) setTarget('local');
    else setTarget('drive');
    setSubmitErr('');
  }, [item]);

  if (!item) return null;

  const handleConfirm = async () => {
    setSubmitErr('');
    try {
      await onConfirm(item.key, target);
      onClose();
    } catch (err: any) {
      setSubmitErr(err?.message || String(err));
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
      <div
        className="w-full max-w-md rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between px-4 py-3 border-b" style={{ borderColor: 'var(--border-main)' }}>
          <div className="flex items-center gap-2 font-semibold text-sm text-rose-400">
            <Trash2 size={15} />
            <span>Confirm Move to Trash</span>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 space-y-3">
          <p className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
            Nothing is permanently deleted: local files go to the{' '}
            <strong>Windows Recycle Bin</strong> and remote files go to{' '}
            <strong>Google Drive Trash</strong>.
          </p>
          <div
            className="rounded-xl border px-3 py-2 font-medium truncate"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          >
            {item.fileName} ({formatBytes(item.sizeBytes)})
          </div>

          <div className="space-y-1.5">
            {item.localExists && item.driveExists && (
              <label
                className="flex items-start gap-2 rounded-xl border p-2.5 cursor-pointer"
                style={{
                  borderColor: target === 'both' ? 'var(--accent)' : 'var(--border-main)',
                  background: target === 'both' ? 'var(--accent-soft)' : 'transparent',
                }}
              >
                <input
                  type="radio"
                  name="trash-target"
                  checked={target === 'both'}
                  onChange={() => setTarget('both')}
                  className="mt-0.5"
                />
                <div>
                  <div className="font-semibold">Trash Both (Local Recycle Bin + Drive Trash)</div>
                  <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    Removes both local and Google Drive copies recoverably.
                  </div>
                </div>
              </label>
            )}

            {item.localExists && (
              <label
                className="flex items-start gap-2 rounded-xl border p-2.5 cursor-pointer"
                style={{
                  borderColor: target === 'local' ? 'var(--accent)' : 'var(--border-main)',
                  background: target === 'local' ? 'var(--accent-soft)' : 'transparent',
                }}
              >
                <input
                  type="radio"
                  name="trash-target"
                  checked={target === 'local'}
                  onChange={() => setTarget('local')}
                  className="mt-0.5"
                />
                <div>
                  <div className="font-semibold">Local Windows Recycle Bin Only</div>
                  <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    {item.driveExists
                      ? 'Frees disk space locally while keeping the clip on Google Drive (status becomes Drive Only).'
                      : 'Moves the local file recoverably to Windows Recycle Bin.'}
                  </div>
                </div>
              </label>
            )}

            {item.driveExists && (
              <label
                className="flex items-start gap-2 rounded-xl border p-2.5 cursor-pointer"
                style={{
                  borderColor: target === 'drive' ? 'var(--accent)' : 'var(--border-main)',
                  background: target === 'drive' ? 'var(--accent-soft)' : 'transparent',
                }}
              >
                <input
                  type="radio"
                  name="trash-target"
                  checked={target === 'drive'}
                  onChange={() => setTarget('drive')}
                  className="mt-0.5"
                />
                <div>
                  <div className="font-semibold">Google Drive Trash Only</div>
                  <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    {item.localExists
                      ? 'Trashes the remote Drive copy while keeping your local file (status becomes Local Only).'
                      : 'Moves the Drive file to Google Drive Trash.'}
                  </div>
                </div>
              </label>
            )}
          </div>

          {submitErr && (
            <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2 text-[11px] text-rose-300">
              {submitErr}
            </div>
          )}
        </div>

        <div className="flex items-center justify-end gap-2 px-4 py-3 border-t" style={{ borderColor: 'var(--border-main)' }}>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="px-3 py-1.5 rounded-lg border hover:opacity-85"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={handleConfirm}
            className="px-3.5 py-1.5 rounded-lg bg-rose-600 text-white font-semibold hover:opacity-90 disabled:opacity-45"
          >
            {busy ? 'Moving to Trash...' : 'Confirm Trash'}
          </button>
        </div>
      </div>
    </div>
  );
}

export interface ConflictModalState {
  sourceAction: 'sync_open' | 'upload_item' | 'upload_folder';
  itemKey?: string;
  sessionDate?: string;
  conflicts: OBSConflictItem[];
}

export function OBSConflictModal({
  modal,
  busy,
  onClose,
  onResolve,
}: {
  modal: ConflictModalState | null;
  busy: boolean;
  onClose: () => void;
  onResolve: (choices: Record<string, OBSConflictResolution>) => Promise<void>;
}) {
  const [choices, setChoices] = useState<Record<string, OBSConflictResolution>>({});

  useEffect(() => {
    if (!modal) return;
    const init: Record<string, OBSConflictResolution> = {};
    modal.conflicts.forEach((c) => {
      init[c.key] = 'keep_both';
    });
    setChoices(init);
  }, [modal]);

  if (!modal) return null;

  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
      <div
        className="w-full max-w-lg rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between px-4 py-3 border-b" style={{ borderColor: 'var(--border-main)' }}>
          <div className="flex items-center gap-2 font-semibold text-sm text-amber-400">
            <AlertTriangle size={15} />
            <span>Drive File Collision Detected</span>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 space-y-3 max-h-96 overflow-y-auto">
          <p className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
            The following file(s) already exist in the destination with different sizes. Choose how to handle each file before proceeding:
          </p>
          {modal.conflicts.map((c) => {
            const val = choices[c.key] || 'keep_both';
            return (
              <div
                key={c.key}
                className="rounded-xl border p-3 space-y-2"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <div className="font-semibold">{c.fileName}</div>
                <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  {c.reason}
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {(
                    [
                      ['replace', 'Replace on Drive', <RefreshCw size={11} key="r" />],
                      ['keep_both', 'Keep Both (_2)', <Copy size={11} key="k" />],
                      ['skip', 'Skip for Now', <X size={11} key="s" />],
                    ] as const
                  ).map(([opt, label, icon]) => (
                    <button
                      key={opt}
                      type="button"
                      onClick={() => setChoices((p) => ({ ...p, [c.key]: opt }))}
                      className="flex items-center gap-1 px-2.5 py-1 rounded-lg border text-[11px] font-medium"
                      style={{
                        borderColor: val === opt ? 'var(--accent)' : 'var(--border-main)',
                        background: val === opt ? 'var(--accent-soft)' : 'transparent',
                        color: val === opt ? 'var(--accent)' : 'var(--text-main)',
                      }}
                    >
                      {icon} {label}
                    </button>
                  ))}
                </div>
              </div>
            );
          })}
        </div>

        <div className="flex items-center justify-end gap-2 px-4 py-3 border-t" style={{ borderColor: 'var(--border-main)' }}>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="px-3 py-1.5 rounded-lg border hover:opacity-85"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => onResolve(choices)}
            className="px-3.5 py-1.5 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-45"
            style={{ background: 'var(--accent)' }}
          >
            {busy ? 'Applying...' : 'Apply & Continue'}
          </button>
        </div>
      </div>
    </div>
  );
}

export interface ConfirmPromptState {
  title: string;
  message: string;
  confirmLabel: string;
  danger?: boolean;
  checkboxLabel?: string;
  checkboxDefault?: boolean;
  onConfirm: (checked: boolean) => Promise<void>;
}

export function OBSConfirmPromptModal({
  prompt,
  busy,
  onClose,
}: {
  prompt: ConfirmPromptState | null;
  busy: boolean;
  onClose: () => void;
}) {
  const [checked, setChecked] = useState(Boolean(prompt?.checkboxDefault));

  useEffect(() => {
    setChecked(Boolean(prompt?.checkboxDefault));
  }, [prompt]);

  if (!prompt) return null;
  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
      <div
        className="w-full max-w-md rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between px-4 py-3 border-b" style={{ borderColor: 'var(--border-main)' }}>
          <div className={`flex items-center gap-2 font-semibold text-sm ${prompt.danger ? 'text-rose-400' : 'text-amber-400'}`}>
            <ArrowDownToLine size={15} />
            <span>{prompt.title}</span>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 space-y-3">
          <div className="text-[11px] leading-relaxed" style={{ color: 'var(--text-muted)' }}>
            {prompt.message}
          </div>
          {prompt.checkboxLabel && (
            <label
              className="flex items-start gap-2 rounded-xl border p-2.5 cursor-pointer text-[11px]"
              style={{
                borderColor: checked ? 'var(--accent)' : 'var(--border-main)',
                background: checked ? 'var(--accent-soft)' : 'var(--bg-app)',
              }}
            >
              <input
                type="checkbox"
                checked={checked}
                onChange={(e) => setChecked(e.target.checked)}
                className="mt-0.5"
              />
              <span>{prompt.checkboxLabel}</span>
            </label>
          )}
        </div>

        <div className="flex items-center justify-end gap-2 px-4 py-3 border-t" style={{ borderColor: 'var(--border-main)' }}>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="px-3 py-1.5 rounded-lg border hover:opacity-85"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => prompt.onConfirm(checked)}
            className="px-3.5 py-1.5 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-45"
            style={{ background: prompt.danger ? '#e11d48' : 'var(--accent)' }}
          >
            {busy ? 'Working...' : prompt.confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}

export interface MigrationModalState {
  newFolderId: string;
  newFolderName: string;
  info: OBSMigrationInfo;
}

export function OBSMigrationModal({
  modal,
  busy,
  onClose,
  onChoose,
}: {
  modal: MigrationModalState | null;
  busy: boolean;
  onClose: () => void;
  onChoose: (migratePins: boolean) => Promise<void>;
}) {
  if (!modal) return null;
  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
      <div
        className="w-full max-w-md rounded-2xl border shadow-2xl overflow-hidden text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center justify-between px-4 py-3 border-b" style={{ borderColor: 'var(--border-main)' }}>
          <div className="flex items-center gap-2 font-semibold text-sm">
            <FolderSync size={15} style={{ color: 'var(--accent)' }} />
            <span>Change Drive Destination Folder</span>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
            <X size={15} />
          </button>
        </div>

        <div className="p-4 space-y-2.5 text-[11px]" style={{ color: 'var(--text-muted)' }}>
          <p>
            Switching Drive destination to <strong className="text-[var(--text-main)]">{modal.newFolderName}</strong>.
          </p>
          <p>
            Your previous Drive folder has{' '}
            <strong className="text-[var(--text-main)]">{modal.info.pinCount} folder pin(s)</strong> (Drive Only / Local Only rules) and{' '}
            <strong className="text-[var(--text-main)]">{modal.info.entryCount} sync record(s)</strong>.
          </p>
          <p>
            Should ShortFlow carry your <strong>Drive Only / Local Only</strong> folder pins over to this new Drive destination, or start fresh? (Live files on the new Drive folder will always be scanned fresh.)
          </p>
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2 px-4 py-3 border-t" style={{ borderColor: 'var(--border-main)' }}>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="px-3 py-1.5 rounded-lg border hover:opacity-85"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => onChoose(false)}
            className="px-3 py-1.5 rounded-lg border hover:opacity-85"
            style={{ borderColor: 'var(--border-main)' }}
          >
            Start Fresh
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => onChoose(true)}
            className="px-3.5 py-1.5 rounded-lg text-white font-semibold hover:opacity-90 disabled:opacity-45"
            style={{ background: 'var(--accent)' }}
          >
            <span className="inline-flex items-center gap-1">
              <HardDrive size={12} /> Migrate Pins & Switch
            </span>
          </button>
        </div>
      </div>
    </div>
  );
}

export function folderPinLabel(pin: OBSFolderPin): string {
  if (pin === 'drive_only') return 'Drive Only';
  if (pin === 'local_only') return 'Local Only';
  return '';
}
