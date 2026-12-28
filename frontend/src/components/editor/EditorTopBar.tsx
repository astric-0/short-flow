import { useState } from 'react';
import { Layers, X } from 'lucide-react';
import type { EditorProject, EditorStyleProfile } from '../../types';
import { ASPECT_PRESETS, AspectRatioIcon, BORROW_SLOTS } from './helpers';

export interface AspectRatioModalProps {
  open: boolean;
  onClose: () => void;
  activeProject: EditorProject | null;
  activeRatio: { w: number; h: number; label: string };
  saveProject: (next: EditorProject, msg?: string) => Promise<void>;
}

export function AspectRatioModal({
  open,
  onClose,
  activeProject,
  activeRatio,
  saveProject,
}: AspectRatioModalProps) {
  const [customW, setCustomW] = useState('4');
  const [customH, setCustomH] = useState('5');

  if (!open || !activeProject) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
      onClick={onClose}
    >
      <div
        className="w-72 rounded-xl border p-3 shadow-2xl space-y-2.5"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between">
          <span className="text-xs font-semibold">Aspect Ratio</span>
          <button type="button" onClick={onClose} className="p-0.5 hover:opacity-75">
            <X size={13} />
          </button>
        </div>
        <div className="grid grid-cols-3 gap-1.5">
          {ASPECT_PRESETS.map((pr) => {
            const active = activeRatio.label === pr.id;
            return (
              <button
                key={pr.id}
                type="button"
                onClick={() => {
                  void saveProject({ ...activeProject, format: pr.id }, `Aspect ratio set to ${pr.id}`);
                  onClose();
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
            value={customW}
            onChange={(e) => setCustomW(e.target.value)}
            className="w-12 px-1.5 py-0.5 rounded border text-[11px] outline-none"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          />
          <span className="text-[10px]">:</span>
          <input
            type="number"
            min={1}
            value={customH}
            onChange={(e) => setCustomH(e.target.value)}
            className="w-12 px-1.5 py-0.5 rounded border text-[11px] outline-none"
            style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
          />
          <button
            type="button"
            onClick={() => {
              const w = Number(customW);
              const h = Number(customH);
              if (w > 0 && h > 0) {
                const fmt = `${customW.trim()}:${customH.trim()}`;
                void saveProject({ ...activeProject, format: fmt }, `Aspect ratio set to ${fmt}`);
                onClose();
              }
            }}
            className="ml-auto px-2 py-0.5 rounded text-[10px] font-semibold"
            style={{ background: 'var(--accent)', color: '#111' }}
          >
            Set
          </button>
        </div>
      </div>
    </div>
  );
}

export interface StyleMixModalProps {
  open: boolean;
  onClose: () => void;
  activeProject: EditorProject | null;
  styles: EditorStyleProfile[];
  referenceStyles: EditorStyleProfile[];
  saveProject: (next: EditorProject, msg?: string) => Promise<void>;
  toggleBorrowSlot: (ref: EditorStyleProfile, slotId: string) => Promise<void>;
}

export function StyleMixModal({
  open,
  onClose,
  activeProject,
  styles,
  referenceStyles,
  saveProject,
  toggleBorrowSlot,
}: StyleMixModalProps) {
  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
      onClick={onClose}
    >
      <div
        className="w-80 rounded-xl border p-3 shadow-2xl space-y-2.5"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between">
          <span className="text-xs font-semibold flex items-center gap-1.5">
            <Layers size={12} style={{ color: 'var(--accent)' }} />
            Style Mix & Channel DNA
          </span>
          <button type="button" onClick={onClose} className="p-0.5 hover:opacity-75">
            <X size={13} />
          </button>
        </div>
        <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
          Base DNA is always kept. Reference creators are read-only overlays for borrowed slots only.
        </div>
        <select
          value={activeProject?.styleMix?.base || 'channel-dna'}
          onChange={(e) => {
            if (activeProject) {
              void saveProject({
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
              const imp = activeProject?.styleMix?.imports?.find((i) => i.profileId === ref.id);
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
                          onClick={() => void toggleBorrowSlot(ref, slot.id)}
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
    </div>
  );
}
