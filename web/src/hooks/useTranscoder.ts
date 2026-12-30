import { useCallback, useEffect, useRef, useState } from 'react'
import { api, wsUrl } from '../api'
import type { ClearScope, CreateTaskPayload, LoopState, Meta, Task, WsMessage } from '../types'

export function useTranscoder() {
  const [meta, setMeta] = useState<Meta | null>(null)
  const [tasks, setTasks] = useState<Task[]>([])
  const [loopState, setLoopState] = useState<LoopState>('idle')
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
        setLoopState(snapshot.state)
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
              setLoopState(msg.state)
              break
            case 'task_updated':
              upsertTask(msg.task)
              break
            case 'task_removed':
              setTasks((prev) => prev.filter((task) => task.id !== msg.taskId))
              break
            case 'runtime':
              setLoopState(msg.state)
              break
            case 'queue_reordered':
              setTasks((prev) =>
                prev.map((task) => {
                  const index = msg.taskIds.indexOf(task.id)
                  return index >= 0 ? { ...task, queueOrder: index + 1 } : task
                }),
              )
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
  const pause = useCallback(() => runAction(() => api.pause()), [runAction])
  const cancel = useCallback(() => runAction(() => api.cancel()), [runAction])
  const clear = useCallback(
    (scope: ClearScope = 'all') => runAction(() => api.clear(scope)),
    [runAction],
  )
  const requeueFailedTasks = useCallback(
    () => runAction(() => api.requeueFailedTasks()),
    [runAction],
  )
  const requeueFailedTask = useCallback(
    (taskId: string) => runAction(() => api.requeueFailedTask(taskId)),
    [runAction],
  )

  const reorderQueue = useCallback(async (taskIds: string[]) => {
    setError(null)
    setTasks((prev) =>
      prev.map((task) => {
        const index = taskIds.indexOf(task.id)
        return index >= 0 ? { ...task, queueOrder: index + 1 } : task
      }),
    )
    try {
      await api.reorderQueue(taskIds)
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
      try {
        const snapshot = await api.tasks()
        setTasks(snapshot.tasks ?? [])
        setLoopState(snapshot.state)
      } catch {
        // keep current state; the next websocket event or refresh will resync
      }
    }
  }, [])

  const deleteTask = useCallback(async (taskId: string) => {
    setError(null)
    try {
      await api.deleteTask(taskId)
      setTasks((prev) => prev.filter((task) => task.id !== taskId))
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    }
  }, [])

  return {
    meta,
    tasks,
    loopState,
    connected,
    error,
    clearError: () => setError(null),
    createTask,
    start,
    pause,
    cancel,
    clear,
    requeueFailedTasks,
    requeueFailedTask,
    reorderQueue,
    deleteTask,
  }
}
