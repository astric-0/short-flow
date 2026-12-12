import React from 'react';

interface ErrorBoundaryState {
  error: Error | null;
}

export class ErrorBoundary extends React.Component<
  { children: React.ReactNode },
  ErrorBoundaryState
> {
  constructor(props: { children: React.ReactNode }) {
    super(props);
    this.state = { error: null };
  }

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { error };
  }

  render() {
    if (this.state.error) {
      return (
        <div className="h-screen flex items-center justify-center p-6 bg-slate-950 text-slate-100">
          <div className="max-w-lg w-full rounded-xl border border-rose-500/40 bg-slate-900 p-5 space-y-3 text-xs">
            <div className="text-sm font-semibold text-rose-400">
              ShortFlow UI Render Error
            </div>
            <pre className="whitespace-pre-wrap text-[11px] bg-slate-950 p-3 rounded border border-slate-800 text-rose-200 overflow-auto max-h-56">
              {this.state.error.message}
            </pre>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="px-3 py-1.5 rounded-lg bg-rose-600 text-white font-medium hover:opacity-90"
            >
              Reload UI
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}
