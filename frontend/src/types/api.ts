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

export interface StructuredError { error?: { code?: string; message?: string; details?: Record<string, string> } }
