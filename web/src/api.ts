export type NodeStatus = {
  node_name: string
  status: string
  uptime_seconds: number
  cpu_usage_percent: number
  cpu_cores: number
  cpu_model: string
  memory_used_bytes: number
  memory_total_bytes: number
  swap_used_bytes: number
  swap_total_bytes: number
  load_average: number[]
  degraded: boolean
  stale_reason?: string
}

export type GuestType = 'lxc' | 'qemu'

export type Guest = {
  vmid: number
  name: string
  type: GuestType
  status: string
  cpu_usage_percent: number
  max_cpu: number
  memory_used_bytes: number
  memory_total_bytes: number
  disk_used_bytes: number
  disk_total_bytes: number
  uptime_seconds: number
}

export type Storage = {
  storage: string
  type: string
  used_bytes: number
  total_bytes: number
  free_bytes: number
  used_percent: number
  active: boolean
}

export type CronState = {
  status: string
  has_pinged: boolean
  last_run: string | null
  elapsed_seconds: number
  duration_ms: number
  message: string
  overdue: boolean
  overdue_after_seconds: number
}

export type GuestList = {
  guests: Guest[]
  count: number
  degraded: boolean
  stale_reason?: string
}

export type StorageList = {
  storage: Storage[]
  degraded: boolean
  stale_reason?: string
}

export type Health = {
  status: string
  demo_mode: boolean
  uptime_seconds: number
}

export type PowerAction = 'start' | 'stop' | 'shutdown' | 'reboot'

export type PowerResult = {
  vmid: number
  type: GuestType
  action: PowerAction
  upid: string
  message: string
}

const API_BASE = '/api/v1'
const TOKEN_KEY = 'pve-pulse-token'

export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

/** Dev fallback comes from VITE_API_TOKEN; the dialog overrides it per tab. */
export function getToken(): string {
  return sessionStorage.getItem(TOKEN_KEY) ?? import.meta.env.VITE_API_TOKEN ?? ''
}

export function setToken(token: string): void {
  const trimmed = token.trim()
  if (trimmed) sessionStorage.setItem(TOKEN_KEY, trimmed)
  else sessionStorage.removeItem(TOKEN_KEY)
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)

  const response = await fetch(`${API_BASE}${path}`, { ...init, headers })

  if (!response.ok) {
    let message = response.statusText
    try {
      const body = (await response.json()) as { error?: string }
      if (body.error) message = body.error
    } catch {
      // Non-JSON error body: keep the status text.
    }
    throw new ApiError(response.status, message)
  }

  return (await response.json()) as T
}

export const api = {
  status: () => request<NodeStatus>('/node/status'),
  guests: () => request<GuestList>('/node/guests'),
  storage: () => request<StorageList>('/node/storage'),
  cron: () => request<CronState>('/cron/hermes'),
  trigger: () => request<{ triggered: boolean; upstream_code: number }>('/cron/hermes/trigger', { method: 'POST' }),
  power: (type: GuestType, vmid: number, action: PowerAction) =>
    request<PowerResult>(`/node/guests/${type}/${vmid}/power`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action }),
    }),
}

export async function fetchHealth(): Promise<Health> {
  // Public endpoint: no token and no /api/v1 prefix.
  const response = await fetch('/healthz')
  if (!response.ok) throw new ApiError(response.status, 'health check failed')
  return (await response.json()) as Health
}
