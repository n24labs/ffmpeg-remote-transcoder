import { Fragment, useEffect, useRef, useState } from 'react'
import { basename, formatPercent, formatSpeed, formatTime } from '../format'
import type { FileJob, JobStatus, Task, TaskStatus } from '../types'
import { Badge, Button, ProgressBar } from './ui'

const jobStatusLabel: Record<JobStatus, string> = {
  queued: 'Queued',
  transcode_pending: 'Transcode Pending',
  transcoding: 'Transcoding',
  upload_pending: 'Upload Pending',
  uploading: 'Uploading',
  completed: 'Completed',
  failed: 'Failed',
}

const jobStatusColor: Record<JobStatus, 'zinc' | 'sky' | 'emerald' | 'red' | 'violet'> = {
  queued: 'zinc',
  transcode_pending: 'zinc',
  transcoding: 'sky',
  upload_pending: 'violet',
  uploading: 'violet',
  completed: 'emerald',
  failed: 'red',
}

const taskStatusLabel: Record<TaskStatus, string> = {
  queued: 'Queued',
  running: 'Running',
  completed: 'Completed',
  failed: 'Failed',
}

const taskStatusColor: Record<TaskStatus, 'zinc' | 'sky' | 'emerald' | 'red'> = {
  queued: 'zinc',
  running: 'sky',
  completed: 'emerald',
  failed: 'red',
}

async function copyToClipboard(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    // fall through to the legacy copy path
  }
  try {
    const textarea = document.createElement('textarea')
    textarea.value = text
    textarea.setAttribute('readonly', '')
    textarea.style.position = 'fixed'
    textarea.style.top = '-9999px'
    textarea.style.opacity = '0'
    document.body.appendChild(textarea)
    textarea.focus()
    textarea.select()
    const ok = document.execCommand('copy')
    textarea.remove()
    return ok
  } catch {
    return false
  }
}

function CopyButton({ value, label }: { value: string; label: string }) {
  const [copied, setCopied] = useState(false)
  const timerRef = useRef<number | null>(null)
  useEffect(
    () => () => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current)
    },
    [],
  )

  const handleCopy = async () => {
    const ok = await copyToClipboard(value)
    if (!ok) return
    setCopied(true)
    if (timerRef.current !== null) window.clearTimeout(timerRef.current)
    timerRef.current = window.setTimeout(() => setCopied(false), 1500)
  }

  return (
    <button
      type="button"
      title={copied ? 'Copied' : `Copy ${label}`}
      aria-label={copied ? 'Copied' : `Copy ${label}`}
      onClick={() => void handleCopy()}
      className={`flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded border transition-colors ${
        copied
          ? 'border-emerald-500/50 bg-emerald-500/10 text-emerald-300'
          : 'border-zinc-700 bg-zinc-900 text-zinc-400 hover:border-zinc-600 hover:bg-zinc-800 hover:text-zinc-100'
      }`}
    >
      {copied ? (
        <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.8" className="h-3.5 w-3.5">
          <path d="M3.5 8.5l3 3 6-6" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      ) : (
        <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.4" className="h-3.5 w-3.5">
          <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
          <path
            d="M5.5 10.5H4A1.5 1.5 0 0 1 2.5 9V4A1.5 1.5 0 0 1 4 2.5h5A1.5 1.5 0 0 1 10.5 4v1.5"
            strokeLinecap="round"
          />
        </svg>
      )}
    </button>
  )
}

function FilePathRow({ label, value, copyLabel }: { label: string; value: string; copyLabel: string }) {
  return (
    <div className="flex items-start gap-2">
      <span className="w-[78px] shrink-0 font-sans text-xs font-medium leading-relaxed text-zinc-400">
        {label}
      </span>
      <span
        className="min-w-0 flex-1 break-all font-mono text-xs leading-relaxed text-zinc-100"
        title={value}
      >
        {value}
      </span>
      <CopyButton value={value} label={copyLabel} />
    </div>
  )
}

function TaskMeta({ task }: { task: Task }) {
  const isFile = task.templateType === 'file'
  const outputPath = isFile ? (task.fileJobs[0]?.outputPath ?? task.outputDir) : task.outputDir
  const rows = [
    { label: 'Template', value: task.template, copy: false },
    { label: isFile ? 'Input File' : 'Input Folder', value: task.inputPath, copy: true },
    { label: isFile ? 'Output File' : 'Output Folder', value: outputPath, copy: true },
  ]

  return (
    <div className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-start gap-x-2 gap-y-2 rounded-md border border-zinc-800 bg-zinc-950/40 px-3 py-2.5">
      {rows.map((row) => (
        <Fragment key={row.label}>
          <span className="whitespace-nowrap text-right font-mono text-[11px] leading-relaxed text-sky-300">
            {row.label}:
          </span>
          <span
            className="min-w-0 break-all font-mono text-[11px] leading-relaxed text-zinc-100"
            title={row.value}
          >
            {row.value || '—'}
          </span>
          {row.copy ? <CopyButton value={row.value} label={row.label.toLowerCase()} /> : <span />}
        </Fragment>
      ))}
    </div>
  )
}

