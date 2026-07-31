export function calculateSuccessRate(succeeded: number, failed: number, cancelled: number): number {
  const terminal = succeeded + failed + cancelled
  return terminal === 0 ? 0 : Math.round((succeeded / terminal) * 100)
}

export function formatTimestamp(value?: string): string {
  if (!value) return 'Waiting for data'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? 'Unknown' : new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(date)
}
