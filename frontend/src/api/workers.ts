import { keepPreviousData, queryOptions, useQuery } from '@tanstack/react-query'

import type { TaskListResponse, Worker, WorkerListResponse, WorkerStatus } from '../types/api'
import { apiFetch } from './client'

export type WorkerSort = 'started_at' | 'last_seen' | 'created_at' | 'status' | 'hostname'
export type WorkerOrder = 'asc' | 'desc'
export interface WorkerListParams { status?: WorkerStatus; limit: number; offset: number; sort: WorkerSort; order: WorkerOrder }

export const workerKeys = {
  all: ['workers'] as const,
  lists: () => [...workerKeys.all, 'list'] as const,
  list: (params: WorkerListParams) => [...workerKeys.lists(), params] as const,
  detail: (id: string) => [...workerKeys.all, 'detail', id] as const,
  workload: (id: string) => [...workerKeys.detail(id), 'workload'] as const,
}

function listPath(params: WorkerListParams) {
  const query = new URLSearchParams({ limit: String(params.limit), offset: String(params.offset), sort: params.sort, order: params.order })
  if (params.status) query.set('status', params.status)
  return `/api/workers?${query}`
}

export const workersQueryOptions = (params: WorkerListParams) => queryOptions({
  queryKey: workerKeys.list(params), queryFn: ({ signal }) => apiFetch<WorkerListResponse>(listPath(params), signal),
  placeholderData: keepPreviousData, refetchInterval: 5_000, retry: 1, staleTime: 4_000,
})

export const workersSummaryQueryOptions = queryOptions({
  queryKey: ['workers', 'summary', { limit: 100, sort: 'last_seen', order: 'desc' }],
  queryFn: ({ signal }) => apiFetch<WorkerListResponse>('/api/workers?limit=100&offset=0&sort=last_seen&order=desc', signal),
  refetchInterval: 5_000, retry: 1, staleTime: 4_000,
})

export const workerDetailQueryOptions = (id: string) => queryOptions({
  queryKey: workerKeys.detail(id), queryFn: ({ signal }) => apiFetch<Worker>(`/api/workers/${id}`, signal),
  refetchInterval: (query) => query.state.data?.status === 'ACTIVE' ? 2_500 : false, retry: 1,
})

export const workerWorkloadQueryOptions = (id: string, active: boolean) => queryOptions({
  queryKey: workerKeys.workload(id),
  queryFn: ({ signal }) => apiFetch<TaskListResponse>(`/api/tasks?status=RUNNING&worker_id=${encodeURIComponent(id)}&limit=100&offset=0&sort=started_at&order=asc`, signal),
  refetchInterval: active ? 2_500 : false, retry: 1,
})

export function useWorkers(params: WorkerListParams) { return useQuery(workersQueryOptions(params)) }
export function useWorkersSummary() { return useQuery(workersSummaryQueryOptions) }
export function useWorker(id: string) { return useQuery(workerDetailQueryOptions(id)) }
export function useWorkerWorkload(id: string, active: boolean) { return useQuery(workerWorkloadQueryOptions(id, active)) }
