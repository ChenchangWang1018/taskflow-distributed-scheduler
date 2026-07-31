import { X } from 'lucide-react'
import { useEffect, useRef, type ReactNode } from 'react'

import { Button } from './Button'

export function Dialog({ open, title, description, children, onClose }: { open: boolean; title: string; description: string; children: ReactNode; onClose: () => void }) {
  const panel = useRef<HTMLDivElement>(null)
  const returnFocus = useRef<HTMLElement | null>(null)
  useEffect(() => {
    if (!open) return
    returnFocus.current = document.activeElement as HTMLElement
    const timer = window.setTimeout(() => panel.current?.querySelector<HTMLElement>('button')?.focus(), 0)
    return () => { window.clearTimeout(timer); returnFocus.current?.focus() }
  }, [open])
  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 grid place-items-center bg-black/70 p-4 backdrop-blur-sm" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <div ref={panel} role="dialog" aria-modal="true" aria-labelledby="dialog-title" aria-describedby="dialog-description" className="w-full max-w-lg rounded-xl border border-[var(--border-strong)] bg-[var(--panel-raised)] p-5 shadow-2xl" onKeyDown={(event) => {
        if (event.key === 'Escape') onClose()
        if (event.key === 'Tab') {
          const focusable = [...(panel.current?.querySelectorAll<HTMLElement>('button:not(:disabled)') ?? [])]
          if (!focusable.length) return
          const first = focusable[0], last = focusable[focusable.length - 1]
          if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus() }
          else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus() }
        }
      }}>
        <div className="flex items-start justify-between gap-4"><div><h2 id="dialog-title" className="font-semibold">{title}</h2><p id="dialog-description" className="mt-1 text-sm text-[var(--text-muted)]">{description}</p></div><Button aria-label="Close dialog" onClick={onClose} className="shrink-0 p-2"><X className="size-4" aria-hidden /></Button></div>
        <div className="mt-5">{children}</div>
      </div>
    </div>
  )
}
