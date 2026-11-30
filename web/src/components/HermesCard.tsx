import type { CronState } from '../api'
import { formatElapsed, formatLastRun } from '../lib/format'

type Props = {
  state: CronState | undefined
  isLoading: boolean
  isTriggering: boolean
  triggerError: string | null
  onTrigger: () => void
}

function statusStyle(state: CronState | undefined): { label: string; className: string } {
  if (!state || !state.has_pinged) return { label: 'no heartbeat', className: 'bg-slate-800 text-slate-300' }
  if (state.overdue) return { label: 'overdue', className: 'bg-rose-500/15 text-rose-300' }
  switch (state.status) {
    case 'success':
      return { label: 'success', className: 'bg-emerald-500/15 text-emerald-300' }
    case 'failed':
      return { label: 'failed', className: 'bg-rose-500/15 text-rose-300' }
    case 'running':
      return { label: 'running', className: 'bg-sky-500/15 text-sky-300' }
    default:
      return { label: state.status, className: 'bg-slate-800 text-slate-300' }
  }
}

export function HermesCard({ state, isLoading, isTriggering, triggerError, onTrigger }: Props) {
  const badge = statusStyle(state)

  return (
    <section className="rounded-xl border border-slate-800 bg-slate-900/60 p-4">
      <header className="flex items-center justify-between">
        <h2 className="text-sm font-semibold text-slate-100">Hermes cron</h2>
        <span className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${badge.className}`}>{badge.label}</span>
      </header>

      {isLoading && <p className="mt-3 text-sm text-slate-500">Loading…</p>}

      {!isLoading && state && (
        <>
          <dl className="mt-3 grid grid-cols-2 gap-x-3 gap-y-2 text-xs">
            <div>
              <dt className="text-slate-500">Last run</dt>
              <dd className="text-slate-200">{formatLastRun(state.last_run)}</dd>
            </div>
            <div>
              <dt className="text-slate-500">Duration</dt>
              <dd className="tabular-nums text-slate-200">
                {state.duration_ms > 0 ? `${(state.duration_ms / 1000).toFixed(1)}s` : '—'}
              </dd>
            </div>
            <div>
              <dt className="text-slate-500">Since last ping</dt>
              <dd className="tabular-nums text-slate-200">
                {state.has_pinged ? formatElapsed(state.elapsed_seconds) : 'never'}
              </dd>
            </div>
            <div>
              <dt className="text-slate-500">Overdue after</dt>
              <dd className="tabular-nums text-slate-200">{formatElapsed(state.overdue_after_seconds)}</dd>
            </div>
          </dl>

          {state.message && <p className="mt-3 rounded-md bg-slate-950/60 px-2 py-1.5 text-xs text-slate-400">{state.message}</p>}

          {state.overdue && (
            <p className="mt-3 rounded-md bg-rose-500/10 px-2 py-1.5 text-xs text-rose-300">
              No heartbeat inside the window. Silence is treated as failure, not health.
            </p>
          )}
        </>
      )}

      <button
        type="button"
        onClick={onTrigger}
        disabled={isTriggering}
        className="mt-4 w-full rounded-md border border-slate-700 px-3 py-1.5 text-xs font-medium text-slate-200 transition-colors hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-40"
      >
        {isTriggering ? 'Triggering…' : 'Trigger run now'}
      </button>

      {triggerError && <p className="mt-2 text-xs text-amber-300">{triggerError}</p>}
    </section>
  )
}
