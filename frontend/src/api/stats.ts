import { queryOptions, useQuery } from '@tanstack/react-query'
import { apiFetch } from './client'
import type { SystemStatsResponse } from '../types/api'

export const statsQueryOptions = queryOptions({
  queryKey: ['system-stats'],
  queryFn: ({ signal }) => apiFetch<SystemStatsResponse>('/api/stats', signal),
  refetchInterval: 3_000,
  retry: 1,
  staleTime: 2_000,
})

export function useSystemStats() { return useQuery(statsQueryOptions) }
