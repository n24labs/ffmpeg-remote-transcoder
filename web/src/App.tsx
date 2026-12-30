import { useMemo, useState } from 'react'
import type { DragEvent } from 'react'
import { basename } from './format'
import type { Task } from './types'
import { useTranscoder } from './hooks/useTranscoder'
import { ConfirmDialog } from './components/ConfirmDialog'
import { CreateTaskDialog } from './components/CreateTaskDialog'
import { TaskCard } from './components/TaskCard'
import { Badge, Button, Panel } from './components/ui'

const INFINITY_PATH =
  'M12 12C13.5 10.2 15.5 7.5 17.5 7.5C20 7.5 22 9.2 22 12C22 14.8 20 16.5 17.5 16.5C15.5 16.5 13.5 13.8 12 12C10.5 10.2 8.5 7.5 6.5 7.5C4 7.5 2 9.2 2 12C2 14.8 4 16.5 6.5 16.5C8.5 16.5 10.5 13.8 12 12Z'

type QueueItemProps = {
  task: Task
  dragging: boolean
  dragOver: boolean
  onDragStart: (taskId: string) => void
  onDragOver: (taskId: string) => void
  onDragLeave: (taskId: string) => void
  onDrop: (taskId: string) => void
  onDragEnd: () => void
  onDelete: (taskId: string) => void
}

function QueueItem({
  task,
  dragging,
  dragOver,
  onDragStart,
  onDragOver,
  onDragLeave,
  onDrop,
  onDragEnd,
  onDelete,
}: QueueItemProps) {
  const [confirming, setConfirming] = useState(false)

  const handleDragStart = (e: DragEvent<HTMLElement>) => {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', task.id)
    onDragStart(task.id)
  }

  return (
    <article
      draggable
      onDragStart={handleDragStart}
      onDragOver={(e) => {
        e.preventDefault()
        e.dataTransfer.dropEffect = 'move'
        onDragOver(task.id)
      }}
      onDragLeave={() => onDragLeave(task.id)}
      onDrop={(e) => {
        e.preventDefault()
        onDrop(task.id)
      }}
      onDragEnd={onDragEnd}
      className={`group rounded-md border bg-zinc-900/60 p-3 transition-colors ${
        dragging
          ? 'border-blue-500/60 opacity-40'
          : dragOver
            ? 'border-blue-500 bg-blue-950/30'
            : 'border-zinc-800'
      }`}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-1 items-start gap-2">
          <span
            className="mt-0.5 shrink-0 cursor-grab select-none text-sm leading-none tracking-tighter text-zinc-600 transition-colors group-hover:text-zinc-400 group-active:cursor-grabbing"
            title="Drag to reorder"
            aria-hidden="true"
          >
            ⋮⋮
          </span>
          <div className="min-w-0 flex-1">
            <div className="truncate text-sm font-medium text-zinc-100" title={task.inputPath}>
              {basename(task.inputPath)}
            </div>
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          {!confirming && (
            <button
              type="button"
              title="Remove from queue"
              aria-label="Remove from queue"
              className="flex h-6 w-6 cursor-pointer items-center justify-center rounded-md border border-red-500/40 bg-red-500/10 text-red-300 transition-colors hover:border-red-400/70 hover:bg-red-500/20 hover:text-red-200"
              onClick={() => setConfirming(true)}
            >
              <svg
                viewBox="0 0 16 16"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.8"
                className="h-3.5 w-3.5"
              >
                <path d="M4 4l8 8M12 4l-8 8" strokeLinecap="round" />
              </svg>
            </button>
          )}
        </div>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-1.5">
        <Badge color={task.templateType === 'folder' ? 'violet' : 'sky'}>
          {task.templateType.toUpperCase()}
        </Badge>
        <Badge color="zinc">
          {task.fileJobs.length} {task.fileJobs.length === 1 ? 'Job' : 'Jobs'}
        </Badge>
        {task.upload && <Badge color="amber">Upload</Badge>}
      </div>
      {confirming && (
        <div className="mt-2.5 flex items-center justify-between gap-2 rounded border border-red-900/50 bg-red-950/30 px-2 py-1.5">
          <span className="text-[11px] text-red-200/90">Remove from queue?</span>
          <div className="flex shrink-0 gap-1.5">
            <button
              type="button"
              className="cursor-pointer rounded bg-red-600 px-2 py-0.5 text-[11px] font-medium text-white transition-colors hover:bg-red-500"
              onClick={() => onDelete(task.id)}
            >
              Delete
            </button>
            <button
              type="button"
              className="cursor-pointer rounded px-2 py-0.5 text-[11px] text-zinc-300 transition-colors hover:bg-zinc-800"
              onClick={() => setConfirming(false)}
            >
              Keep
            </button>
          </div>
        </div>
      )}
    </article>
  )
}

