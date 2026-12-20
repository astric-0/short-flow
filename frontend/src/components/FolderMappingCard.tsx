import React, { useState } from 'react';
import { ChevronDown, ChevronRight, Cloud, ExternalLink, FolderOpen, HardDrive, X } from 'lucide-react';
import { DriveFolderBrowser, type DriveBreadcrumb } from './DriveFolderBrowser';
import type { DriveItem } from '../types';

interface FolderMappingCardProps {
  title: string;
  localLabel: string;
  localPlaceholder: string;
  localDir: string;
  driveFolderId: string;
  driveFolderName: string;
  driveConnected: boolean;
  quickPickId?: string;
  quickPickLabel?: string;
  onPickLocalDir: () => Promise<void>;
  onSelectDriveFolder: (folderId: string, folderLabel: string) => Promise<void>;
  onBrowseFolders: (parentId: string) => Promise<DriveItem[]>;
  onCreateFolder: (parentId: string, name: string) => Promise<DriveItem>;
  onOpenLocalPath: (target: string) => Promise<void>;
  onOpenExternalUrl: (url: string) => Promise<void>;
  onJumpToSetup: () => void;
  extraExpandedContent?: React.ReactNode;
}

export function FolderMappingCard({
  title,
  localLabel,
  localPlaceholder,
  localDir,
  driveFolderId,
  driveFolderName,
  driveConnected,
  quickPickId,
  quickPickLabel,
  onPickLocalDir,
  onSelectDriveFolder,
  onBrowseFolders,
  onCreateFolder,
  onOpenLocalPath,
  onOpenExternalUrl,
  onJumpToSetup,
  extraExpandedContent,
}: FolderMappingCardProps) {
  const isMapped = Boolean(localDir && driveFolderId);
  const [openOverride, setOpenOverride] = useState<boolean | null>(null);
  const expanded = openOverride ?? !isMapped;

  const [pickerOpen, setPickerOpen] = useState(false);
  const [breadcrumbs, setBreadcrumbs] = useState<DriveBreadcrumb[]>([{ id: 'root', name: 'My Drive' }]);
  const [pickerErr, setPickerErr] = useState('');

  return (
    <>
      <div
        className="rounded-2xl border overflow-hidden shrink-0 text-xs"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        <div
          role="button"
          tabIndex={0}
          onClick={() => setOpenOverride(!expanded)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              setOpenOverride(!expanded);
            }
          }}
          className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 cursor-pointer select-none hover:opacity-95"
          style={{
            background: 'var(--bg-sidebar)',
            borderBottom: expanded ? '1px solid var(--border-main)' : 'none',
          }}
        >
          <div className="flex items-center gap-2 min-w-0 flex-1 text-[11px]">
            {expanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
            <span className="font-semibold shrink-0">{title}</span>
            {isMapped ? (
              <span className="truncate flex items-center gap-1.5" style={{ color: 'var(--text-muted)' }}>
                <span className="truncate max-w-[220px]" title={localDir}>
                  {localDir}
                </span>
                <span>↔</span>
                <span className="truncate max-w-[220px]" title={driveFolderName || driveFolderId}>
                  {driveFolderName || driveFolderId}
                </span>
              </span>
            ) : (
              <span className="text-amber-400">Setup needed — choose local & Drive folders</span>
            )}
          </div>

          <div
            className="flex items-center gap-1.5 shrink-0 text-[11px]"
            onClick={(e) => e.stopPropagation()}
          >
            {localDir && (
              <button
                type="button"
                onClick={() => onOpenLocalPath(localDir)}
                className="p-1.5 rounded-lg border hover:opacity-85"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                title="Open Local Folder: Open mapped directory in Explorer"
              >
                <FolderOpen size={12} />
              </button>
            )}
            {driveFolderId && (
              <button
                type="button"
                onClick={() =>
                  onOpenExternalUrl(`https://drive.google.com/drive/folders/${driveFolderId}`)
                }
                className="p-1.5 rounded-lg border hover:opacity-85"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                title="Open Drive Folder: Open mapped folder in Google Drive"
              >
                <ExternalLink size={12} />
              </button>
            )}
            <button
              type="button"
              onClick={() => setOpenOverride(!expanded)}
              className="px-2 py-0.5 rounded border hover:opacity-85 text-[10px]"
              style={{
                background: 'var(--bg-app)',
                borderColor: 'var(--border-main)',
                color: 'var(--text-muted)',
              }}
            >
              {expanded ? 'Collapse' : 'Edit Mapping'}
            </button>
          </div>
        </div>

        {expanded && (
          <div className="p-3 space-y-2.5 text-[11px]">
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
              <div className="space-y-1">
                <label className="text-[11px] font-medium block">{localLabel}</label>
                <div className="flex items-center gap-1.5">
                  <input
                    type="text"
                    readOnly
                    value={localDir || ''}
                    placeholder={localPlaceholder}
                    className="flex-1 min-w-0 px-2.5 py-1 rounded-lg border outline-none text-[11px]"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                  <button
                    type="button"
                    onClick={onPickLocalDir}
                    className="px-2.5 py-1 rounded-lg border text-[11px] font-medium hover:opacity-85 shrink-0 cursor-pointer"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    Choose...
                  </button>
                  {localDir && (
                    <button
                      type="button"
                      onClick={() => onOpenLocalPath(localDir)}
                      className="p-1.5 rounded-lg border hover:opacity-85 shrink-0 cursor-pointer"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      title="Open Local Folder"
                    >
                      <FolderOpen size={12} />
                    </button>
                  )}
                </div>
              </div>

              <div className="space-y-1">
                <label className="text-[11px] font-medium block">Destination Google Drive Folder</label>
                <div className="flex items-center gap-1.5">
                  <div
                    className="flex-1 min-w-0 px-2.5 py-1 rounded-lg border flex items-center gap-2 text-[11px] truncate"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  >
                    <Cloud size={12} style={{ color: 'var(--accent)' }} className="shrink-0" />
                    <span className="truncate">
                      {driveFolderName || (driveFolderId ? driveFolderId : 'Select a Google Drive folder...')}
                    </span>
                  </div>
                  {!driveConnected ? (
                    <button
                      type="button"
                      onClick={onJumpToSetup}
                      className="px-2.5 py-1 rounded-lg border text-[11px] font-medium hover:opacity-85 shrink-0 cursor-pointer"
                      style={{ borderColor: 'var(--accent)', color: 'var(--accent)' }}
                    >
                      Connect Drive
                    </button>
                  ) : (
                    <>
                      <button
                        type="button"
                        onClick={() => {
                          setPickerErr('');
                          setPickerOpen(true);
                        }}
                        className="px-2.5 py-1 rounded-lg border text-[11px] font-medium hover:opacity-85 shrink-0 cursor-pointer"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      >
                        Map Drive Folder...
                      </button>
                      {driveFolderId && (
                        <button
                          type="button"
                          onClick={() =>
                            onOpenExternalUrl(`https://drive.google.com/drive/folders/${driveFolderId}`)
                          }
                          className="p-1.5 rounded-lg border hover:opacity-85 shrink-0 cursor-pointer"
                          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                          title="Open Mapped Folder in Google Drive"
                        >
                          <ExternalLink size={12} />
                        </button>
                      )}
                    </>
                  )}
                </div>
              </div>
            </div>

            {extraExpandedContent}
          </div>
        )}
      </div>

      {pickerOpen && (
        <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex items-center justify-center p-4">
          <div
            className="w-full max-w-xl rounded-2xl border shadow-2xl overflow-hidden flex flex-col"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div
              className="flex items-center justify-between px-4 py-3 border-b"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-sm font-semibold">Select Google Drive Destination Folder</span>
              <button
                type="button"
                onClick={() => setPickerOpen(false)}
                className="p-1 rounded hover:opacity-75"
              >
                <X size={15} />
              </button>
            </div>

            <div className="p-4 space-y-3 text-xs">
              {quickPickId && quickPickLabel && (
                <button
                  type="button"
                  onClick={async () => {
                    await onSelectDriveFolder(quickPickId, quickPickLabel);
                    setPickerOpen(false);
                  }}
                  className="w-full flex items-center justify-between px-3 py-2 rounded-xl border hover:opacity-85"
                  style={{
                    background: 'var(--accent-soft)',
                    borderColor: 'var(--accent)',
                    color: 'var(--accent)',
                  }}
                >
                  <span className="font-semibold">Quick Pick: {quickPickLabel}</span>
                  <HardDrive size={13} />
                </button>
              )}

              {pickerErr && (
                <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2 text-[11px] text-rose-300">
                  {pickerErr}
                </div>
              )}

              <DriveFolderBrowser
                breadcrumbs={breadcrumbs}
                onBreadcrumbsChange={setBreadcrumbs}
                onBrowseFolders={onBrowseFolders}
                onCreateFolder={onCreateFolder}
                active={pickerOpen}
                onError={setPickerErr}
              />
            </div>

            <div
              className="flex items-center justify-between px-4 py-3 border-t text-xs"
              style={{ borderColor: 'var(--border-main)' }}
            >
              <span className="text-[11px] truncate" style={{ color: 'var(--text-muted)' }}>
                Target: {breadcrumbs.map((b) => b.name).join(' / ')}
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setPickerOpen(false)}
                  className="px-3 py-1.5 rounded-lg border hover:opacity-85"
                  style={{ borderColor: 'var(--border-main)' }}
                >
                  Cancel
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    const cur = breadcrumbs[breadcrumbs.length - 1];
                    const fullLabel = breadcrumbs.map((b) => b.name).join(' / ');
                    await onSelectDriveFolder(cur.id, fullLabel);
                    setPickerOpen(false);
                  }}
                  className="px-3.5 py-1.5 rounded-lg text-white font-semibold hover:opacity-90"
                  style={{ background: 'var(--accent)' }}
                >
                  Use This Folder
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
