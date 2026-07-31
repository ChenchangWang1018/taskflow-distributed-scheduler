export type TaskStatus = 'PENDING' | 'RUNNING' | 'RETRYING' | 'SUCCEEDED' | 'FAILED' | 'CANCELLED'
export type WorkerStatus = 'ACTIVE' | 'STOPPED' | 'OFFLINE'
export type AttemptStatus = 'RUNNING' | 'SUCCEEDED' | 'FAILED' | 'TIMED_OUT' | 'ABANDONED' | 'CANCELLED'
export type Status = TaskStatus | WorkerStatus | AttemptStatus

export interface SystemStatsResponse {
  tasks: { total: number; pending: number; running: number; retrying: number; succeeded: number; failed: number; cancelled: number }
  workers: { total: number; active: number; stopped: number; offline: number }
  recent: { succeeded_last_24h: number; failed_last_24h: number }
  generated_at: string
}

export interface Task {
  id: string
  type: string
  payload: unknown
  status: TaskStatus
  error_message: string | null
  created_at: string
  updated_at: string
  started_at: string | null
  completed_at: string | null
  attempt_count: number
  max_retries: number
  next_attempt_at: string | null
  worker_id: string | null
  timeout_seconds: number
  cancellation_requested_at: string | null
}

export interface Worker {
  id: string
  hostname: string
  status: WorkerStatus
  started_at: string
  last_seen: string
  created_at: string
  running_task_count: number
}

export interface Pagination {
  limit: number
  offset: number
  total: number
}

export interface ListFilters {
  status: string | null
  type?: string | null
  sort: string
  order: string
}

export interface TaskListResponse {
  items: Task[]
  pagination: Pagination
  filters: ListFilters
}

export interface WorkerListResponse {
  items: Worker[]
  pagination: Pagination
  filters: ListFilters
}

export interface StructuredError { error?: { code?: string; message?: string; details?: Record<string, string> } }
