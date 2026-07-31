export function calculateSuccessRate(succeeded: number, failed: number, cancelled: number): number {
  const terminal = succeeded + failed + cancelled
  return terminal === 0 ? 0 : Math.round((succeeded / terminal) * 100)
}

export function formatTimestamp(value?: string): string {
  if (!value) return 'Waiting for data'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? 'Unknown' : new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(date)
}

export function formatDateTime(value?: string | null): string {
  if (!value) return 'Not available'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return 'Unknown'
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'medium',
  }).format(date)
}

export function formatRelativeTime(value?: string | null, now = Date.now()): string {
  if (!value) return 'Never'
  const timestamp = new Date(value).getTime()
  if (Number.isNaN(timestamp)) return 'Unknown'
  const seconds = Math.round((timestamp - now) / 1_000)
  const absolute = Math.abs(seconds)
  const formatter = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' })
  if (absolute < 60) return formatter.format(seconds, 'second')
  if (absolute < 3_600) return formatter.format(Math.round(seconds / 60), 'minute')
  if (absolute < 86_400) return formatter.format(Math.round(seconds / 3_600), 'hour')
  return formatter.format(Math.round(seconds / 86_400), 'day')
}

export function formatDuration(startedAt?: string | null, completedAt?: string | null, now = Date.now()): string {
  if (!startedAt) return 'Not started'
  const start = new Date(startedAt).getTime()
  const end = completedAt ? new Date(completedAt).getTime() : now
  if (Number.isNaN(start) || Number.isNaN(end)) return 'Unknown duration'
  const milliseconds = Math.max(0, end - start)
  if (milliseconds < 1_000) return `${milliseconds}ms`
  const seconds = Math.floor(milliseconds / 1_000)
  if (seconds < 60) return `${seconds}s`
  const minutes = Math.floor(seconds / 60)
  const remainingSeconds = seconds % 60
  if (minutes < 60) return `${minutes}m ${remainingSeconds}s`
  const hours = Math.floor(minutes / 60)
  return `${hours}h ${minutes % 60}m`
}

export function safePercentage(value: number, total: number): number {
  if (total <= 0 || value <= 0) return 0
  return Math.min(100, Math.max(0, (value / total) * 100))
}

export function formatTaskType(value: string): string {
  return value.replaceAll('_', ' ').replace(/\b\w/g, (letter) => letter.toUpperCase())
}