function JobRow({ job, upload, folderMode }: { job: FileJob; upload: boolean; folderMode: boolean }) {
  const uploadValue = job.uploadProgress ?? 0
  const uploadColor = job.status === 'failed' ? 'red' : job.status === 'uploading' ? 'sky' : 'emerald'

  return (
    <div className="rounded-md border border-zinc-800/80 bg-zinc-950/50 px-3 py-2.5">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-medium text-zinc-100" title={job.inputPath}>
            {basename(job.inputPath)}
          </div>
          {folderMode && (
            <div className="mt-2.5 space-y-1.5 rounded-md border border-zinc-800/70 bg-zinc-900/40 px-2.5 py-2">
              <FilePathRow label="Input File:" value={job.inputPath} copyLabel="input file" />
              <FilePathRow label="Output File:" value={job.outputPath} copyLabel="output file" />
            </div>
          )}
        </div>
        <Badge color={jobStatusColor[job.status]}>{jobStatusLabel[job.status]}</Badge>
      </div>

      {job.status === 'queued' || job.status === 'transcode_pending' ? (
        <div className="mt-2 text-xs text-zinc-500">
          {job.status === 'queued' ? 'Waiting in queue' : 'Waiting to transcode'}
        </div>
      ) : (
        <div className="mt-2.5 space-y-3">
          <div className="space-y-1.5">
            <div className="flex flex-wrap items-baseline gap-x-2.5 gap-y-1">
              <span className="font-mono text-[10px] font-bold uppercase tracking-[0.2em] text-sky-300">
                Transcode
              </span>
              <div className="font-mono text-[11px] leading-relaxed text-zinc-400">
                <span>Progress: {formatPercent(job.progress)}</span>
                <span className="mx-1.5 text-zinc-600">|</span>
                <span>Speed: {formatSpeed(job.speed)}</span>
                <span className="mx-1.5 text-zinc-600">|</span>
                <span>Elapsed: {formatTime(job.elapsed)}</span>
                <span className="mx-1.5 text-zinc-600">|</span>
                <span>ETA: {formatTime(job.eta)}</span>
              </div>
            </div>
            <div className="flex w-full max-w-sm items-center gap-2">
              <ProgressBar
                value={job.progress}
                color={job.status === 'failed' ? 'red' : job.status === 'uploading' ? 'sky' : 'emerald'}
                className="flex-1"
              />
              <span className="w-16 text-right font-mono text-xs text-zinc-400">
                {formatPercent(job.progress)}
              </span>
            </div>
          </div>

          {upload && (
            <div className="space-y-1.5">
              <div className="flex flex-wrap items-baseline gap-x-2.5 gap-y-1">
                <span className="font-sans text-[10px] font-semibold uppercase tracking-[0.14em] text-violet-300">
                  Upload
                </span>
                <div className="font-mono text-[11px] leading-relaxed text-zinc-400">
                  <span>Elapsed: {formatTime(job.uploadElapsed)}</span>
                </div>
              </div>
              <div className="flex w-full max-w-sm items-center gap-2">
                <ProgressBar value={uploadValue} color={uploadColor} className="flex-1" />
                <span className="w-16 text-right font-mono text-xs text-zinc-400">
                  {job.uploadProgress == null ? 'Pending' : formatPercent(job.uploadProgress)}
                </span>
              </div>
            </div>
          )}
        </div>
      )}

      {job.error && (
        <pre className="mt-2 max-h-36 overflow-y-auto whitespace-pre-wrap break-words rounded border border-red-900/60 bg-red-950/40 px-2 py-1.5 font-mono text-[11px] leading-relaxed text-red-300">
          {job.error}
        </pre>
      )}
      {job.command && (
        <div className="mt-2 rounded border border-zinc-800 bg-zinc-950/70">
          <div className="flex items-center justify-between gap-2 border-b border-zinc-800/80 px-2 py-1">
            <span className="font-mono text-[10px] font-semibold uppercase tracking-wider text-zinc-500">
              Command
            </span>
            <CopyButton value={job.command} label="command" />
          </div>
          <pre className="max-h-40 overflow-y-auto whitespace-pre-wrap break-all px-2 py-1.5 font-mono text-[11px] leading-relaxed text-zinc-300">
            {job.command}
          </pre>
        </div>
      )}
    </div>
  )
}

