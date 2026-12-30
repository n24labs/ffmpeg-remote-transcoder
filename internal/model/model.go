package model

import "slices"

const (
	TaskQueued    = "queued"
	TaskRunning   = "running"
	TaskCompleted = "completed"
	TaskFailed    = "failed"

	JobQueued           = "queued"
	JobTranscodePending = "transcode_pending"
	JobTranscoding      = "transcoding"
	JobUploadPending    = "upload_pending"
	JobUploading        = "uploading"
	JobCompleted        = "completed"
	JobFailed           = "failed"
)

type Task struct {
	ID           string     `json:"id"`
	Template     string     `json:"template"`
	TemplateType string     `json:"templateType"`
	InputPath    string     `json:"inputPath"`
	OutputDir    string     `json:"outputDir"`
	Upload       bool       `json:"upload"`
	Status       string     `json:"status"`
	Error        string     `json:"error,omitempty"`
	QueueOrder   int64      `json:"queueOrder"`
	CreatedAt    int64      `json:"createdAt"`
	StartedAt    *int64     `json:"startedAt,omitempty"`
	FinishedAt   *int64     `json:"finishedAt,omitempty"`
	FileJobs     []*FileJob `json:"fileJobs"`
}

type FileJob struct {
	ID              string   `json:"id"`
	InputPath       string   `json:"inputPath"`
	OutputPath      string   `json:"outputPath"`
	Status          string   `json:"status"`
	Error           string   `json:"error,omitempty"`
	Command         string   `json:"command,omitempty"`
	Duration        float64  `json:"duration"`
	Progress        float64  `json:"progress"`
	Speed           float64  `json:"speed"`
	Elapsed         float64  `json:"elapsed"`
	ETA             *float64 `json:"eta,omitempty"`
	UploadProgress  *float64 `json:"uploadProgress,omitempty"`
	UploadElapsed   float64  `json:"uploadElapsed"`
	UploadStartedAt *int64   `json:"uploadStartedAt,omitempty"`
	StartedAt       *int64   `json:"startedAt,omitempty"`
	FinishedAt      *int64   `json:"finishedAt,omitempty"`
}

func (t *Task) Clone() *Task {
	if t == nil {
		return nil
	}
	c := *t
	c.FileJobs = make([]*FileJob, len(t.FileJobs))
	for i, j := range t.FileJobs {
		jc := *j
		if j.ETA != nil {
			jc.ETA = new(*j.ETA)
		}
		if j.UploadProgress != nil {
			jc.UploadProgress = new(*j.UploadProgress)
		}
		if j.UploadStartedAt != nil {
			jc.UploadStartedAt = new(*j.UploadStartedAt)
		}
		if j.StartedAt != nil {
			jc.StartedAt = new(*j.StartedAt)
		}
		if j.FinishedAt != nil {
			jc.FinishedAt = new(*j.FinishedAt)
		}
		c.FileJobs[i] = &jc
	}
	if t.StartedAt != nil {
		c.StartedAt = new(*t.StartedAt)
	}
	if t.FinishedAt != nil {
		c.FinishedAt = new(*t.FinishedAt)
	}
	return &c
}

func (t *Task) HasQueuedJob() bool {
	return slices.ContainsFunc(t.FileJobs, func(j *FileJob) bool {
		return j.Status == JobQueued
	})
}

func (t *Task) HasFailedJob() bool {
	return slices.ContainsFunc(t.FileJobs, func(j *FileJob) bool {
		return j.Status == JobFailed
	})
}

func (j *FileJob) IsTerminal() bool {
	return j.Status == JobCompleted || j.Status == JobFailed
}

// HasActiveJob reports whether the task has a job that lives in the Runner
// (pending transcode/upload or actively transcoding/uploading). Running tasks
// no longer hold queued jobs; queued is exclusive to tasks still in the Queue.
func (t *Task) HasActiveJob() bool {
	return slices.ContainsFunc(t.FileJobs, func(j *FileJob) bool {
		switch j.Status {
		case JobTranscodePending, JobTranscoding, JobUploadPending, JobUploading:
			return true
		default:
			return false
		}
	})
}

// HasUnfinishedJob reports whether any job has not reached a terminal state.
func (t *Task) HasUnfinishedJob() bool {
	return slices.ContainsFunc(t.FileJobs, func(j *FileJob) bool {
		return !j.IsTerminal()
	})
}

func (t *Task) IsTerminal() bool {
	return t.Status == TaskCompleted || t.Status == TaskFailed
}

func (t *Task) AllJobsCompleted() bool {
	return len(t.FileJobs) > 0 && !slices.ContainsFunc(t.FileJobs, func(j *FileJob) bool {
		return j.Status != JobCompleted
	})
}

// Recompute derives the task status from its file jobs. A running task has
// jobs in the Runner; a queued task has only queued/completed jobs; otherwise
// the task is terminal.
func (t *Task) Recompute(started bool) {
	if len(t.FileJobs) == 0 {
		t.Status = TaskFailed
		if t.Error == "" {
			t.Error = "no files to process"
		}
		return
	}
	switch {
	case t.HasActiveJob():
		t.Status = TaskRunning
	case t.HasQueuedJob():
		t.Status = TaskQueued
		t.StartedAt = nil
		t.FinishedAt = nil
		t.Error = ""
	default:
		if t.AllJobsCompleted() {
			t.Status = TaskCompleted
			t.Error = ""
		} else {
			t.Status = TaskFailed
			if t.Error == "" {
				for _, j := range t.FileJobs {
					if j.Status == JobFailed && j.Error != "" {
						t.Error = j.Error
						break
					}
				}
			}
		}
	}
}

func (t *Task) ResetJob(j *FileJob) {
	j.Status = JobQueued
	j.Error = ""
	j.Command = ""
	j.Duration = 0
	j.Progress = 0
	j.Speed = 0
	j.Elapsed = 0
	j.ETA = nil
	j.UploadProgress = nil
	j.UploadElapsed = 0
	j.UploadStartedAt = nil
	j.StartedAt = nil
	j.FinishedAt = nil
}

// ResetUnfinishedJobs resets every job that has not completed to a clean queued
// state so the task can be retried from the remaining work.
func (t *Task) ResetUnfinishedJobs() {
	for _, j := range t.FileJobs {
		if j.Status == JobCompleted {
			continue
		}
		t.ResetJob(j)
	}
}

// ResetAllJobs resets every job, including completed ones, to a clean queued
// state so the whole task is processed again from scratch.
func (t *Task) ResetAllJobs() {
	for _, j := range t.FileJobs {
		t.ResetJob(j)
	}
}
