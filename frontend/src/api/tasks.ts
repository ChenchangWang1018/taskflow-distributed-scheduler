import { queryOptions, useQuery } from '@tanstack/react-query'

import type { TaskListResponse } from '../types/api'
import { apiFetch } from './client'

export const recentTasksQueryOptions = queryOptions({
  queryKey: ['tasks', 'recent', { limit: 8, sort: 'created_at', order: 'desc' }],
  queryFn: ({ signal }) => apiFetch<TaskListResponse>('/api/tasks?limit=8&offset=0&sort=created_at&order=desc', signal),
  refetchInterval: 3_000,
  retry: 1,
  staleTime: 2_000,
})

export function useRecentTasks() {
  return useQuery(recentTasksQueryOptions)
}
