import type { Guest, PowerAction } from '../api'
import { formatBytes, formatUptime, percent } from '../lib/format'

type Props = {
  guests: Guest[] | undefined
  isLoading: boolean
  pendingKey: string | null
  onAction: (guest: Guest, action: PowerAction) => void
}

const buttonBase =
  'rounded-md border px-1.5 py-1 text-[11px] font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-40'

const buttonNeutral = `${buttonBase} border-slate-700 text-slate-300 hover:bg-slate-800`
const buttonDanger = `${buttonBase} border-rose-900/70 text-rose-300 hover:bg-rose-500/10`

export function GuestsTable({ guests, isLoading, pendingKey, onAction }: Props) {
  const running = guests?.filter((guest) => guest.status === 'running').length ?? 0

  return (
    <section className="rounded-xl border border-slate-800 bg-slate-900/60">
      <header className="flex items-baseline justify-between border-b border-slate-800 px-4 py-3">
        <h2 className="text-sm font-semibold text-slate-100">Guests</h2>
        <span className="text-xs text-slate-500">
          {running} running · {guests?.length ?? 0} total
        </span>
      </header>

      <div className="overflow-x-auto">
        <table className="w-full min-w-[620px] text-sm">
          <thead>
            <tr className="text-left text-[11px] uppercase tracking-wider text-slate-500">
              <th className="px-4 py-2 font-medium">Guest</th>
              <th className="px-4 py-2 font-medium">CPU</th>
              <th className="px-4 py-2 font-medium">Memory</th>
              <th className="px-4 py-2 font-medium">Uptime</th>
              <th className="px-4 py-2 text-right font-medium">Power</th>
            </tr>
          </thead>
          <tbody>
            {isLoading && (
              <tr>
                <td colSpan={5} className="px-4 py-6 text-center text-slate-500">
                  Loading guests…
                </td>
              </tr>
            )}

            {!isLoading && guests?.length === 0 && (
              <tr>
                <td colSpan={5} className="px-4 py-6 text-center text-slate-500">
                  No guests reported by Proxmox.
                </td>
              </tr>
            )}

            {guests?.map((guest) => {
              const key = `${guest.type}:${guest.vmid}`
              const isPending = pendingKey === key
              const isRunning = guest.status === 'running'
              const memoryPercent = percent(guest.memory_used_bytes, guest.memory_total_bytes)

              return (
                <tr key={key} className="border-t border-slate-800/60 align-middle">
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2">
                      <span
                        className={`h-2 w-2 shrink-0 rounded-full ${isRunning ? 'bg-emerald-400' : 'bg-slate-600'}`}
                        aria-hidden="true"
                      />
                      <div className="min-w-0">
                        <p className="truncate font-medium text-slate-100">{guest.name || `guest-${guest.vmid}`}</p>
                        <p className="mt-0.5 flex items-center gap-x-1.5 whitespace-nowrap text-[11px] text-slate-500">
                          <span className="tabular-nums">VMID {guest.vmid}</span>
                          <span className="rounded bg-slate-800 px-1 py-0.5 text-[9px] uppercase tracking-wide text-slate-400">
                            {guest.type}
                          </span>
                          <span className="capitalize">{guest.status}</span>
                        </p>
                      </div>
                    </div>
                  </td>

                  <td className="whitespace-nowrap px-4 py-3 tabular-nums text-slate-300">
                    {isRunning ? `${guest.cpu_usage_percent.toFixed(1)}%` : '—'}
                    <span className="ml-1 text-xs text-slate-500">/ {guest.max_cpu} vCPU</span>
                  </td>

                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2">
                      <div className="h-1.5 w-20 overflow-hidden rounded-full bg-slate-800">
                        <div
                          className="h-full rounded-full bg-sky-400"
                          style={{ width: `${Math.min(100, Math.max(0, memoryPercent))}%` }}
                        />
                      </div>
                      <span className="whitespace-nowrap text-xs tabular-nums text-slate-400">
                        {formatBytes(guest.memory_used_bytes)} / {formatBytes(guest.memory_total_bytes)}
                      </span>
                    </div>
                  </td>

                  <td className="px-4 py-3 text-xs tabular-nums text-slate-400">
                    {isRunning ? formatUptime(guest.uptime_seconds) : '—'}
                  </td>

                  <td className="px-4 py-3">
                    <div className="flex justify-end gap-1">
                      {isRunning ? (
                        <>
                          <button
                            type="button"
                            className={buttonNeutral}
                            disabled={isPending}
                            onClick={() => onAction(guest, 'reboot')}
                          >
                            Reboot
                          </button>
                          <button
                            type="button"
                            className={buttonDanger}
                            disabled={isPending}
                            onClick={() => onAction(guest, 'shutdown')}
                          >
                            Shutdown
                          </button>
                          <button
                            type="button"
                            className={buttonDanger}
                            disabled={isPending}
                            onClick={() => onAction(guest, 'stop')}
                          >
                            Stop
                          </button>
                        </>
                      ) : (
                        <button
                          type="button"
                          className={buttonNeutral}
                          disabled={isPending}
                          onClick={() => onAction(guest, 'start')}
                        >
                          Start
                        </button>
                      )}
                      {isPending && <span className="self-center text-xs text-slate-500">queued…</span>}
                    </div>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </section>
  )
}
