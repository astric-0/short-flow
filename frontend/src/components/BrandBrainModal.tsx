import React, { useEffect, useState } from 'react';
import {
  BookOpen,
  CheckCircle2,
  FolderOpen,
  Plus,
  Save,
  Sparkles,
  Tag,
  Trash2,
  X,
} from 'lucide-react';
import type { BrandBrainState, BrandProfile, StylePreset } from '../types';

interface BrandBrainModalProps {
  open: boolean;
  brandBrain: BrandBrainState;
  extraContextDirs: string[];
  onClose: () => void;
  onSaveProfile: (profile: BrandProfile, rawOverride: string) => Promise<void>;
  onSaveRawMarkdown: (markdown: string) => Promise<void>;
  onSavePresets: (presets: StylePreset[]) => Promise<void>;
  onPickExtraContextDir: () => Promise<void>;
  onRemoveExtraContextDir: (dir: string) => Promise<void>;
  onInstallSkill: () => Promise<void>;
  onOpenSkillDir: () => Promise<void>;
}

const DEFAULT_PROFILE: BrandProfile = {
  nicheAndAudience: '',
  voiceAndTone: 'Crisp, direct, conversational (avoid cheesy clickbait unless backed by the clip).',
  titleTargetChars: 65,
  hookStyles: ['Curiosity Gap', 'Direct Value', 'Contrarian Hook'],
  includeShortsTag: true,
  descriptionTemplate: '',
  bannedPhrases: [],
  winningExamples: [],
  avoidExamples: [],
  analyticsNotes: '',
};

const QUICK_HOOK_SUGGESTIONS = [
  'Curiosity Gap',
  'Direct How-To',
  'Outcome-First',
  'Contrarian Hook',
  'Mistake-to-Fix',
  'Story Open Loop',
  'Sensory / Calm',
];

