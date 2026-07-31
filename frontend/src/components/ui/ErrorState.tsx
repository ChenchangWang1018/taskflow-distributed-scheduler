import { AlertTriangle, RefreshCw } from 'lucide-react'
import { ApiError } from '../../api/client'
import { Button } from './Button'
export function ErrorState({ error, retry }: { error: Error; retry: () => void }) { const message = error instanceof ApiError ? error.message : 'Unable to load dashboard data'; return <div role="alert" className="rounded-xl border border-red-400/20 bg-red-400/5 p-6"><AlertTriangle className="mb-3 size-6 text-red-300" aria-hidden /><h2 className="font-semibold">API disconnected</h2><p className="mt-1 text-sm text-[var(--text-muted)]">{message}</p><Button className="mt-4" onClick={retry}><RefreshCw className="size-4" aria-hidden />Retry</Button></div> }
