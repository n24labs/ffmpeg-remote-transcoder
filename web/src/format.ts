export function formatTime(seconds?: number | null): string {
  if (seconds == null || !Number.isFinite(seconds)) return '--:--:--'
  const total = Math.max(0, Math.floor(seconds))
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`
}

export function formatSpeed(speed?: number | null): string {
  if (speed == null || !Number.isFinite(speed) || speed <= 0) return 'N/A'
  return `${speed.toFixed(2)}x`
}

export function formatPercent(value?: number | null): string {
  if (value == null || !Number.isFinite(value)) return '0.00%'
  return `${Math.min(Math.max(value, 0), 100).toFixed(2)}%`
}

export function formatSize(bytes?: number | null): string {
  if (bytes == null || !Number.isFinite(bytes) || bytes <= 0) return ''
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let index = 0
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024
    index++
  }
  return `${value.toFixed(index === 0 ? 0 : 1)} ${units[index]}`
}

export function basename(path: string): string {
  const trimmed = path.replace(/[\\/]+$/, '')
  const parts = trimmed.split(/[\\/]/)
  return parts[parts.length - 1] || path
}

export function parentDir(path: string): string {
  const trimmed = path.replace(/[\\/]+$/, '')
  const index = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'))
  if (index < 0) return ''
  if (index === 0) return trimmed.slice(0, 1)
  const parent = trimmed.slice(0, index)
  if (/^[A-Za-z]:$/.test(parent)) return `${parent}\\`
  return parent
}
