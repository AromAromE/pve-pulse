import { Sparkline } from './Sparkline'

type Tone = 'emerald' | 'sky' | 'amber'

const tones: Record<Tone, { stroke: string; fill: string; dot: string }> = {
  emerald: { stroke: '#34d399', fill: 'rgba(52,211,153,0.15)', dot: 'bg-emerald-400' },
  sky: { stroke: '#38bdf8', fill: 'rgba(56,189,248,0.15)', dot: 'bg-sky-400' },
  amber: { stroke: '#fbbf24', fill: 'rgba(251,191,36,0.15)', dot: 'bg-amber-400' },
}

type Props = {
  label: string
  value: string
  detail: string
  history: number[]
  tone: Tone
}

export function StatCard({ label, value, detail, history, tone }: Props) {
  const colors = tones[tone]

  return (
    <section className="rounded-xl border border-slate-800 bg-slate-900/60 p-4 shadow-lg shadow-black/20">
      <header className="flex items-center justify-between">
        <h2 className="text-xs font-medium uppercase tracking-wider text-slate-400">{label}</h2>
        <span className={`h-1.5 w-1.5 rounded-full ${colors.dot}`} />
      </header>
      <p className="mt-2 text-3xl font-semibold tabular-nums text-slate-50">{value}</p>
      <p className="mt-1 text-xs text-slate-400">{detail}</p>
      <div className="mt-3">
        <Sparkline values={history} stroke={colors.stroke} fill={colors.fill} />
      </div>
    </section>
  )
}
