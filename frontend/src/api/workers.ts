import { queryOptions, useQuery } from '@tanstack/react-query'

import type { WorkerListResponse } from '../types/api'
import { apiFetch } from './client'

export const workersSummaryQueryOptions = queryOptions({
  queryKey: ['workers', 'summary', { limit: 100, sort: 'last_seen', order: 'desc' }],
  queryFn: ({ signal }) => apiFetch<WorkerListResponse>('/api/workers?limit=100&offset=0&sort=last_seen&order=desc', signal),
  refetchInterval: 5_000,
  retry: 1,
  staleTime: 4_000,
})

export function useWorkersSummary() {
  return useQuery(workersSummaryQueryOptions)
}
