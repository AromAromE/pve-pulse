import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'

import { api, type Guest, type PowerAction } from './api'
import { GuestsTable } from './components/GuestsTable'
import { HermesCard } from './components/HermesCard'
import { StatCard } from './components/StatCard'
import { StoragePanel } from './components/StoragePanel'
import { TokenDialog } from './components/TokenDialog'
import { useCron, useGuests, useHealth, useHistory, useNodeStatus, usePower, useStorage } from './hooks'
import { formatBytes, formatUptime, percent } from './lib/format'

export default function App() {
  const queryClient = useQueryClient()
  const health = useHealth()
  const status = useNodeStatus()
  const guests = useGuests()
  const storage = useStorage()
  const cron = useCron()
  const power = usePower()

  const [showToken, setShowToken] = useState(false)
  const [pendingKey, setPendingKey] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [triggerError, setTriggerError] = useState<string | null>(null)
  const [isTriggering, setIsTriggering] = useState(false)

  useEffect(() => {
    const openDialog = () => setShowToken(true)
    window.addEventListener('pve:unauthorized', openDialog)
    return () => window.removeEventListener('pve:unauthorized', openDialog)
  }, [])

  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(null), 6000)
    return () => window.clearTimeout(timer)
  }, [notice])

  const node = status.data
  const memoryPercent = node ? percent(node.memory_used_bytes, node.memory_total_bytes) : undefined
  const swapPercent = node ? percent(node.swap_used_bytes, node.swap_total_bytes) : undefined

  const cpuHistory = useHistory(node?.cpu_usage_percent, status.dataUpdatedAt)
  const memoryHistory = useHistory(memoryPercent, status.dataUpdatedAt)
  const swapHistory = useHistory(swapPercent, status.dataUpdatedAt)

  async function handlePower(guest: Guest, action: PowerAction) {
    if ((action === 'stop' || action === 'shutdown') && !window.confirm(`${action} ${guest.name || guest.vmid}?`)) {
      return
    }

    setPendingKey(`${guest.type}:${guest.vmid}`)
    try {
      const result = await power.mutateAsync({ type: guest.type, vmid: guest.vmid, action })
      setNotice(`${action} queued for ${guest.name || guest.vmid} · ${result.upid.split(':').slice(2, 4).join(':')}`)
    } catch (error) {
      setNotice(error instanceof Error ? error.message : 'power action failed')
    } finally {
      setPendingKey(null)
    }
  }

  async function handleTrigger() {
    setTriggerError(null)
    setIsTriggering(true)
    try {
      await api.trigger()
      setNotice('Trigger accepted')
    } catch (error) {
      setTriggerError(error instanceof Error ? error.message : 'trigger failed')
    } finally {
      setIsTriggering(false)
    }
  }

  const offline = status.isError && !status.isPending

  // Any telemetry endpoint can fall back to mock data when Proxmox misbehaves.
  // Say so loudly: this is a monitoring tool, fabricated numbers are a bug.
  const degraded = Boolean(status.data?.degraded || guests.data?.degraded || storage.data?.degraded)
  const staleReason =
    status.data?.stale_reason ?? guests.data?.stale_reason ?? storage.data?.stale_reason ?? ''

  return (
    <div className="min-h-full">
      <header className="sticky top-0 z-30 border-b border-slate-800/80 bg-slate-950/80 backdrop-blur">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-3 px-4 py-3">
          <div className="flex items-center gap-2">
            <span
              className={`h-2.5 w-2.5 rounded-full ${offline ? 'bg-rose-500' : 'bg-emerald-400'}`}
              aria-hidden="true"
            />
            <h1 className="text-sm font-semibold tracking-tight text-slate-100">PVE-Pulse</h1>
          </div>

          <span className="text-xs text-slate-500">{node ? node.node_name : 'connecting…'}</span>

          {health.data?.demo_mode && (
            <span className="rounded-full bg-amber-500/15 px-2 py-0.5 text-[11px] font-medium text-amber-300">
              demo data
            </span>
          )}

          <div className="ml-auto flex items-center gap-3 text-xs text-slate-500">
            <span className="tabular-nums">up {node ? formatUptime(node.uptime_seconds) : '—'}</span>
            <button
              type="button"
              onClick={() => setShowToken(true)}
              className="rounded-md border border-slate-700 px-2 py-1 text-slate-300 transition-colors hover:bg-slate-800"
            >
              Token
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl space-y-4 px-4 py-5">
        {degraded && (
          <div className="rounded-lg border border-amber-900/60 bg-amber-500/10 px-3 py-2 text-sm text-amber-200">
            <strong className="font-semibold">Live data unavailable.</strong> Showing fallback telemetry, numbers may be
            fabricated.{staleReason ? ` ${staleReason}` : ''}
          </div>
        )}

        {offline && (
          <div className="rounded-lg border border-rose-900/60 bg-rose-500/10 px-3 py-2 text-sm text-rose-300">
            Cannot reach the API:{' '}
            {status.error instanceof Error ? status.error.message : 'unknown error'}
          </div>
        )}

        <div className="grid gap-4 md:grid-cols-3">
          <StatCard
            label="CPU"
            tone="emerald"
            value={node ? `${node.cpu_usage_percent.toFixed(1)}%` : '—'}
            detail={node ? `${node.cpu_cores} threads · load ${node.load_average[0]?.toFixed(2) ?? '—'}` : 'waiting for data'}
            history={cpuHistory}
          />
          <StatCard
            label="Memory"
            tone="sky"
            value={memoryPercent !== undefined ? `${memoryPercent.toFixed(0)}%` : '—'}
            detail={node ? `${formatBytes(node.memory_used_bytes)} / ${formatBytes(node.memory_total_bytes)}` : 'waiting for data'}
            history={memoryHistory}
          />
          <StatCard
            label="Swap"
            tone="amber"
            value={swapPercent !== undefined ? `${swapPercent.toFixed(0)}%` : '—'}
            detail={node ? `${formatBytes(node.swap_used_bytes)} / ${formatBytes(node.swap_total_bytes)}` : 'waiting for data'}
            history={swapHistory}
          />
        </div>

        <GuestsTable
          guests={guests.data?.guests}
          isLoading={guests.isPending}
          pendingKey={pendingKey}
          onAction={handlePower}
        />

        <div className="grid gap-4 lg:grid-cols-2">
          <StoragePanel pools={storage.data?.storage} isLoading={storage.isPending} />
          <HermesCard
            state={cron.data}
            isLoading={cron.isPending}
            isTriggering={isTriggering}
            triggerError={triggerError}
            onTrigger={handleTrigger}
          />
        </div>

        <p className="pb-4 text-center text-[11px] text-slate-600">
          status 4s · guests 5s · storage 15s · backend cache TTL 4s
        </p>
      </main>

      {notice && (
        <div className="fixed bottom-4 left-1/2 z-40 -translate-x-1/2 rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-slate-200 shadow-xl">
          {notice}
        </div>
      )}

      <TokenDialog
        open={showToken}
        onClose={() => setShowToken(false)}
        onSaved={() => {
          void queryClient.invalidateQueries()
        }}
      />
    </div>
  )
}
