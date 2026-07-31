import { useState } from 'react'
import { Outlet } from 'react-router-dom'
import { useSystemStats } from '../../api/stats'
import { Sidebar } from './Sidebar'
import { Topbar, type ConnectionState } from './Topbar'

export function AppShell() {
  const [open, setOpen] = useState(false); const stats = useSystemStats()
  const connection: ConnectionState = stats.isError ? 'Disconnected' : stats.isFetching ? 'Refreshing' : 'Connected'
  return <div className="min-h-screen"><Sidebar open={open} close={() => setOpen(false)} /><div className="md:pl-64"><Topbar openSidebar={() => setOpen(true)} connection={connection} /><main className="mx-auto max-w-[1440px] p-4 sm:p-6 lg:p-8"><Outlet /></main></div></div>
}
