import type { ButtonHTMLAttributes, ReactNode } from 'react'

type Variant = 'blue' | 'green' | 'red' | 'amber' | 'orange' | 'gray' | 'secondary' | 'ghost'

const variantClasses: Record<Variant, string> = {
  blue: 'bg-[#2563EB] text-white enabled:hover:bg-[#1D4ED8] disabled:opacity-40',
  green: 'bg-[#16A34A] text-white enabled:hover:bg-[#15803D] disabled:opacity-40',
  red: 'bg-[#DC2626] text-white enabled:hover:bg-[#B91C1C] disabled:opacity-40',
  amber: 'bg-[#D97706] text-white enabled:hover:bg-[#B45309] disabled:opacity-40',
  orange: 'bg-[#EA580C] text-white enabled:hover:bg-[#C2410C] disabled:opacity-40',
  gray: 'bg-zinc-600 text-white enabled:hover:bg-zinc-500 disabled:opacity-40',
  secondary:
    'bg-zinc-800 text-zinc-100 hover:bg-zinc-700 border border-zinc-700 disabled:bg-zinc-900 disabled:text-zinc-600 disabled:border-zinc-800',
  ghost:
    'bg-transparent text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100 disabled:text-zinc-600 disabled:hover:bg-transparent',
}

type Props = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: Variant
  children: ReactNode
}

export function Button({ variant = 'secondary', className = '', children, ...props }: Props) {
  return (
    <button
      type="button"
      className={`inline-flex cursor-pointer items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-500 disabled:cursor-not-allowed ${variantClasses[variant]} ${className}`}
      {...props}
    >
      {children}
    </button>
  )
}

type BadgeColor = 'zinc' | 'emerald' | 'red' | 'sky' | 'amber' | 'violet'

const badgeColors: Record<BadgeColor, string> = {
  zinc: 'bg-zinc-800 text-zinc-300 border-zinc-700',
  emerald: 'bg-emerald-950 text-emerald-300 border-emerald-800/70',
  red: 'bg-red-950 text-red-300 border-red-800/70',
  sky: 'bg-sky-950 text-sky-300 border-sky-800/70',
  amber: 'bg-amber-950 text-amber-300 border-amber-800/70',
  violet: 'bg-violet-950 text-violet-300 border-violet-800/70',
}

export function Badge({
  color = 'zinc',
  children,
  className = '',
}: {
  color?: BadgeColor
  children: ReactNode
  className?: string
}) {
  return (
    <span
      className={`inline-flex items-center rounded border px-1.5 py-0.5 text-[11px] font-medium leading-none ${badgeColors[color]} ${className}`}
    >
      {children}
    </span>
  )
}

export function ProgressBar({
  value,
  color = 'emerald',
  className = '',
}: {
  value: number
  color?: 'emerald' | 'sky' | 'red' | 'zinc'
  className?: string
}) {
  const pct = Math.min(Math.max(Number.isFinite(value) ? value : 0, 0), 100)
  const barColor = {
    emerald: 'bg-emerald-500',
    sky: 'bg-sky-500',
    red: 'bg-red-500',
    zinc: 'bg-zinc-500',
  }[color]
  return (
    <div className={`h-1.5 w-full overflow-hidden rounded-full bg-zinc-800 ${className}`}>
      <div
        className={`h-full rounded-full transition-[width] duration-300 ease-out ${barColor}`}
        style={{ width: `${pct}%` }}
      />
    </div>
  )
}

export function Panel({
  title,
  count,
  icon,
  actions,
  children,
  className = '',
}: {
  title: string
  count?: number
  icon?: ReactNode
  actions?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={`flex min-h-0 flex-col rounded-lg border border-zinc-800 bg-zinc-900/40 ${className}`}>
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-800 px-4 py-2.5">
        <div className="flex items-center gap-2">
          <h2 className="text-sm font-semibold tracking-wide text-zinc-200">{title}</h2>
          {icon}
          {count != null && (
            <span className="rounded-full bg-zinc-800 px-2 py-0.5 text-xs font-medium text-zinc-400">
              {count}
            </span>
          )}
        </div>
        {actions && <div className="flex flex-wrap items-center gap-1.5">{actions}</div>}
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto p-3">{children}</div>
    </section>
  )
}
