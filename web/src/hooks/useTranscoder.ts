import { useCallback, useEffect, useRef, useState } from 'react'
import { api, wsUrl } from '../api'
import type { CreateTaskPayload, Meta, Task, WsMessage } from '../types'

export function useTranscoder() {
  const [meta, setMeta] = useState<Meta | null>(null)
  const [tasks, setTasks] = useState<Task[]>([])
  const [started, setStarted] = useState(false)
  const [connected, setConnected] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const wsRef = useRef<WebSocket | null>(null)
  const closedRef = useRef(false)
  const reconnectTimer = useRef<number | null>(null)

  const upsertTask = useCallback((task: Task) => {
    setTasks((prev) => {
      const index = prev.findIndex((item) => item.id === task.id)
      if (index >= 0) {
        const next = [...prev]
        next[index] = task
        return next
      }
      return [...prev, task]
    })
  }, [])

  useEffect(() => {
    closedRef.current = false
    api.meta().then(setMeta).catch((err: Error) => setError(err.message))
    api
      .tasks()
      .then((snapshot) => {
        setTasks(snapshot.tasks ?? [])
        setStarted(snapshot.started)
      })
      .catch((err: Error) => setError(err.message))

    const connect = () => {
      if (closedRef.current) return
      const ws = new WebSocket(wsUrl())
      wsRef.current = ws
      ws.onopen = () => setConnected(true)
      ws.onmessage = (event) => {
        try {
          const msg = JSON.parse(event.data as string) as WsMessage
          switch (msg.type) {
            case 'snapshot':
              setTasks(msg.tasks ?? [])
              setStarted(msg.started)
              break
            case 'task_updated':
              upsertTask(msg.task)
              break
            case 'task_removed':
              setTasks((prev) => prev.filter((task) => task.id !== msg.taskId))
              break
            case 'runtime':
              setStarted(msg.started)
              break
          }
        } catch (err) {
          console.error('invalid websocket message', err)
        }
      }
      ws.onclose = () => {
        setConnected(false)
        wsRef.current = null
        if (!closedRef.current) {
          reconnectTimer.current = window.setTimeout(connect, 1500)
        }
      }
      ws.onerror = () => {
        ws.close()
      }
    }
    connect()

    return () => {
      closedRef.current = true
      if (reconnectTimer.current != null) window.clearTimeout(reconnectTimer.current)
      wsRef.current?.close()
    }
  }, [upsertTask])

  const runAction = useCallback(async (action: () => Promise<unknown>) => {
    setError(null)
    try {
      await action()
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    }
  }, [])

  const createTask = useCallback(
    async (payload: CreateTaskPayload) => {
      const task = await api.createTask(payload)
      upsertTask(task)
    },
    [upsertTask],
  )

  const start = useCallback(() => runAction(() => api.start()), [runAction])
  const cancel = useCallback(() => runAction(() => api.cancel()), [runAction])
  const clear = useCallback(() => runAction(() => api.clear()), [runAction])

  return {
    meta,
    tasks,
    started,
    connected,
    error,
    clearError: () => setError(null),
    createTask,
    start,
    cancel,
    clear,
  }
}