function EmptyState({ text }: { text: string }) {
  return <div className="flex h-full min-h-32 items-center justify-center p-6 text-center text-sm text-zinc-600">{text}</div>
}

export default function App() {
  const {
    meta,
    tasks,
    loopState,
    connected,
    error,
    clearError,
    createTask,
    start,
    pause,
    cancel,
    clear,
    requeueFailedTasks,
    requeueFailedTask,
    reorderQueue,
    deleteTask,
  } = useTranscoder()
  const [dialogOpen, setDialogOpen] = useState(false)
  const [pendingConfirm, setPendingConfirm] = useState<'pause' | 'cancel' | null>(null)
  const [pendingRequeue, setPendingRequeue] = useState<
    { kind: 'all' } | { kind: 'task'; taskId: string } | null
  >(null)
  const [draggingId, setDraggingId] = useState<string | null>(null)
  const [dragOverId, setDragOverId] = useState<string | null>(null)

  const queued = useMemo(
    () =>
      tasks
        .filter((task) => task.status === 'queued')
        .sort(
          (a, b) =>
            a.queueOrder - b.queueOrder || a.createdAt - b.createdAt || a.id.localeCompare(b.id),
        ),
    [tasks],
  )
  const active = useMemo(
    () =>
      tasks
        .filter((task) => task.status !== 'queued')
        .sort((a, b) => a.createdAt - b.createdAt || a.id.localeCompare(b.id)),
    [tasks],
  )

  const hasRunningJob = tasks.some((task) =>
    task.fileJobs.some((job) => job.status === 'transcoding' || job.status === 'uploading'),
  )
  const hasRunningTask = active.some((task) => task.status === 'running')
  const canCancel = loopState === 'running' || hasRunningJob || hasRunningTask
  const canClear = active.some((task) => task.status === 'completed' || task.status === 'failed')
  const requeueableTasks = useMemo(
    () =>
      active.filter(
        (task) =>
          (task.status === 'completed' || task.status === 'failed') &&
          task.fileJobs.some((job) => job.status === 'failed'),
      ),
    [active],
  )
  const canRequeueFailed = requeueableTasks.length > 0
  const queueFlowing = loopState === 'running' && queued.length > 0
  const resetCompletedJobsOnCancel = meta?.resetCompletedJobsOnCancel ?? false
  const resetCompletedJobsOnRequeueFailed = meta?.resetCompletedJobsOnRequeueFailed ?? false
  const pendingRequeueTask =
    pendingRequeue?.kind === 'task'
      ? tasks.find((task) => task.id === pendingRequeue.taskId)
      : undefined

  const requestRequeueAll = () => {
    if (!canRequeueFailed) return
    if (resetCompletedJobsOnRequeueFailed) {
      setPendingRequeue({ kind: 'all' })
    } else {
      void requeueFailedTasks()
    }
  }

  const requestRequeueTask = (taskId: string) => {
    if (resetCompletedJobsOnRequeueFailed) {
      setPendingRequeue({ kind: 'task', taskId })
    } else {
      void requeueFailedTask(taskId)
    }
  }

  const resetDrag = () => {
    setDraggingId(null)
    setDragOverId(null)
  }

  const handleDrop = (targetId: string) => {
    const sourceId = draggingId
    resetDrag()
    if (!sourceId || sourceId === targetId) return
    const ids = queued.map((task) => task.id)
    const from = ids.indexOf(sourceId)
    const to = ids.indexOf(targetId)
    if (from < 0 || to < 0) return
    const next = [...ids]
    const [moved] = next.splice(from, 1)
    next.splice(to, 0, moved)
    void reorderQueue(next)
  }

  return (
    <div className="flex min-h-screen flex-col">
      <header className="sticky top-0 z-30 border-b border-zinc-800 bg-zinc-950/90 backdrop-blur">
        <div className="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-3 px-4 py-3">
          <div className="flex items-center gap-3">
            <h1 className="text-base font-semibold tracking-tight text-zinc-100">Transcoder</h1>
            <span className="flex items-center gap-1.5 text-[11px] text-zinc-500">
              <span
                className={`h-1.5 w-1.5 rounded-full ${
                  connected ? 'bg-emerald-500' : 'animate-pulse bg-amber-500'
                }`}
              />
              {connected ? 'Connected' : 'Reconnecting'}
            </span>
          </div>
        </div>
      </header>

      {error && (
        <div className="mx-auto mt-3 flex w-full max-w-[1440px] items-start gap-2 px-4">
          <div className="flex-1 whitespace-pre-wrap break-words rounded-md border border-red-900/60 bg-red-950/40 px-3 py-2 text-sm text-red-300">
            {error}
          </div>
          <button
            type="button"
            className="cursor-pointer rounded px-2 py-1 text-lg leading-none text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200"
            onClick={clearError}
            aria-label="Dismiss error"
          >
            ×
          </button>
        </div>
      )}

      <main className="mx-auto grid w-full max-w-[1440px] flex-1 grid-cols-1 gap-4 p-4 lg:grid-cols-[380px_minmax(0,1fr)]">
        <Panel
          title="Queue"
          count={queued.length}
          icon={
            loopState === 'running' ? (
              <span
                className="flex items-center"
                title={
                  queueFlowing
                    ? 'Add task loop running — waiting for new tasks'
                    : 'Add task loop running — queue is empty'
                }
                aria-label={
                  queueFlowing
                    ? 'Add task loop running — waiting for new tasks'
                    : 'Add task loop running — queue is empty'
                }
              >
                <svg
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  className="h-[18px] w-[18px]"
                >
                  <path
                    d={INFINITY_PATH}
                    pathLength={100}
                    className={queueFlowing ? 'text-sky-400/35' : 'text-sky-400/60'}
                  />
                  {queueFlowing && (
                    <path
                      d={INFINITY_PATH}
                      pathLength={100}
                      className="infinity-trace text-sky-300"
                    />
                  )}
                </svg>
              </span>
            ) : undefined
          }
          actions={
            <>
              <Button
                variant="blue"
                className="px-2.5 py-1 text-xs"
                onClick={() => setDialogOpen(true)}
              >
                New Task
              </Button>
              <Button
                variant="green"
                className="px-2.5 py-1 text-xs"
                disabled={loopState === 'running' || queued.length === 0}
                onClick={() => void start()}
              >
                Start
              </Button>
              <Button
                variant="orange"
                className="px-2.5 py-1 text-xs"
                disabled={loopState !== 'running'}
                onClick={() => setPendingConfirm('pause')}
              >
                Pause
              </Button>
            </>
          }
          className="lg:max-h-[calc(100vh-6.5rem)]"
        >
          {queued.length === 0 ? (
            <EmptyState text="Queue is empty. Create a task to get started." />
          ) : (
            <div className="space-y-2" onDragOver={(e) => e.preventDefault()}>
              {queued.map((task) => (
                <QueueItem
                  key={task.id}
                  task={task}
                  dragging={draggingId === task.id}
                  dragOver={dragOverId === task.id && draggingId !== task.id}
                  onDragStart={setDraggingId}
                  onDragOver={(id) => {
                    if (draggingId && draggingId !== id) setDragOverId(id)
                  }}
                  onDragLeave={(id) => setDragOverId((prev) => (prev === id ? null : prev))}
                  onDrop={handleDrop}
                  onDragEnd={resetDrag}
                  onDelete={(id) => void deleteTask(id)}
                />
              ))}
            </div>
          )}
        </Panel>

        <Panel
          title="Runner"
          count={active.length}
          icon={
            hasRunningTask || hasRunningJob ? (
              <span
                className="flex items-center text-emerald-400"
                title="Tasks running"
                aria-label="Tasks running"
              >
                <svg
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2"
                  className="h-4 w-4 animate-spin [animation-duration:2.5s]"
                >
                  <path d="M21 12a9 9 0 1 1-6.22-8.56" strokeLinecap="round" />
                </svg>
              </span>
            ) : undefined
          }
          actions={
            <>
              <Button
                variant="red"
                className="px-2.5 py-1 text-xs"
                disabled={!canCancel}
                onClick={() => setPendingConfirm('cancel')}
              >
                Cancel
              </Button>
              <Button
                variant="blue"
                className="px-2.5 py-1 text-xs"
                disabled={!canRequeueFailed}
                title="Move all failed tasks back to the queue"
                onClick={requestRequeueAll}
              >
                Requeue Failed
              </Button>
              <Button
                variant="gray"
                className="px-2.5 py-1 text-xs"
                disabled={!canClear}
                onClick={() => void clear()}
              >
                Clear
              </Button>
            </>
          }
          className="lg:max-h-[calc(100vh-6.5rem)]"
        >
          {active.length === 0 ? (
            <EmptyState text="Runner is empty." />
          ) : (
            <div className="space-y-3">
              {active.map((task) => (
                <TaskCard
                  key={task.id}
                  task={task}
                  onRequeueFailed={requestRequeueTask}
                />
              ))}
            </div>
          )}
        </Panel>
      </main>

      <CreateTaskDialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        meta={meta}
        onCreate={createTask}
      />
      {pendingConfirm === 'pause' && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setPendingConfirm(null)
          }}
          title="Pause the queue loop?"
          description={
            <>
              <p>
                The queue loop stops moving new tasks into Runner. Tasks already in Runner keep
                running to completion.
              </p>
            </>
          }
          confirmLabel="Pause"
          cancelLabel="Keep running"
          confirmVariant="orange"
          onConfirm={() => void pause()}
        />
      )}
      {pendingConfirm === 'cancel' && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setPendingConfirm(null)
          }}
          title="Cancel running tasks?"
          description={
            <>
              <p>
                This stops the queue loop and cancels all currently running tasks. Files produced by
                in-progress transcodes are deleted, and unfinished tasks return to the Queue.
              </p>
              {resetCompletedJobsOnCancel && (
                <p className="mt-2">
                  Completed jobs inside those tasks are also reset and their local outputs deleted.
                </p>
              )}
            </>
          }
          confirmLabel="Cancel tasks"
          cancelLabel="Keep running"
          confirmVariant="red"
          onConfirm={() => void cancel()}
        />
      )}
      {pendingRequeue && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setPendingRequeue(null)
          }}
          title={pendingRequeue.kind === 'all' ? 'Requeue failed tasks?' : 'Requeue failed task?'}
          description={
            <>
              <p>
                {pendingRequeue.kind === 'all'
                  ? `All ${requeueableTasks.length} failed task(s)`
                  : basename(pendingRequeueTask?.inputPath ?? '')}{' '}
                will return to the Queue; failed jobs are reset and their partial outputs deleted.
              </p>
              <p className="mt-2">
                Completed jobs are also reset and their local outputs deleted, so the{' '}
                {pendingRequeue.kind === 'all' ? 'tasks' : 'task'} will rerun from scratch.
              </p>
            </>
          }
          confirmLabel="Requeue Failed"
          cancelLabel="Cancel"
          confirmVariant="blue"
          onConfirm={() => {
            if (pendingRequeue.kind === 'all') {
              void requeueFailedTasks()
            } else {
              void requeueFailedTask(pendingRequeue.taskId)
            }
          }}
        />
      )}
    </div>
  )
}