export function TaskCard({
  task,
  onRequeueFailed,
}: {
  task: Task
  onRequeueFailed?: (taskId: string) => void
}) {
  const [expandedOverride, setExpandedOverride] = useState<boolean | null>(null)
  const expanded = expandedOverride ?? task.status !== 'completed'
  const completedCount = task.fileJobs.filter((job) => job.status === 'completed').length
  const canRequeueFailed =
    (task.status === 'completed' || task.status === 'failed') &&
    task.fileJobs.some((job) => job.status === 'failed')

  const avgProgress =
    task.fileJobs.length > 0
      ? task.fileJobs.reduce(
          (sum, job) =>
            sum + (job.status === 'queued' || job.status === 'transcode_pending' ? 0 : job.progress),
          0,
        ) / task.fileJobs.length
      : 0

  return (
    <article className="rounded-lg border border-zinc-800 bg-zinc-900/60 p-3.5">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <span className="truncate text-sm font-semibold text-zinc-100" title={task.inputPath}>
              {basename(task.inputPath)}
            </span>
            <Badge color={task.templateType === 'folder' ? 'violet' : 'sky'}>
              {task.templateType.toUpperCase()}
            </Badge>
            {task.upload && <Badge color="amber">Upload</Badge>}
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          {canRequeueFailed && onRequeueFailed && (
            <Button
              variant="blue"
              className="px-2.5 py-1 text-xs"
              title="Move failed jobs back to the queue"
              onClick={() => onRequeueFailed(task.id)}
            >
              Requeue Failed
            </Button>
          )}
          <Badge color={taskStatusColor[task.status]}>{taskStatusLabel[task.status]}</Badge>
        </div>
      </div>

      <div className="mt-2.5 flex items-center gap-2">
        <ProgressBar
          value={task.status === 'completed' ? 100 : avgProgress}
          color={task.status === 'failed' ? 'red' : task.status === 'completed' ? 'emerald' : 'sky'}
          className="flex-1"
        />
        <span className="w-16 text-right font-mono text-[11px] text-zinc-400">
          {task.status === 'completed' ? '100.00%' : formatPercent(avgProgress)}
        </span>
      </div>

      {task.error && (
        <pre className="mt-2.5 max-h-40 overflow-y-auto whitespace-pre-wrap break-words rounded border border-red-900/60 bg-red-950/40 px-2.5 py-2 font-mono text-[11px] leading-relaxed text-red-300">
          {task.error}
        </pre>
      )}

      <div className="mt-3">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpandedOverride(!expanded)}
          className="group flex w-full cursor-pointer items-center justify-between gap-3 rounded-md border border-zinc-800 bg-zinc-950/40 px-2.5 py-1.5 text-left text-[11px] text-zinc-400 transition-colors hover:border-zinc-600 hover:bg-zinc-800/60"
        >
          <span className="flex min-w-0 items-center gap-2">
            <span className="font-semibold uppercase tracking-wider text-zinc-300">Jobs</span>
            <span className="rounded bg-zinc-800/80 px-1.5 py-0.5 font-mono text-xs font-semibold leading-none text-zinc-100">
              {completedCount}/{task.fileJobs.length}
            </span>
          </span>
          <span className="inline-flex shrink-0 items-center gap-1.5 rounded-md border border-blue-500/40 bg-blue-500/10 px-2.5 py-1 text-[11px] font-semibold text-blue-300 transition-colors group-hover:border-blue-400/70 group-hover:bg-blue-500/20 group-hover:text-blue-200">
            <span>{expanded ? 'Hide' : 'Show'}</span>
            <svg
              viewBox="0 0 16 16"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.8"
              className={`h-3 w-3 transition-transform ${expanded ? 'rotate-180' : ''}`}
            >
              <path d="M4 6l4 4 4-4" strokeLinecap="round" strokeLinejoin="round" />
            </svg>
          </span>
        </button>
        {expanded && (
          <div className="mt-2 space-y-2">
            <TaskMeta task={task} />
            {task.fileJobs.map((job) => (
              <JobRow
                key={job.id}
                job={job}
                upload={task.upload}
                folderMode={task.templateType === 'folder'}
              />
            ))}
          </div>
        )}
      </div>
    </article>
  )
}
