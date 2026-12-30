export type TemplateInfo = {
  name: string
  type: 'folder' | 'file'
  outfileSuffix: string
  inputSuffixFilter: string[]
}

export type Meta = {
  templates: TemplateInfo[]
  uploadEnabled: boolean
  initialSelectPath: string
  resetCompletedJobsOnCancel: boolean
  resetCompletedJobsOnRequeueFailed: boolean
}

export type LoopState = 'idle' | 'running' | 'paused'
export type ClearScope = 'all' | 'completed'
export type JobStatus =
  | 'queued'
  | 'transcode_pending'
  | 'transcoding'
  | 'upload_pending'
  | 'uploading'
  | 'completed'
  | 'failed'
export type TaskStatus = 'queued' | 'running' | 'completed' | 'failed'

export type FileJob = {
  id: string
  inputPath: string
  outputPath: string
  status: JobStatus
  error?: string
  command?: string
  duration: number
  progress: number
  speed: number
  elapsed: number
  eta?: number | null
  uploadProgress?: number | null
  uploadElapsed: number
  startedAt?: number | null
  finishedAt?: number | null
}

export type Task = {
  id: string
  template: string
  templateType: 'folder' | 'file'
  inputPath: string
  outputDir: string
  upload: boolean
  status: TaskStatus
  error?: string
  queueOrder: number
  createdAt: number
  startedAt?: number | null
  finishedAt?: number | null
  fileJobs: FileJob[]
}

export type SnapshotMsg = { type: 'snapshot'; tasks: Task[]; state: LoopState }
export type TaskUpdatedMsg = { type: 'task_updated'; task: Task }
export type TaskRemovedMsg = { type: 'task_removed'; taskId: string }
export type RuntimeMsg = { type: 'runtime'; state: LoopState }
export type QueueReorderedMsg = { type: 'queue_reordered'; taskIds: string[] }
export type WsMessage = SnapshotMsg | TaskUpdatedMsg | TaskRemovedMsg | RuntimeMsg | QueueReorderedMsg

export type BrowseEntry = {
  name: string
  path: string
  isDir: boolean
  size: number
  ext?: string
}

export type BrowseResponse = {
  path: string
  parent: string
  entries: BrowseEntry[]
}

export type CreateTaskPayload = {
  template: string
  inputPath: string
  outputDir: string
  upload: boolean
}
