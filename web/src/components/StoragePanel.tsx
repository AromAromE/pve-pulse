import type { Storage } from '../api'
import { formatBytes } from '../lib/format'

function barColor(percent: number): string {
  if (percent >= 85) return 'bg-rose-400'
  if (percent >= 70) return 'bg-amber-400'
  return 'bg-emerald-400'
}

type Props = {
  pools: Storage[] | undefined
  isLoading: boolean
}

export function StoragePanel({ pools, isLoading }: Props) {
  return (
    <section className="rounded-xl border border-slate-800 bg-slate-900/60 p-4">
      <header className="flex items-center justify-between">
        <h2 className="text-sm font-semibold text-slate-100">Storage</h2>
        <span className="text-xs text-slate-500">{pools?.length ?? 0} pools</span>
      </header>

      {isLoading && <p className="mt-3 text-sm text-slate-500">Loading…</p>}

      {!isLoading && pools?.length === 0 && <p className="mt-3 text-sm text-slate-500">No storage pools reported.</p>}

      <ul className="mt-3 space-y-4">
        {pools?.map((pool) => (
          <li key={pool.storage}>
            <div className="flex items-baseline justify-between text-sm">
              <span className="font-medium text-slate-200">
                {pool.storage}
                <span className="ml-2 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] uppercase tracking-wide text-slate-400">
                  {pool.type}
                </span>
              </span>
              <span className="tabular-nums text-slate-400">{pool.used_percent.toFixed(1)}%</span>
            </div>
            <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-slate-800">
              <div
                className={`h-full rounded-full ${barColor(pool.used_percent)}`}
                style={{ width: `${Math.min(100, Math.max(0, pool.used_percent))}%` }}
              />
            </div>
            <p className="mt-1 text-xs text-slate-500">
              {formatBytes(pool.used_bytes)} of {formatBytes(pool.total_bytes)} used
              {!pool.active && <span className="ml-2 text-rose-400">inactive</span>}
            </p>
          </li>
        ))}
      </ul>
    </section>
  )
}
