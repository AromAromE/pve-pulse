import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'

import { api, fetchHealth, type GuestType, type PowerAction } from './api'

// Poll intervals are deliberately >= the backend cache TTL (4s) for status:
// polling faster than the cache just re-reads the same entry and burns sockets.
export function useHealth() {
  return useQuery({ queryKey: ['health'], queryFn: fetchHealth, refetchInterval: 15_000 })
}

export function useNodeStatus() {
  return useQuery({ queryKey: ['status'], queryFn: api.status, refetchInterval: 4_000 })
}

export function useGuests() {
  return useQuery({ queryKey: ['guests'], queryFn: api.guests, refetchInterval: 5_000 })
}

export function useStorage() {
  return useQuery({ queryKey: ['storage'], queryFn: api.storage, refetchInterval: 15_000 })
}

export function useCron() {
  return useQuery({ queryKey: ['cron'], queryFn: api.cron, refetchInterval: 10_000 })
}

export function usePower() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (vars: { type: GuestType; vmid: number; action: PowerAction }) =>
      api.power(vars.type, vars.vmid, vars.action),
    // The backend purges its cache on dispatch; refetching guests immediately
    // shows the transition instead of waiting for the next poll.
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['guests'] })
    },
  })
}

/**
 * Client-side ring buffer for sparklines. The backend exposes instantaneous
 * values only, so history is built from polls instead of new endpoints.
 *
 * `tick` (usually query.dataUpdatedAt) drives sampling: keying the effect on
 * the value alone would drop samples whenever two polls return the same number,
 * leaving flat metrics like swap with a single point and an empty chart.
 */
export function useHistory(value: number | undefined, tick: number | undefined, size = 60): number[] {
  const [history, setHistory] = useState<number[]>([])

  useEffect(() => {
    if (value === undefined || Number.isNaN(value) || tick === undefined) return
    setHistory((prev) => [...prev, value].slice(-size))
    // value is read inside but tick is the sampling trigger.
  }, [tick, value, size])

  return history
}
