import { Menu } from 'lucide-react'
import { useLocation } from 'react-router-dom'
import { cn } from '../../lib/cn'

const names: Record<string, string> = { '/': 'Overview', '/tasks': 'Tasks', '/workers': 'Workers' }
export type ConnectionState = 'Connected' | 'Refreshing' | 'Disconnected'
export function Topbar({ openSidebar, connection }: { openSidebar: () => void; connection: ConnectionState }) {
  const location = useLocation(); const title = location.pathname === '/tasks/new' ? 'Create task' : location.pathname.startsWith('/tasks/') ? 'Task detail' : location.pathname.startsWith('/workers/') ? 'Worker detail' : names[location.pathname] ?? 'Not found'
  return <header className="sticky top-0 z-20 flex h-16 items-center justify-between border-b border-[var(--border)] bg-[color:var(--background)/.85] px-4 backdrop-blur-xl sm:px-6"><div className="flex items-center gap-3"><button onClick={openSidebar} aria-label="Open navigation" className="rounded-md p-2 hover:bg-white/5 md:hidden"><Menu className="size-5" /></button><h1 className="text-sm font-semibold">{title}</h1></div><div className="flex items-center gap-2 text-xs text-[var(--text-muted)]"><span className={cn('size-2 rounded-full', connection === 'Disconnected' ? 'bg-red-400' : connection === 'Refreshing' ? 'animate-pulse bg-amber-300 motion-reduce:animate-none' : 'bg-emerald-400')} aria-hidden /><span>{connection}</span><span className="hidden text-[var(--border-strong)] sm:inline">·</span><span className="hidden sm:inline">Google Cloud</span></div></header>
}
