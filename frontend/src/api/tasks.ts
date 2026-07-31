import { keepPreviousData, queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import type { CancelTaskResult, CreateTaskRequest, Task, TaskAttemptsResponse, TaskListResponse, TaskStatus } from '../types/api'
import { apiFetch, apiFetchResponse } from './client'

export type TaskSort = 'created_at' | 'updated_at' | 'started_at' | 'completed_at' | 'status' | 'type'
export type SortOrder = 'asc' | 'desc'
export interface TaskListParams { status?: TaskStatus; type?: string; limit: number; offset: number; sort: TaskSort; order: SortOrder }

export const taskKeys = {
  all: ['tasks'] as const,
  lists: () => [...taskKeys.all, 'list'] as const,
  list: (params: TaskListParams) => [...taskKeys.lists(), params] as const,
  details: () => [...taskKeys.all, 'detail'] as const,
  detail: (id: string) => [...taskKeys.details(), id] as const,
  attempts: (id: string) => [...taskKeys.detail(id), 'attempts'] as const,
}

function listPath(params: TaskListParams) {
  const query = new URLSearchParams({ limit: String(params.limit), offset: String(params.offset), sort: params.sort, order: params.order })
  if (params.status) query.set('status', params.status)
  if (params.type) query.set('type', params.type)
  return `/api/tasks?${query}`
}

export const tasksQueryOptions = (params: TaskListParams) => queryOptions({
  queryKey: taskKeys.list(params), queryFn: ({ signal }) => apiFetch<TaskListResponse>(listPath(params), signal),
  placeholderData: keepPreviousData, refetchInterval: 3_000, retry: 1, staleTime: 2_000,
})

export const recentTasksQueryOptions = queryOptions({
  queryKey: ['tasks', 'recent', { limit: 8, sort: 'created_at', order: 'desc' }],
  queryFn: ({ signal }) => apiFetch<TaskListResponse>('/api/tasks?limit=8&offset=0&sort=created_at&order=desc', signal),
  refetchInterval: 3_000, retry: 1, staleTime: 2_000,
})

export const taskDetailQueryOptions = (id: string) => queryOptions({
  queryKey: taskKeys.detail(id), queryFn: ({ signal }) => apiFetch<Task>(`/api/tasks/${id}`, signal),
  refetchInterval: (query) => query.state.data && ['PENDING', 'RUNNING', 'RETRYING'].includes(query.state.data.status) ? 1_500 : false,
  retry: 1,
})

export const taskAttemptsQueryOptions = (id: string, active: boolean) => queryOptions({
  queryKey: taskKeys.attempts(id), queryFn: ({ signal }) => apiFetch<TaskAttemptsResponse>(`/api/tasks/${id}/attempts`, signal),
  refetchInterval: active ? 1_500 : false, retry: 1,
})

export function useTasks(params: TaskListParams) { return useQuery(tasksQueryOptions(params)) }
export function useRecentTasks() { return useQuery(recentTasksQueryOptions) }
export function useTask(id: string) { return useQuery(taskDetailQueryOptions(id)) }
export function useTaskAttempts(id: string, active: boolean) { return useQuery(taskAttemptsQueryOptions(id, active)) }

export async function createTask(request: CreateTaskRequest, signal?: AbortSignal): Promise<Task> {
  const response = await apiFetchResponse<Task>('/api/tasks', {
    method: 'POST', signal, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(request),
  })
  return response.data
}

export function useCreateTask() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (request: CreateTaskRequest) => createTask(request),
    onSuccess: async (created) => {
      client.setQueryData(taskKeys.detail(created.id), created)
      await Promise.all([
        client.invalidateQueries({ queryKey: taskKeys.lists() }),
        client.invalidateQueries({ queryKey: ['tasks', 'recent'] }),
        client.invalidateQueries({ queryKey: ['system-stats'] }),
      ])
    },
  })
}

export function useCancelTask(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: async (): Promise<CancelTaskResult> => {
      const response = await apiFetchResponse<Task>(`/api/tasks/${id}/cancel`, { method: 'POST' })
      return { task: response.data, accepted: response.status === 202 }
    },
    onSettled: async () => {
      await Promise.all([
        client.invalidateQueries({ queryKey: taskKeys.detail(id) }), client.invalidateQueries({ queryKey: taskKeys.attempts(id) }),
        client.invalidateQueries({ queryKey: taskKeys.lists() }), client.invalidateQueries({ queryKey: ['tasks', 'recent'] }),
        client.invalidateQueries({ queryKey: ['system-stats'] }),
      ])
    },
  })
}