function splitLines(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function splitComma(text: string): string[] {
  return text
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
}

export function BrandBrainModal({
  open,
  brandBrain,
  extraContextDirs,
  onClose,
  onSaveProfile,
  onSaveRawMarkdown,
  onSavePresets,
  onPickExtraContextDir,
  onRemoveExtraContextDir,
  onInstallSkill,
  onOpenSkillDir,
}: BrandBrainModalProps) {
  const [tab, setTab] = useState<'dna' | 'presets' | 'learnings'>('dna');
  const [profile, setProfile] = useState<BrandProfile>(brandBrain?.profile ?? DEFAULT_PROFILE);
  const [hooksText, setHooksText] = useState('');
  const [bannedText, setBannedText] = useState('');
  const [winningText, setWinningText] = useState('');
  const [avoidText, setAvoidText] = useState('');
  const [rawMD, setRawMD] = useState(brandBrain?.rawMarkdown ?? '');

  const [presets, setPresets] = useState<StylePreset[]>(brandBrain?.presets ?? []);
  const [selectedPresetId, setSelectedPresetId] = useState('default');

  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    const p = brandBrain?.profile ?? DEFAULT_PROFILE;
    setProfile(p);
    setHooksText((p.hookStyles ?? []).join(', '));
    setBannedText((p.bannedPhrases ?? []).join(', '));
    setWinningText((p.winningExamples ?? []).join('\n'));
    setAvoidText((p.avoidExamples ?? []).join('\n'));
    setRawMD(brandBrain?.rawMarkdown ?? '');
    const list = brandBrain?.presets ?? [];
    setPresets(list);
    if (list.length > 0 && !list.some((x) => x.id === selectedPresetId)) {
      setSelectedPresetId(list[0].id);
    }
  }, [brandBrain, open]);

  if (!open) return null;

  const activePreset = presets.find((p) => p.id === selectedPresetId) ?? presets[0];

  const handleSaveDNA = async () => {
    setSaving(true);
    setNotice('');
    setError('');
    try {
      const payload: BrandProfile = {
        ...profile,
        hookStyles: splitComma(hooksText),
        bannedPhrases: splitComma(bannedText),
        winningExamples: splitLines(winningText),
        avoidExamples: splitLines(avoidText),
      };
      await onSaveProfile(payload, '');
      setNotice('Saved Channel Brand Brain & compiled channel-profile.md.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setSaving(false);
    }
  };

  const handleSavePresets = async () => {
    setSaving(true);
    setNotice('');
    setError('');
    try {
      await onSavePresets(presets);
      setNotice('Saved formatting presets cleanly.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setSaving(false);
    }
  };

  const handleSaveRaw = async () => {
    setSaving(true);
    setNotice('');
    setError('');
    try {
      await onSaveRawMarkdown(rawMD);
      setNotice('Saved raw channel-profile.md.');
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setSaving(false);
    }
  };

  const updateActivePreset = (patch: Partial<StylePreset>) => {
    if (!activePreset) return;
    setPresets((prev) =>
      prev.map((p) => (p.id === activePreset.id ? { ...p, ...patch } : p))
    );
  };

  const addNewPreset = () => {
    const idx = presets.length + 1;
    const next: StylePreset = {
      id: `custom-${Date.now().toString().slice(-4)}`,
      name: `Custom Format ${idx}`,
      description: 'Reusable Shorts format instructions',
      hookStyles: ['Curiosity Gap', 'Direct Value'],
      instructions: '',
    };
    setPresets((prev) => [...prev, next]);
    setSelectedPresetId(next.id);
  };

  const recentLearnings = [...(brandBrain?.learnings ?? [])].reverse();

  return (
    <div className="fixed inset-0 z-50 bg-black/65 backdrop-blur-xs flex items-center justify-center p-4">
      <div
        className="w-full max-w-4xl max-h-[88vh] rounded-2xl border shadow-2xl flex flex-col overflow-hidden"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
      >
        {/* Header */}
        <div
          className="flex items-center justify-between px-4 py-3 border-b"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <div className="flex items-center gap-2">
            <Sparkles size={15} style={{ color: 'var(--accent)' }} />
            <div>
              <div className="text-sm font-semibold">Brand Brain &amp; AI Context</div>
              <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                Steer titles, hooks, descriptions &amp; tone cleanly without repetitive chatting
              </div>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onOpenSkillDir}
              className="flex items-center gap-1 px-2.5 py-1 rounded-lg border text-[11px] hover:opacity-85"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
            >
              <FolderOpen size={11} /> Skill Folder
            </button>
            <button type="button" onClick={onClose} className="p-1 rounded hover:opacity-75">
              <X size={15} />
            </button>
          </div>
        </div>

        {/* Navigation Tabs */}
        <div
          className="flex items-center gap-1 px-4 py-2 border-b text-xs"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
        >
          {(
            [
              ['dna', 'Channel DNA & Context'],
              ['presets', `Format Presets (${presets.length})`],
              ['learnings', `Learnings (${brandBrain?.learnings?.length ?? 0}) & Raw MD`],
            ] as const
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              onClick={() => {
                setTab(id);
                setNotice('');
                setError('');
              }}
              className="px-3 py-1.5 rounded-lg border font-medium transition-colors"
              style={{
                background: tab === id ? 'var(--bg-card)' : 'transparent',
                borderColor: tab === id ? 'var(--border-main)' : 'transparent',
                color: tab === id ? 'var(--text-main)' : 'var(--text-muted)',
              }}
            >
              {label}
            </button>
          ))}
        </div>

        {/* Body */}
        <div className="flex-1 overflow-y-auto p-4 text-xs space-y-4">
          {error && (
            <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-[11px] text-rose-300">
              {error}
            </div>
          )}
          {notice && (
            <div className="flex items-center gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-2.5 text-[11px] text-emerald-300">
              <CheckCircle2 size={13} /> <span>{notice}</span>
            </div>
          )}

          {tab === 'dna' && (
            <div className="space-y-4">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block font-medium mb-1">Niche &amp; Target Viewer</label>
                  <textarea
                    rows={2}
                    value={profile.nicheAndAudience}
                    onChange={(e) => setProfile({ ...profile, nicheAndAudience: e.target.value })}
                    placeholder="e.g., Indie SaaS founders & Go engineers building desktop tools"
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>
                <div>
                  <label className="block font-medium mb-1">Voice &amp; Tone Rules</label>
                  <textarea
                    rows={2}
                    value={profile.voiceAndTone}
                    onChange={(e) => setProfile({ ...profile, voiceAndTone: e.target.value })}
                    placeholder="e.g., Calm senior engineer, zero hype, practical takeaways"
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 items-end">
                <div>
                  <label className="block font-medium mb-1">
                    Title Target Length ({profile.titleTargetChars} chars)
                  </label>
                  <input
                    type="number"
                    min={30}
                    max={100}
                    value={profile.titleTargetChars}
                    onChange={(e) =>
                      setProfile({ ...profile, titleTargetChars: Number(e.target.value) || 65 })
                    }
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>

                <div>
                  <label className="block font-medium mb-1">Preferred 3-Title Hook Angles</label>
                  <input
                    type="text"
                    value={hooksText}
                    onChange={(e) => setHooksText(e.target.value)}
                    placeholder="Curiosity Gap, Direct Value, Contrarian"
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>

                <label className="flex items-center gap-2 py-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={profile.includeShortsTag}
                    onChange={(e) => setProfile({ ...profile, includeShortsTag: e.target.checked })}
                  />
                  <span>Include <code>#Shorts</code> in descriptions</span>
                </label>
              </div>

              <div className="flex flex-wrap gap-1.5">
                {QUICK_HOOK_SUGGESTIONS.map((s) => (
                  <button
                    key={s}
                    type="button"
                    onClick={() => {
                      const cur = splitComma(hooksText);
                      if (!cur.some((x) => x.toLowerCase() === s.toLowerCase())) {
                        setHooksText([...cur, s].join(', '));
                      }
                    }}
                    className="px-2 py-0.5 rounded-full border text-[10px] hover:opacity-85"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    + {s}
                  </button>
                ))}
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block font-medium mb-1">
                    Winning Reference Titles (one per line)
                  </label>
                  <textarea
                    rows={4}
                    value={winningText}
                    onChange={(e) => setWinningText(e.target.value)}
                    placeholder={"Paste 3-5 of your best-performing Shorts titles here.\nExample: Why Go beats Electron on RAM"}
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>

                <div>
                  <label className="block font-medium mb-1">
                    Titles / Framing to Avoid (one per line)
                  </label>
                  <textarea
                    rows={4}
                    value={avoidText}
                    onChange={(e) => setAvoidText(e.target.value)}
                    placeholder={"Paste cheesy or off-brand examples agy should never imitate."}
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block font-medium mb-1">
                    Description Boilerplate / Standard CTA
                  </label>
                  <textarea
                    rows={3}
                    value={profile.descriptionTemplate}
                    onChange={(e) => setProfile({ ...profile, descriptionTemplate: e.target.value })}
                    placeholder="Fixed newsletter link, affiliate disclaimer, or closing CTA line."
                    className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                  />
                </div>

                <div className="space-y-3">
                  <div>
                    <label className="block font-medium mb-1">Banned Words &amp; Clichés (comma-separated)</label>
                    <input
                      type="text"
                      value={bannedText}
                      onChange={(e) => setBannedText(e.target.value)}
                      placeholder="INSANE, You won't believe, Mind-blowing"
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </div>
                  <div>
                    <label className="block font-medium mb-1">YouTube Analytics / Retention Notes</label>
                    <input
                      type="text"
                      value={profile.analyticsNotes}
                      onChange={(e) => setProfile({ ...profile, analyticsNotes: e.target.value })}
                      placeholder="e.g., Titles under 55 chars have highest Viewed % on this channel"
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                    />
                  </div>
                </div>
              </div>

              {/* Extra Reference Folders (--add-dir) */}
              <div
                className="rounded-xl border p-3 space-y-2"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <div className="flex items-center justify-between">
                  <div>
                    <div className="font-medium">Extra Local Context Folders (passed via <code>--add-dir</code>)</div>
                    <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      Give <code>agy</code> read access to scripts, sponsor docs, or analytics exports folders.
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={onPickExtraContextDir}
                    className="flex items-center gap-1 px-2.5 py-1 rounded-lg border hover:opacity-85"
                    style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  >
                    <Plus size={12} /> Add Folder
                  </button>
                </div>

                {extraContextDirs.length > 0 && (
                  <div className="space-y-1">
                    {extraContextDirs.map((dir) => (
                      <div
                        key={dir}
                        className="flex items-center justify-between gap-2 px-2.5 py-1 rounded border font-mono text-[11px]"
                        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                      >
                        <span className="truncate">{dir}</span>
                        <button
                          type="button"
                          onClick={() => onRemoveExtraContextDir(dir)}
                          className="text-rose-400 hover:opacity-80 shrink-0"
                          title="Detach folder from ShortFlow AI context"
                        >
                          <Trash2 size={12} />
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          )}

          {tab === 'presets' && (
            <div className="grid grid-cols-1 md:grid-cols-3 gap-3 min-h-[320px]">
              <div
                className="rounded-xl border p-2.5 space-y-1.5"
                style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
              >
                <div className="flex items-center justify-between pb-1">
                  <span className="font-semibold text-[11px]">Saved Presets</span>
                  <button
                    type="button"
                    onClick={addNewPreset}
                    className="flex items-center gap-1 px-2 py-0.5 rounded border text-[10px] hover:opacity-85"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                  >
                    <Plus size={10} /> New
                  </button>
                </div>

                {presets.map((p) => (
                  <button
                    key={p.id}
                    type="button"
                    onClick={() => setSelectedPresetId(p.id)}
                    className="w-full text-left px-2.5 py-2 rounded-lg border transition-colors"
                    style={{
                      background: p.id === activePreset?.id ? 'var(--accent-soft)' : 'var(--bg-card)',
                      borderColor: p.id === activePreset?.id ? 'var(--accent)' : 'var(--border-main)',
                    }}
                  >
                    <div className="font-semibold truncate">{p.name}</div>
                    <div className="text-[10px] truncate" style={{ color: 'var(--text-muted)' }}>
                      {p.description || p.id}
                    </div>
                  </button>
                ))}
              </div>

              {activePreset && (
                <div
                  className="md:col-span-2 rounded-xl border p-3.5 space-y-3"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold text-xs">
                      Editing: <code>{activePreset.id}</code>
                    </span>
                    {activePreset.id !== 'default' && presets.length > 1 && (
                      <button
                        type="button"
                        onClick={() => {
                          const next = presets.filter((p) => p.id !== activePreset.id);
                          setPresets(next);
                          if (next[0]) setSelectedPresetId(next[0].id);
                        }}
                        className="flex items-center gap-1 px-2 py-1 rounded border text-[11px] text-rose-400 hover:opacity-85"
                        style={{ borderColor: 'var(--border-main)' }}
                      >
                        <Trash2 size={11} /> Remove
                      </button>
                    )}
                  </div>

                  <div>
                    <label className="block font-medium mb-1">Preset Name</label>
                    <input
                      type="text"
                      value={activePreset.name}
                      onChange={(e) => updateActivePreset({ name: e.target.value })}
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    />
                  </div>

                  <div>
                    <label className="block font-medium mb-1">Short Description</label>
                    <input
                      type="text"
                      value={activePreset.description}
                      onChange={(e) => updateActivePreset({ description: e.target.value })}
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    />
                  </div>

                  <div>
                    <label className="block font-medium mb-1">Preferred Hook Angles (comma-separated)</label>
                    <input
                      type="text"
                      value={(activePreset.hookStyles ?? []).join(', ')}
                      onChange={(e) =>
                        updateActivePreset({ hookStyles: splitComma(e.target.value) })
                      }
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    />
                  </div>

                  <div>
                    <label className="block font-medium mb-1">AI Packaging Instructions for This Format</label>
                    <textarea
                      rows={5}
                      value={activePreset.instructions}
                      onChange={(e) => updateActivePreset({ instructions: e.target.value })}
                      className="w-full px-2.5 py-1.5 rounded-lg border outline-none"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    />
                  </div>
                </div>
              )}
            </div>
          )}

          {tab === 'learnings' && (
            <div className="space-y-4">
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className="font-semibold flex items-center gap-1.5">
                    <BookOpen size={13} style={{ color: 'var(--accent)' }} />
                    Recent Client Learnings (<code>learnings.jsonl</code>)
                  </span>
                  <button
                    type="button"
                    onClick={onInstallSkill}
                    className="flex items-center gap-1 px-2.5 py-1 rounded-lg border hover:opacity-85"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    <Sparkles size={11} style={{ color: 'var(--accent)' }} />
                    {brandBrain?.skill?.agentSkillInstalled ? 'Refresh Core SKILL.md' : 'Install Core SKILL.md'}
                  </button>
                </div>

                {recentLearnings.length === 0 ? (
                  <div
                    className="rounded-xl border p-3 text-[11px]"
                    style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                  >
                    No learnings recorded yet. Picking title options, tagging reasons, editing metadata, or marking Shorts Ready/Uploaded automatically logs entries here.
                  </div>
                ) : (
                  <div className="space-y-1.5 max-h-48 overflow-y-auto pr-1">
                    {recentLearnings.map((l, idx) => (
                      <div
                        key={idx}
                        className="rounded-xl border p-2.5 space-y-1"
                        style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <div className="flex items-center gap-1.5 font-semibold">
                            <span className="px-1.5 py-0.5 rounded bg-violet-500/15 text-violet-300 text-[10px]">
                              {l.action}
                            </span>
                            <span>{l.shortId}</span>
                            {l.presetId && (
                              <span className="text-[10px] font-normal" style={{ color: 'var(--text-muted)' }}>
                                · {l.presetId}
                              </span>
                            )}
                          </div>
                          <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                            {l.timestamp ? new Date(l.timestamp).toLocaleString() : ''}
                          </span>
                        </div>
                        <div className="text-[11px] font-medium">{l.finalTitle}</div>
                        {(l.reasonTags?.length || l.regenerationFeedback?.length) ? (
                          <div className="flex flex-wrap gap-1 pt-0.5">
                            {(l.reasonTags ?? []).map((rt) => (
                              <span
                                key={rt}
                                className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[10px] bg-emerald-500/15 text-emerald-300"
                              >
                                <Tag size={9} /> {rt}
                              </span>
                            ))}
                            {(l.regenerationFeedback ?? []).map((rf, rIdx) => (
                              <span
                                key={rIdx}
                                className="px-1.5 py-0.5 rounded-full text-[10px] bg-amber-500/15 text-amber-300"
                              >
                                {rf}
                              </span>
                            ))}
                          </div>
                        ) : null}
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="space-y-1.5">
                <label className="block font-medium">
                  Raw <code>channel-profile.md</code> (Compiled on Channel DNA save, or edit directly)
                </label>
                <textarea
                  rows={8}
                  value={rawMD}
                  onChange={(e) => setRawMD(e.target.value)}
                  className="w-full p-2.5 rounded-lg border font-mono text-[11px] outline-none"
                  style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
                />
              </div>
            </div>
          )}
        </div>

        {/* Footer */}
        <div
          className="flex items-center justify-between px-4 py-3 border-t text-xs"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
            {brandBrain?.skill?.learningsCount ?? 0} logged learnings · preserved across app updates
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onClose}
              className="px-3 py-1.5 rounded-lg border hover:opacity-85"
              style={{ borderColor: 'var(--border-main)' }}
            >
              Close
            </button>
            {tab === 'dna' && (
              <button
                type="button"
                disabled={saving}
                onClick={handleSaveDNA}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-white font-medium hover:opacity-90 disabled:opacity-50"
                style={{ background: 'var(--accent)' }}
              >
                <Save size={13} /> Save Channel DNA
              </button>
            )}
            {tab === 'presets' && (
              <button
                type="button"
                disabled={saving}
                onClick={handleSavePresets}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-white font-medium hover:opacity-90 disabled:opacity-50"
                style={{ background: 'var(--accent)' }}
              >
                <Save size={13} /> Save Presets
              </button>
            )}
            {tab === 'learnings' && (
              <button
                type="button"
                disabled={saving}
                onClick={handleSaveRaw}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-white font-medium hover:opacity-90 disabled:opacity-50"
                style={{ background: 'var(--accent)' }}
              >
                <Save size={13} /> Save Raw Markdown
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
