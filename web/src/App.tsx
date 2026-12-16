import { useMemo, useState } from 'react'
import { basename } from './format'
import type { Task } from './types'
import { useTranscoder } from './hooks/useTranscoder'
import { CreateTaskDialog } from './components/CreateTaskDialog'
import { TaskCard } from './components/TaskCard'
import { Badge, Button, Panel } from './components/ui'

function QueueItem({ task }: { task: Task }) {
  return (
    <article className="rounded-md border border-zinc-800 bg-zinc-900/60 p-3">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-medium text-zinc-100" title={task.inputPath}>
            {basename(task.inputPath)}
          </div>
          <div className="mt-0.5 truncate text-[11px] text-zinc-500" title={task.inputPath}>
            {task.inputPath}
          </div>
        </div>
        <Badge color="zinc">Queued</Badge>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-1.5">
        <Badge color="zinc">{task.template}</Badge>
        <Badge color={task.templateType === 'folder' ? 'violet' : 'sky'}>{task.templateType}</Badge>
        <Badge color="zinc">
          {task.fileJobs.length} {task.fileJobs.length === 1 ? 'file' : 'files'}
        </Badge>
        {task.upload && <Badge color="amber">Upload</Badge>}
      </div>
      <div className="mt-2 truncate text-[11px] text-zinc-500" title={task.outputDir}>
        Output: {task.outputDir}
      </div>
    </article>
  )
}

function EmptyState({ text }: { text: string }) {
  return <div className="flex h-full min-h-32 items-center justify-center p-6 text-center text-sm text-zinc-600">{text}</div>
}

export default function App() {
  const { meta, tasks, started, connected, error, clearError, createTask, start, cancel, clear } = useTranscoder()
  const [dialogOpen, setDialogOpen] = useState(false)

  const queued = useMemo(
    () =>
      tasks
        .filter((task) => task.status === 'queued')
        .sort((a, b) => a.createdAt - b.createdAt || a.id.localeCompare(b.id)),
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
  const canClear = active.some((task) => task.status === 'completed' || task.status === 'failed')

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
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="blue" onClick={() => setDialogOpen(true)}>
              New Task
            </Button>
            <Button
              variant="green"
              disabled={started || queued.length === 0}
              onClick={() => void start()}
            >
              Start
            </Button>
            <Button
              variant="red"
              disabled={!started && !hasRunningJob}
              onClick={() => void cancel()}
            >
              Cancel
            </Button>
            <Button variant="amber" disabled={!canClear} onClick={() => void clear()}>
              Clear
            </Button>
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

      <main className="mx-auto grid w-full max-w-[1440px] flex-1 grid-cols-1 gap-4 p-4 lg:grid-cols-[340px_minmax(0,1fr)]">
        <Panel title="Queue" count={queued.length} className="lg:max-h-[calc(100vh-6.5rem)]">
          {queued.length === 0 ? (
            <EmptyState text="Queue is empty. Create a task to get started." />
          ) : (
            <div className="space-y-2">
              {queued.map((task) => (
                <QueueItem key={task.id} task={task} />
              ))}
            </div>
          )}
        </Panel>

        <Panel title="Active Tasks" count={active.length} className="lg:max-h-[calc(100vh-6.5rem)]">
          {active.length === 0 ? (
            <EmptyState text="No active tasks." />
          ) : (
            <div className="space-y-3">
              {active.map((task) => (
                <TaskCard key={task.id} task={task} />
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
    </div>
  )
}
