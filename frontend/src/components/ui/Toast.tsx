import { X } from 'lucide-react'
import { useEffect } from 'react'

import { cn } from '../../lib/cn'

export type ToastMessage = { tone: 'success' | 'error' | 'info'; text: string }
export function Toast({ message, onClose }: { message: ToastMessage | null; onClose: () => void }) {
  useEffect(() => { if (!message) return; const timer = window.setTimeout(onClose, 5_000); return () => window.clearTimeout(timer) }, [message, onClose])
  if (!message) return null
  return <div aria-live="polite" className={cn('fixed bottom-5 right-5 z-[60] flex max-w-sm items-start gap-3 rounded-lg border px-4 py-3 text-sm shadow-2xl', message.tone === 'success' && 'border-emerald-400/20 bg-emerald-950 text-emerald-100', message.tone === 'error' && 'border-red-400/20 bg-red-950 text-red-100', message.tone === 'info' && 'border-blue-400/20 bg-slate-950 text-blue-100')}><span>{message.text}</span><button onClick={onClose} aria-label="Dismiss notification"><X className="size-4" aria-hidden /></button></div>
}
