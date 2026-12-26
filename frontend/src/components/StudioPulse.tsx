import { useState } from 'react';
import {
  Activity,
  ChevronDown,
  ChevronRight,
  History,
  KeyRound,
  RotateCcw,
  ShieldCheck,
  Square,
  X,
} from 'lucide-react';
import type {
  StudioCheckpoint,
  StudioPermissionRequest,
  StudioPhaseNode,
  StudioPulseState,
  StudioSessionStatus,
} from '../types';

interface StudioPulseProps {
  status: StudioSessionStatus | string;
  pulse: StudioPulseState;
  phases?: StudioPhaseNode[];
  checkpoints?: StudioCheckpoint[];
  allowedPermissions?: string[];
  globalPermissions?: string[];
  pendingPermissions?: StudioPermissionRequest[];
  onStopRun: () => Promise<void>;
  onJumpCheckpoint: (checkpointId: string) => Promise<void>;
  onRespondPermission: (
    rule: string,
    decision: 'session' | 'always' | 'deny',
    retryLastTurn: boolean
  ) => Promise<void>;
  onRevokeGlobalPermission: (rule: string) => Promise<void>;
}

export function StudioPulse({
  status,
  pulse,
  phases = [],
  checkpoints = [],
  allowedPermissions = [],
  globalPermissions = [],
  pendingPermissions = [],
  onStopRun,
  onJumpCheckpoint,
  onRespondPermission,
  onRevokeGlobalPermission,
}: StudioPulseProps) {
  const [tab, setTab] = useState<'pulse' | 'steps'>('pulse');
  const [logOpen, setLogOpen] = useState(false);
  const [rulesOpen, setRulesOpen] = useState(false);
  const [collapsedPhaseSteps, setCollapsedPhaseSteps] = useState<Record<string, boolean>>({});
  const [stopping, setStopping] = useState(false);
  const [permBusy, setPermBusy] = useState('');

  const isRunning = status === 'running';
  const events = pulse?.recentEvents ?? [];
  const activePendingPerms = pendingPermissions.filter((p) => p.status === 'pending');

  const dotCls = isRunning
    ? 'bg-amber-400 animate-pulse'
    : activePendingPerms.length > 0
      ? 'bg-amber-400'
      : status === 'error'
        ? 'bg-rose-400'
        : status === 'completed'
          ? 'bg-emerald-400'
          : 'bg-sky-400';

  const resolvePhaseTitle = (cp: StudioCheckpoint): string => {
    const pid = cp.phaseId;
    if (!pid) return 'Session';
    const fromSnap = cp.phasesSnapshot?.find((p) => p.id === pid)?.title;
    if (fromSnap) return fromSnap;
    return phases.find((p) => p.id === pid)?.title || pid;
  };

  return (
    <div className="h-full flex flex-col min-h-0" style={{ background: 'var(--bg-sidebar)' }}>
      {/* Header + Pulse / Steps Tabs */}
      <div
        className="px-2 py-1 border-b flex items-center justify-between gap-1 shrink-0"
        style={{ borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={() => setTab('pulse')}
            className={`inline-flex items-center gap-1 px-2 py-1 rounded-md text-[10px] font-semibold border cursor-pointer ${
              tab === 'pulse' ? 'border-sky-400/50 bg-sky-500/10 text-sky-200' : 'opacity-70 hover:opacity-100'
            }`}
            style={tab !== 'pulse' ? { borderColor: 'transparent' } : undefined}
            title="Agent Pulse: Live summary of understanding, doing, next, and MCP permissions"
          >
            <span className={`w-1.5 h-1.5 rounded-full shrink-0 ${dotCls}`} />
            <Activity size={11} />
            Pulse
            {activePendingPerms.length > 0 && (
              <span className="px-1 rounded-full bg-amber-500/25 text-amber-300 text-[9px]">
                {activePendingPerms.length}
              </span>
            )}
          </button>

          <button
            type="button"
            onClick={() => setTab('steps')}
            className={`inline-flex items-center gap-1 px-2 py-1 rounded-md text-[10px] font-semibold border cursor-pointer ${
              tab === 'steps' ? 'border-sky-400/50 bg-sky-500/10 text-sky-200' : 'opacity-70 hover:opacity-100'
            }`}
            style={tab !== 'steps' ? { borderColor: 'transparent' } : undefined}
            title="Steps Timeline: Review steps by phase and jump back cleanly"
          >
            <History size={11} />
            Steps ({checkpoints.length})
          </button>
        </div>

        <div className="flex items-center gap-1 shrink-0">
          {tab === 'pulse' && (allowedPermissions.length > 0 || globalPermissions.length > 0) && (
            <button
              type="button"
              onClick={() => setRulesOpen((o) => !o)}
              className="p-1 rounded border hover:opacity-85 cursor-pointer"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              title={`Allowed Rules (${allowedPermissions.length + globalPermissions.length}): View or revoke MCP/tool permissions`}
            >
              <ShieldCheck size={11} className="text-emerald-400" />
            </button>
          )}
          {tab === 'pulse' && events.length > 0 && (
            <button
              type="button"
              onClick={() => setLogOpen((o) => !o)}
              className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 cursor-pointer"
              style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              title="Toggle Live Trace: Show concise recent tool activity"
            >
              {logOpen ? <ChevronDown size={9} /> : <ChevronRight size={9} />}
              {events.length}
            </button>
          )}
          {isRunning && (
            <button
              type="button"
              disabled={stopping}
              onClick={async () => {
                setStopping(true);
                try {
                  await onStopRun();
                } finally {
                  setStopping(false);
                }
              }}
              className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md border border-rose-500/40 bg-rose-500/15 text-rose-300 text-[10px] font-medium hover:bg-rose-500/25 disabled:opacity-45 cursor-pointer"
              title="Stop Agent: Immediately abort the running turn"
            >
              <Square size={9} /> Stop
            </button>
          )}
        </div>
      </div>

      {/* Body */}
      <div className="flex-1 min-h-0 overflow-y-auto px-2 py-1.5 space-y-1 text-[10px]">
        {tab === 'pulse' ? (
          <>
            {/* Pending Permission Cards */}
            {activePendingPerms.map((p) => (
              <div
                key={p.rule}
                className="rounded-xl border border-amber-500/45 bg-amber-500/10 p-2 space-y-1.5"
              >
                <div className="flex items-center gap-1.5 font-semibold text-amber-200">
                  <KeyRound size={11} className="shrink-0" />
                  <span>Permission Required</span>
                </div>
                <div className="font-mono text-[9px] px-1.5 py-0.5 rounded bg-black/30 text-amber-100 break-all">
                  {p.rule}
                  {p.mcpToolName ? ` (${p.mcpToolName})` : ''}
                </div>
                <p className="text-[10px] leading-snug text-amber-100/85">{p.reason}</p>
                <div className="flex flex-wrap gap-1 pt-0.5">
                  <button
                    type="button"
                    disabled={permBusy === p.rule || isRunning}
                    onClick={async () => {
                      setPermBusy(p.rule);
                      try {
                        await onRespondPermission(p.rule, 'session', true);
                      } finally {
                        setPermBusy('');
                      }
                    }}
                    className="px-2 py-0.5 rounded border border-emerald-500/40 bg-emerald-500/15 text-emerald-200 text-[9px] font-medium hover:opacity-85 disabled:opacity-45 cursor-pointer"
                    title="Allow for This Session: Approve via --settings for this session and retry"
                  >
                    Allow Session
                  </button>
                  <button
                    type="button"
                    disabled={permBusy === p.rule || isRunning}
                    onClick={async () => {
                      setPermBusy(p.rule);
                      try {
                        await onRespondPermission(p.rule, 'always', true);
                      } finally {
                        setPermBusy('');
                      }
                    }}
                    className="px-2 py-0.5 rounded border border-sky-500/40 bg-sky-500/15 text-sky-200 text-[9px] font-medium hover:opacity-85 disabled:opacity-45 cursor-pointer"
                    title="Allow Always: Save rule to Studio permissions and retry"
                  >
                    Allow Always
                  </button>
                  <button
                    type="button"
                    disabled={permBusy === p.rule}
                    onClick={async () => {
                      setPermBusy(p.rule);
                      try {
                        await onRespondPermission(p.rule, 'deny', false);
                      } finally {
                        setPermBusy('');
                      }
                    }}
                    className="px-2 py-0.5 rounded border border-rose-500/35 text-rose-300 text-[9px] hover:bg-rose-500/15 disabled:opacity-45 cursor-pointer"
                  >
                    Deny
                  </button>
                </div>
              </div>
            ))}

            {/* Active Rules List */}
            {rulesOpen && (allowedPermissions.length > 0 || globalPermissions.length > 0) && (
              <div
                className="rounded-lg border p-2 space-y-1 text-[9px]"
                style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
              >
                <div className="font-semibold opacity-75">Approved Rules (--settings)</div>
                {globalPermissions.map((r) => (
                  <div key={`g-${r}`} className="flex items-center justify-between gap-1 font-mono">
                    <span className="truncate text-sky-300">{r} (always)</span>
                    <button
                      type="button"
                      onClick={() => onRevokeGlobalPermission(r)}
                      className="p-0.5 rounded hover:text-rose-300 cursor-pointer"
                      title="Revoke global rule"
                    >
                      <X size={10} />
                    </button>
                  </div>
                ))}
                {allowedPermissions.map((r) => (
                  <div key={`s-${r}`} className="font-mono text-emerald-300 truncate">
                    {r} (session)
                  </div>
                ))}
              </div>
            )}

            <div className="space-y-0.5 leading-snug">
              <div className="truncate" title={pulse?.understanding || 'Ready.'}>
                <span className="text-[8px] uppercase tracking-wider font-semibold opacity-55 mr-1">
                  Understands:
                </span>
                <span>{pulse?.understanding || 'Ready.'}</span>
              </div>
              <div className="truncate" title={pulse?.doing || 'Idle'}>
                <span className="text-[8px] uppercase tracking-wider font-semibold opacity-55 mr-1">
                  Doing:
                </span>
                <span
                  className="font-medium"
                  style={{ color: isRunning ? 'var(--accent)' : 'var(--text-main)' }}
                >
                  {pulse?.doing || 'Idle'}
                </span>
              </div>
              {pulse?.next && (
                <div className="truncate" title={pulse.next}>
                  <span className="text-[8px] uppercase tracking-wider font-semibold opacity-55 mr-1">
                    Next:
                  </span>
                  <span className="opacity-85">{pulse.next}</span>
                </div>
              )}
            </div>

            {logOpen && events.length > 0 && (
              <div
                className="pt-2 border-t space-y-1 font-mono text-[9px]"
                style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              >
                {events
                  .slice()
                  .reverse()
                  .map((ev, i) => (
                    <div key={i} className="flex items-start justify-between gap-1.5">
                      <span className="break-words">{ev.detail}</span>
                      <span className="shrink-0 opacity-65">
                        {ev.timestamp
                          ? new Date(ev.timestamp).toLocaleTimeString([], {
                              hour: '2-digit',
                              minute: '2-digit',
                              second: '2-digit',
                            })
                          : ''}
                      </span>
                    </div>
                  ))}
              </div>
            )}
          </>
        ) : checkpoints.length === 0 ? (
          <div className="p-3 text-center opacity-70">
            Completed steps will appear here with their phase and jump-back controls.
          </div>
        ) : (
          <div className="space-y-2">
            {(() => {
              const groups: { phaseId: string; phaseTitle: string; items: StudioCheckpoint[] }[] = [];
              const byId = new Map<string, number>();
              for (const cp of checkpoints) {
                const pid = cp.phaseId || 'session';
                const pTitle = resolvePhaseTitle(cp);
                const existingIdx = byId.get(pid);
                if (existingIdx !== undefined) {
                  groups[existingIdx].items.push(cp);
                } else {
                  byId.set(pid, groups.length);
                  groups.push({ phaseId: pid, phaseTitle: pTitle, items: [cp] });
                }
              }
              return groups.map((grp) => {
                const isCollapsed = Boolean(collapsedPhaseSteps[grp.phaseId]);
                return (
                  <div
                    key={grp.phaseId}
                    className="rounded-xl border overflow-hidden"
                    style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
                  >
                    <button
                      type="button"
                      onClick={() =>
                        setCollapsedPhaseSteps((prev) => ({
                          ...prev,
                          [grp.phaseId]: !prev[grp.phaseId],
                        }))
                      }
                      className="w-full px-2.5 py-1.5 flex items-center justify-between gap-2 text-left hover:bg-white/[0.04] cursor-pointer"
                      style={{ background: 'var(--bg-card)' }}
                      title={`${grp.phaseTitle}: Click to expand/collapse steps in this phase`}
                    >
                      <span className="flex items-center gap-1.5 min-w-0 font-semibold text-[10px]">
                        {isCollapsed ? <ChevronRight size={11} /> : <ChevronDown size={11} />}
                        <span className="truncate">{grp.phaseTitle}</span>
                      </span>
                      <span className="text-[9px] px-1.5 py-0.5 rounded-full bg-sky-500/15 text-sky-300 shrink-0">
                        {grp.items.length}
                      </span>
                    </button>

                    {!isCollapsed && (
                      <div className="divide-y border-t" style={{ borderColor: 'var(--border-main)' }}>
                        {grp.items
                          .slice()
                          .reverse()
                          .map((cp) => (
                            <div key={cp.id} className="p-2 space-y-1">
                              <div className="flex items-center justify-between gap-1.5">
                                <span className="font-semibold text-[10px]">Step {cp.index}</span>
                                <button
                                  type="button"
                                  disabled={isRunning}
                                  onClick={() => onJumpCheckpoint(cp.id)}
                                  className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[9px] hover:border-sky-400/50 disabled:opacity-45 cursor-pointer shrink-0"
                                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
                                  title={`Jump Back to Step ${cp.index}: Restore state to this turn and fork cleanly`}
                                >
                                  <RotateCcw size={9} /> Jump
                                </button>
                              </div>
                              {cp.turnSummary && (
                                <p className="text-[10px] leading-snug line-clamp-2 opacity-90">
                                  {cp.turnSummary}
                                </p>
                              )}
                              {(cp.userWriteIn || (cp.submittedAnswers && cp.submittedAnswers.length > 0)) && (
                                <div
                                  className="text-[9px] truncate font-mono pt-0.5"
                                  style={{ color: 'var(--text-muted)' }}
                                >
                                  Input: {cp.userWriteIn || `${cp.submittedAnswers?.length} answer(s)`}
                                </div>
                              )}
                            </div>
                          ))}
                      </div>
                    )}
                  </div>
                );
              });
            })()}
          </div>
        )}
      </div>
    </div>
  );
}
