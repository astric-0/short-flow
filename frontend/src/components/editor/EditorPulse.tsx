import { useEffect, useState } from 'react';
import { Activity, ChevronDown, ChevronRight, Square } from 'lucide-react';
import type { EditorDirectorState, EditorProgressEvent } from '../../types';
import type { EditorPulseEvent } from './helpers';

export interface EditorPulseProps {
  chatBusy: boolean;
  pulseDoing: string;
  pulseState: EditorDirectorState;
  pulseEvents: EditorPulseEvent[];
  progressEvent?: EditorProgressEvent | null;
  activeTaskId: string;
  onStopRun: () => Promise<void>;
}

export function EditorPulse({
  chatBusy,
  pulseDoing,
  pulseState,
  pulseEvents,
  progressEvent,
  activeTaskId,
  onStopRun,
}: EditorPulseProps) {
  const [traceOpen, setTraceOpen] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [showDoneFade, setShowDoneFade] = useState(false);

  const phase = progressEvent?.phase || '';
  const stepIndex = progressEvent?.stepIndex ?? 0;
  const totalSteps = progressEvent?.totalSteps ?? 0;
  const isBusy =
    phase !== 'error' &&
    phase !== 'done' &&
    (chatBusy ||
      phase === 'analyzing' ||
      phase === 'planning' ||
      phase === 'rendering' ||
      phase === 'syncing' ||
      phase === 'start');

  useEffect(() => {
    if (phase === 'done') {
      setShowDoneFade(true);
      const t = window.setTimeout(() => setShowDoneFade(false), 850);
      return () => window.clearTimeout(t);
    }
    if (phase === 'error') {
      setShowDoneFade(false);
    }
    return undefined;
  }, [phase, progressEvent?.timestamp]);

  let barWidthPct = 0;
  let barVisible = false;
  let barIndeterminate = false;
  if (phase === 'done' && showDoneFade) {
    barVisible = true;
    barWidthPct = 100;
  } else if (isBusy) {
    barVisible = true;
    if (totalSteps > 0 && stepIndex > 0) {
      barWidthPct = Math.min(96, Math.max(8, Math.round((stepIndex / Math.max(totalSteps, stepIndex + 1)) * 100)));
    } else {
      barIndeterminate = true;
      barWidthPct = 42;
    }
  }

  const dotCls = isBusy
    ? 'bg-amber-400 animate-pulse'
    : pulseState.doing && pulseState.doing !== 'Idle' && pulseState.doing !== 'Error'
      ? 'bg-emerald-400'
      : pulseState.doing === 'Error' || phase === 'error'
        ? 'bg-rose-400'
        : 'bg-sky-400';

  return (
    <div className="h-full flex flex-col min-h-0" style={{ background: 'var(--bg-sidebar)' }}>
      <div
        className="relative px-2 py-1 border-b flex items-center justify-between gap-1 shrink-0"
        style={{ borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center gap-1.5 min-w-0">
          <span className={`w-1.5 h-1.5 rounded-full shrink-0 ${dotCls}`} />
          <Activity size={11} style={{ color: 'var(--accent)' }} className="shrink-0" />
          <span className="text-[10px] font-semibold uppercase tracking-wider truncate">
            Pulse
          </span>
        </div>
        <div className="flex items-center gap-1 shrink-0">
          {pulseEvents.length > 0 && (
            <button
              type="button"
              onClick={() => setTraceOpen((v) => !v)}
              className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] hover:opacity-85 cursor-pointer"
              style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
              title="Toggle live step trace"
            >
              {traceOpen ? <ChevronDown size={10} /> : <ChevronRight size={10} />}
              Trace ({pulseEvents.length})
            </button>
          )}
          {isBusy && activeTaskId && (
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
              className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[9px] text-rose-300 border-rose-500/40 bg-rose-500/10 hover:bg-rose-500/20 cursor-pointer disabled:opacity-50"
              title="Stop active AI Director run"
            >
              <Square size={8} className="fill-current" />
              Stop
            </button>
          )}
        </div>
        {/* Dynamic hairline progress divider embedded on top/body border */}
        <div
          className={`pointer-events-none absolute inset-x-0 bottom-0 h-[2px] overflow-hidden transition-opacity duration-300 ${
            barVisible ? 'opacity-100' : 'opacity-0'
          }`}
        >
          <div
            className={`h-full transition-all duration-300 ease-out ${barIndeterminate ? 'animate-pulse' : ''}`}
            style={{
              width: `${barWidthPct}%`,
              background: phase === 'done' ? '#34d399' : 'var(--accent)',
            }}
          />
        </div>
      </div>

      <div className="flex-1 min-h-0 overflow-y-auto px-2 py-1.5 space-y-1 text-[10px]">
        {traceOpen && pulseEvents.length > 0 ? (
          <div className="space-y-0.5 font-mono text-[9px]" style={{ color: 'var(--text-muted)' }}>
            {pulseEvents.slice(-8).map((ev) => (
              <div key={ev.id} className="truncate" title={ev.detail}>
                <span className="opacity-60">
                  {new Date(ev.timestamp).toLocaleTimeString([], {
                    hour: '2-digit',
                    minute: '2-digit',
                    second: '2-digit',
                  })}
                </span>{' '}
                · {ev.detail}
              </div>
            ))}
          </div>
        ) : (
          <>
            <div className="truncate" title={pulseState.understanding}>
              <span className="font-semibold" style={{ color: 'var(--text-muted)' }}>
                Understands:{' '}
              </span>
              <span>{pulseState.understanding || 'Ready to plan and build your edit.'}</span>
            </div>
            <div className="truncate" title={pulseDoing || pulseState.doing}>
              <span className="font-semibold" style={{ color: 'var(--accent)' }}>
                Doing:{' '}
              </span>
              <span>{pulseDoing || pulseState.doing || 'Idle'}</span>
            </div>
            <div className="truncate" title={pulseState.next}>
              <span className="font-semibold text-emerald-400">Next: </span>
              <span>{pulseState.next || 'Pick a vibe or ask for v1.'}</span>
            </div>
          </>
        )}
      </div>
    </div>
  );
}
