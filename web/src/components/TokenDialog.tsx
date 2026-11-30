import { useEffect, useState } from 'react'

import { setToken } from '../api'

type Props = {
  open: boolean
  onClose: () => void
  onSaved: () => void
}

export function TokenDialog({ open, onClose, onSaved }: Props) {
  const [value, setValue] = useState('')

  useEffect(() => {
    if (open) setValue('')
  }, [open])

  if (!open) return null

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4" role="dialog" aria-modal="true">
      <form
        onSubmit={(event) => {
          event.preventDefault()
          setToken(value)
          onSaved()
          onClose()
        }}
        className="w-full max-w-sm rounded-xl border border-slate-800 bg-slate-900 p-5 shadow-2xl"
      >
        <h2 className="text-sm font-semibold text-slate-100">API token</h2>
        <p className="mt-1 text-xs text-slate-400">
          Sent as <code className="text-slate-300">Authorization: Bearer …</code>. Stored in this tab only and cleared
          when the tab closes.
        </p>

        <input
          type="password"
          autoFocus
          value={value}
          onChange={(event) => setValue(event.target.value)}
          placeholder="paste API_TOKEN"
          className="mt-4 w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none focus:border-sky-500"
        />

        <div className="mt-4 flex justify-end gap-2">
          <button
            type="button"
            onClick={onClose}
            className="rounded-md border border-slate-700 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
          >
            Cancel
          </button>
          <button
            type="submit"
            className="rounded-md bg-sky-500 px-3 py-1.5 text-xs font-medium text-slate-950 hover:bg-sky-400"
          >
            Save token
          </button>
        </div>
      </form>
    </div>
  )
}
