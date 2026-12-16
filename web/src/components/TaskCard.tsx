import { useState } from 'react'
import { basename, formatPercent, formatSpeed, formatTime } from '../format'
import type { FileJob, JobStatus, Task, TaskStatus } from '../types'
import { Badge, ProgressBar } from './ui'

const jobStatusLabel: Record<JobStatus, string> = {
  queued: 'Queued',
  transcoding: 'Transcoding',
  uploading: 'Uploading',
  completed: 'Completed',
  failed: 'Failed',
}

const jobStatusColor: Record<JobStatus, 'zinc' | 'sky' | 'emerald' | 'red' | 'violet'> = {
  queued: 'zinc',
  transcoding: 'sky',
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

function JobRow({ job, upload }: { job: FileJob; upload: boolean }) {
  const uploadValue = job.uploadProgress ?? 0
  const uploadColor = job.status === 'failed' ? 'red' : job.status === 'uploading' ? 'sky' : 'emerald'

  return (
    <div className="rounded-md border border-zinc-800/80 bg-zinc-950/50 px-3 py-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-medium text-zinc-100" title={job.inputPath}>
            {basename(job.inputPath)}
          </div>
          <div className="truncate text-[11px] text-zinc-500" title={job.inputPath}>
            {job.inputPath}
          </div>
        </div>
        <Badge color={jobStatusColor[job.status]}>{jobStatusLabel[job.status]}</Badge>
      </div>

      {job.status === 'queued' ? (
        <div className="mt-2 text-xs text-zinc-500">Waiting in queue</div>
      ) : (
        <div className="mt-2.5 space-y-3">
          <div className="space-y-1.5">
            <div className="text-[10px] font-semibold uppercase tracking-wider text-zinc-400">
              Transcode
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

          {upload && (
            <div className="space-y-1.5">
              <div className="text-[10px] font-semibold uppercase tracking-wider text-zinc-400">
                Upload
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
    </div>
  )
}

function summarizeJobs(jobs: FileJob[]): string {
  const counts: Record<JobStatus, number> = {
    queued: 0,
    transcoding: 0,
    uploading: 0,
    completed: 0,
    failed: 0,
  }
  for (const job of jobs) counts[job.status]++
  const parts: string[] = []
  if (counts.completed) parts.push(`${counts.completed} completed`)
  if (counts.transcoding) parts.push(`${counts.transcoding} transcoding`)
  if (counts.uploading) parts.push(`${counts.uploading} uploading`)
  if (counts.queued) parts.push(`${counts.queued} queued`)
  if (counts.failed) parts.push(`${counts.failed} failed`)
  return parts.join(' · ')
}

export function TaskCard({ task }: { task: Task }) {
  const [expandedOverride, setExpandedOverride] = useState<boolean | null>(null)
  const expanded = expandedOverride ?? task.status !== 'completed'

  const avgProgress =
    task.fileJobs.length > 0
      ? task.fileJobs.reduce((sum, job) => sum + (job.status === 'queued' ? 0 : job.progress), 0) /
        task.fileJobs.length
      : 0

  return (
    <article className="rounded-lg border border-zinc-800 bg-zinc-900/60 p-3.5">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <span className="truncate text-sm font-semibold text-zinc-100" title={task.inputPath}>
              {basename(task.inputPath)}
            </span>
            <Badge color="zinc">{task.template}</Badge>
            <Badge color={task.templateType === 'folder' ? 'violet' : 'sky'}>
              {task.templateType}
            </Badge>
            {task.upload && <Badge color="amber">Upload</Badge>}
          </div>
          <div className="mt-1 truncate text-[11px] text-zinc-500" title={`${task.inputPath} → ${task.outputDir}`}>
            {task.inputPath} → {task.outputDir}
          </div>
        </div>
        <Badge color={taskStatusColor[task.status]}>{taskStatusLabel[task.status]}</Badge>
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
          className="flex w-full cursor-pointer items-center justify-between gap-3 rounded-md border border-zinc-800 bg-zinc-950/40 px-2.5 py-1.5 text-left text-[11px] text-zinc-400 transition-colors hover:border-zinc-700 hover:bg-zinc-800/50 hover:text-zinc-200"
        >
          <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
            <span className="font-semibold uppercase tracking-wider">File Jobs</span>
            <span className="text-zinc-500">({task.fileJobs.length})</span>
            <span className="truncate text-zinc-500">{summarizeJobs(task.fileJobs)}</span>
          </span>
          <span className="flex shrink-0 items-center gap-1.5 text-zinc-500">
            <span>{expanded ? 'Hide' : 'Show'}</span>
            <span
              className={`inline-block text-[10px] transition-transform ${
                expanded ? 'rotate-90' : ''
              }`}
            >
              ▸
            </span>
          </span>
        </button>
        {expanded && (
          <div className="mt-2 space-y-2">
            {task.fileJobs.map((job) => (
              <JobRow key={job.id} job={job} upload={task.upload} />
            ))}
          </div>
        )}
      </div>
    </article>
  )
}
