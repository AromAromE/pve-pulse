type Props = {
  values: number[]
  stroke?: string
  fill?: string
  max?: number
}

/** Dependency-free sparkline: a polyline over the last N polls. */
export function Sparkline({ values, stroke = '#34d399', fill = 'rgba(52,211,153,0.15)', max = 100 }: Props) {
  const width = 240
  const height = 48

  if (values.length < 2) {
    return <div className="h-12 w-full rounded-md bg-slate-800/30" />
  }

  const ceiling = Math.max(max, ...values, 1)
  const points = values.map((value, index) => {
    const x = (index / (values.length - 1)) * width
    const y = height - (Math.min(value, ceiling) / ceiling) * height
    return `${x.toFixed(1)},${y.toFixed(1)}`
  })

  const area = `0,${height} ${points.join(' ')} ${width},${height}`

  return (
    <svg viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none" className="h-12 w-full" role="img" aria-label="recent history">
      <polygon points={area} fill={fill} />
      <polyline
        points={points.join(' ')}
        fill="none"
        stroke={stroke}
        strokeWidth={1.5}
        strokeLinejoin="round"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  )
}
