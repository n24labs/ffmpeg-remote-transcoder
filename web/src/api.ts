import type { BrowseResponse, ClearScope, CreateTaskPayload, Meta, SnapshotMsg, Task } from './types'

declare global {
  interface Window {
    __BASE_PATH__?: string
  }
}

export const basePath = (() => {
  const p = window.__BASE_PATH__ || '/'
  return p.endsWith('/') ? p : `${p}/`
})()

export function apiUrl(path: string): string {
  return `${basePath.replace(/\/$/, '')}${path}`
}

export function wsUrl(): string {
  const url = new URL(`${basePath}api/ws`, window.location.origin)
  url.protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  return url.toString()
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(apiUrl(path), {
    ...init,
    headers: {
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...(init?.headers || {}),
    },
  })
  if (!res.ok) {
    let message = res.statusText || `HTTP ${res.status}`
    try {
      const data = (await res.json()) as { error?: string }
      if (data.error) message = data.error
    } catch {
      // ignore non-json error body
    }
    throw new Error(message)
  }
  return (await res.json()) as T
}

export const api = {
  meta: () => request<Meta>('/api/meta'),
  tasks: () => request<SnapshotMsg>('/api/tasks'),
  createTask: (payload: CreateTaskPayload) =>
    request<Task>('/api/tasks', { method: 'POST', body: JSON.stringify(payload) }),
  start: () => request<{ ok: boolean }>('/api/start', { method: 'POST' }),
  pause: () => request<{ ok: boolean }>('/api/pause', { method: 'POST' }),
  cancel: () => request<{ ok: boolean }>('/api/cancel', { method: 'POST' }),
  clear: (scope: ClearScope = 'all') =>
    request<{ ok: boolean; cleared: number }>('/api/clear', {
      method: 'POST',
      body: JSON.stringify({ scope }),
    }),
  requeueFailedTasks: () => request<{ ok: boolean }>('/api/requeue-failed', { method: 'POST' }),
  requeueFailedTask: (taskId: string) =>
    request<{ ok: boolean }>(`/api/tasks/${encodeURIComponent(taskId)}/requeue-failed`, {
      method: 'POST',
    }),
  reorderQueue: (taskIds: string[]) =>
    request<{ ok: boolean }>('/api/queue/reorder', { method: 'POST', body: JSON.stringify({ taskIds }) }),
  deleteTask: (taskId: string) =>
    request<{ ok: boolean }>(`/api/tasks/${encodeURIComponent(taskId)}`, { method: 'DELETE' }),
  browse: (path: string) => request<BrowseResponse>(`/api/browse?path=${encodeURIComponent(path)}`),
}
