import { render, screen } from '@testing-library/react'
import { MemoryRouter, Outlet } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'

import { App } from './App'

vi.mock('./components/layout/AppShell', () => ({ AppShell: () => <Outlet /> }))
vi.mock('./pages/CreateTaskPage', () => ({ default: () => <div>Creation route</div> }))
vi.mock('./pages/TaskDetailPage', () => ({ TaskDetailPage: () => <div>Task detail route</div> }))
vi.mock('./pages/TasksPage', () => ({ TasksPage: () => <div>Tasks route</div> }))
vi.mock('./pages/OverviewPage', () => ({ OverviewPage: () => <div>Overview route</div> }))
vi.mock('./pages/WorkersPage', () => ({ WorkersPage: () => <div>Workers route</div> }))
vi.mock('./pages/WorkerDetailPage', () => ({ WorkerDetailPage: () => <div>Worker detail route</div> }))
vi.mock('./pages/NotFoundPage', () => ({ NotFoundPage: () => <div>Not found route</div> }))

describe('application routing', () => {
  it('renders /tasks/new as task creation rather than Task Detail', async () => {
    render(<MemoryRouter initialEntries={['/tasks/new']}><App /></MemoryRouter>)
    expect(await screen.findByText('Creation route')).toBeInTheDocument()
    expect(screen.queryByText('Task detail route')).not.toBeInTheDocument()
  })
})
