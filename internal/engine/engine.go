package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"ffmpeg-remote-transcoder/internal/config"
	"ffmpeg-remote-transcoder/internal/ffmpeg"
	"ffmpeg-remote-transcoder/internal/hub"
	"ffmpeg-remote-transcoder/internal/model"
	"ffmpeg-remote-transcoder/internal/notify"
	"ffmpeg-remote-transcoder/internal/store"
	"ffmpeg-remote-transcoder/internal/template"
	"ffmpeg-remote-transcoder/internal/upload"
)

var (
	ErrQueueEmpty   = errors.New("queue is empty")
	ErrQueueChanged = errors.New("queue changed, please refresh and try again")
)

const (
	LoopIdle    = "idle"
	LoopRunning = "running"
	LoopPaused  = "paused"
)

// ClearScope selects which terminal tasks Clear removes.
type ClearScope string

const (
	// ClearAll removes every completed and failed task.
	ClearAll ClearScope = "all"
	// ClearCompleted removes only completed tasks and leaves failed tasks in place.
	ClearCompleted ClearScope = "completed"
)

type CreateTaskRequest struct {
	Template  string `json:"template"`
	InputPath string `json:"inputPath"`
	OutputDir string `json:"outputDir"`
	Upload    bool   `json:"upload"`
}

type SnapshotEvent struct {
	Type  string        `json:"type"`
	Tasks []*model.Task `json:"tasks"`
	State string        `json:"state"`
}

type TaskEvent struct {
	Type string      `json:"type"`
	Task *model.Task `json:"task"`
}

type TaskRemovedEvent struct {
	Type   string `json:"type"`
	TaskID string `json:"taskId"`
}

type RuntimeEvent struct {
	Type  string `json:"type"`
	State string `json:"state"`
}

type QueueReorderedEvent struct {
	Type    string   `json:"type"`
	TaskIDs []string `json:"taskIds"`
}

type jobRun struct {
	cancel      context.CancelFunc
	done        chan struct{}
	canceled    bool
	stopOnError bool
}

// jobRef identifies a job queued for the next phase.
type jobRef struct {
	taskID string
	jobID  string
}

type jobResult struct {
	completed bool
	err       error
	command   string
}

type Engine struct {
	mu        sync.Mutex
	cfg       *config.Config
	templates *template.Set
	tools     *ffmpeg.Tools
	store     *store.Store
	hub       *hub.Hub
	uploader  upload.Uploader
	notifier  notify.Notifier
	rootCtx   context.Context

	tasks          map[string]*model.Task
	loopState      string
	transcoding    int
	uploading      int
	transcodeQueue []jobRef
	uploadQueue    []jobRef
	jobRuns        map[string]*jobRun
	nextQueueOrder int64

	batchStartedAt time.Time
	batchTasks     []*model.Task
}

func New(cfg *config.Config, templates *template.Set, tools *ffmpeg.Tools, st *store.Store, h *hub.Hub, up upload.Uploader, n notify.Notifier) (*Engine, error) {
	tmpDir := filepath.Join(cfg.Workspace, "tmp")
	if err := os.RemoveAll(tmpDir); err != nil {
		return nil, fmt.Errorf("clean workspace tmp: %w", err)
	}
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return nil, fmt.Errorf("create workspace tmp: %w", err)
	}

	e := &Engine{
		cfg:       cfg,
		templates: templates,
		tools:     tools,
		store:     st,
		hub:       h,
		uploader:  up,
		notifier:  n,
		rootCtx:   context.Background(),
		tasks:     make(map[string]*model.Task),
		loopState: LoopIdle,
		jobRuns:   make(map[string]*jobRun),
		// keep the rest zeroed
	}
	if err := e.loadTasks(); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *Engine) loadTasks() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tasks, err := e.store.LoadTasks(ctx)
	if err != nil {
		return err
	}
	var maxOrder int64
	for _, task := range tasks {
		changed := false
		if task.QueueOrder == 0 {
			e.nextQueueOrder++
			task.QueueOrder = e.nextQueueOrder
			changed = true
		}
		maxOrder = max(maxOrder, task.QueueOrder)
		for _, job := range task.FileJobs {
			switch job.Status {
			case model.JobTranscodePending:
				task.ResetJob(job)
				changed = true
			case model.JobTranscoding, model.JobUploadPending, model.JobUploading:
				if err := os.Remove(job.OutputPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					slog.Warn("remove interrupted output failed", "path", job.OutputPath, "error", err)
				}
				task.ResetJob(job)
				changed = true
			}
		}
		if task.AllJobsCompleted() {
			task.Status = model.TaskCompleted
			task.Error = ""
		} else if task.HasQueuedJob() {
			// Requeue every unfinished job (including jobs that failed before the
			// restart) so the next Start retries them with a clean state.
			task.ResetUnfinishedJobs()
			task.Status = model.TaskQueued
			task.StartedAt = nil
			task.FinishedAt = nil
			task.Error = ""
			changed = true
		} else {
			task.Status = model.TaskFailed
			if task.Error == "" {
				for _, j := range task.FileJobs {
					if j.Status == model.JobFailed && j.Error != "" {
						task.Error = j.Error
						break
					}
				}
			}
		}

		if task.Status == model.TaskCompleted && e.cfg.EnableAutoHideCompletedTasks {
			if err := e.store.DeleteTask(ctx, task.ID); err != nil {
				return err
			}
			continue
		}
		if changed {
			if err := e.store.SaveTask(ctx, task); err != nil {
				return err
			}
		}
		e.tasks[task.ID] = task
	}
	e.nextQueueOrder = max(e.nextQueueOrder, maxOrder)
	return nil
}

func (e *Engine) Snapshot() any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return SnapshotEvent{
		Type:  "snapshot",
		Tasks: e.sortedTasksLocked(),
		State: e.loopState,
	}
}

func (e *Engine) Tasks() ([]*model.Task, string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sortedTasksLocked(), e.loopState
}

func (e *Engine) sortedTasksLocked() []*model.Task {
	tasks := make([]*model.Task, 0, len(e.tasks))
	for _, task := range e.tasks {
		tasks = append(tasks, task.Clone())
	}
	slices.SortFunc(tasks, func(a, b *model.Task) int {
		if c := cmpInt64(a.CreatedAt, b.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return tasks
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func (e *Engine) Templates() []*template.Template {
	return e.templates.List()
}

func (e *Engine) CreateTask(req CreateTaskRequest) (*model.Task, error) {
	tmpl, ok := e.templates.Get(strings.TrimSpace(req.Template))
	if !ok {
		return nil, fmt.Errorf("unknown template: %q", req.Template)
	}
	if strings.TrimSpace(req.InputPath) == "" {
		return nil, errors.New("input path must not be empty")
	}
	inputPath, err := filepath.Abs(req.InputPath)
	if err != nil {
		return nil, fmt.Errorf("resolve input path: %w", err)
	}
	if strings.TrimSpace(req.OutputDir) == "" {
		return nil, errors.New("output directory must not be empty")
	}
	outputDir, err := filepath.Abs(req.OutputDir)
	if err != nil {
		return nil, fmt.Errorf("resolve output directory: %w", err)
	}

	inputInfo, err := os.Stat(inputPath)
	if err != nil {
		return nil, fmt.Errorf("input path is not accessible: %w", err)
	}
	outputInfo, err := os.Stat(outputDir)
	if err != nil || !outputInfo.IsDir() {
		return nil, fmt.Errorf("output directory does not exist or is not a directory: %s", outputDir)
	}

	var jobs []*model.FileJob
	switch tmpl.Type {
	case template.TypeFolder:
		if !inputInfo.IsDir() {
			return nil, errors.New("this template requires a folder as input")
		}
		entries, err := os.ReadDir(inputPath)
		if err != nil {
			return nil, fmt.Errorf("read input folder: %w", err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !entry.Type().IsRegular() {
				continue
			}
			name := entry.Name()
			if !tmpl.MatchesSuffix(name) || tmpl.IsOwnOutput(name) {
				continue
			}
			jobs = append(jobs, &model.FileJob{
				ID:         uuid.NewV7().String(),
				InputPath:  filepath.Join(inputPath, name),
				OutputPath: filepath.Join(outputDir, tmpl.OutputName(name)),
				Status:     model.JobQueued,
			})
		}
		slices.SortFunc(jobs, func(a, b *model.FileJob) int {
			return strings.Compare(strings.ToLower(filepath.Base(a.InputPath)), strings.ToLower(filepath.Base(b.InputPath)))
		})
		if len(jobs) == 0 {
			return nil, errors.New("no matching files found in the selected folder")
		}
	case template.TypeFile:
		if inputInfo.IsDir() {
			return nil, errors.New("this template requires a single file as input")
		}
		jobs = []*model.FileJob{{
			ID:         uuid.NewV7().String(),
			InputPath:  inputPath,
			OutputPath: filepath.Join(outputDir, tmpl.OutputName(inputPath)),
			Status:     model.JobQueued,
		}}
	}

	task := &model.Task{
		ID:           uuid.NewV7().String(),
		Template:     tmpl.Name,
		TemplateType: tmpl.Type,
		InputPath:    inputPath,
		OutputDir:    outputDir,
		Upload:       req.Upload && e.cfg.Upload.Enable && e.uploader != nil,
		Status:       model.TaskQueued,
		CreatedAt:    time.Now().UnixMilli(),
		FileJobs:     jobs,
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	e.nextQueueOrder++
	task.QueueOrder = e.nextQueueOrder
	e.tasks[task.ID] = task
	e.saveTaskLocked(task)
	e.broadcastTaskLocked(task)
	e.scheduleLocked()
	return task.Clone(), nil
}

func (e *Engine) Start() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.loopState == LoopRunning {
		return nil
	}
	hasQueued := slices.ContainsFunc(e.sortedTasksLocked(), func(t *model.Task) bool {
		return t.Status == model.TaskQueued && t.HasQueuedJob()
	})
	if !hasQueued {
		return ErrQueueEmpty
	}
	if e.loopState == LoopIdle {
		e.batchStartedAt = time.Now()
		e.batchTasks = nil
	}
	e.loopState = LoopRunning
	e.hub.Broadcast(RuntimeEvent{Type: "runtime", State: LoopRunning})
	e.scheduleLocked()
	return nil
}

// Pause stops admitting new tasks from the queue. Tasks already in Active
// Tasks keep running their remaining jobs until they finish.
func (e *Engine) Pause() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.loopState != LoopRunning {
		return
	}
	e.loopState = LoopPaused
	e.hub.Broadcast(RuntimeEvent{Type: "runtime", State: LoopPaused})
	e.scheduleLocked()
}

func (e *Engine) Cancel() {
	e.mu.Lock()
	e.loopState = LoopIdle
	e.transcodeQueue = nil
	e.uploadQueue = nil
	var waits []chan struct{}
	for _, run := range e.jobRuns {
		if !run.canceled {
			run.canceled = true
			run.cancel()
		}
		waits = append(waits, run.done)
	}
	e.hub.Broadcast(RuntimeEvent{Type: "runtime", State: LoopIdle})
	e.mu.Unlock()

	for _, ch := range waits {
		<-ch
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	e.transcodeQueue = nil
	e.uploadQueue = nil
	e.transcoding = 0
	e.uploading = 0
	for _, task := range e.tasks {
		if task.Status != model.TaskRunning && task.Status != model.TaskQueued {
			continue
		}
		// Any task that returns to the queue is retried from scratch for its
		// unfinished jobs, including ones that failed earlier.
		for _, job := range task.FileJobs {
			if job.Status == model.JobUploadPending {
				if err := os.Remove(job.OutputPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					slog.Warn("remove pending upload output failed", "path", job.OutputPath, "error", err)
				}
			}
		}
		if e.cfg.EnableResetCompletedJobsOnCancel {
			// Reset completed jobs too; remove their local outputs so the retry
			// does not fail with an output conflict.
			for _, job := range task.FileJobs {
				if job.Status != model.JobCompleted {
					continue
				}
				if err := os.Remove(job.OutputPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					slog.Warn("remove completed output failed", "path", job.OutputPath, "error", err)
				}
			}
			task.ResetAllJobs()
		} else {
			task.ResetUnfinishedJobs()
		}
		task.Error = ""
		e.recomputeTaskLocked(task)
		e.saveTaskLocked(task)
		e.broadcastTaskLocked(task)
	}
}

// Clear removes terminal tasks from the Runner. ClearCompleted removes only
// completed tasks while ClearAll also removes failed ones.
func (e *Engine) Clear(scope ClearScope) (int, error) {
	if scope == "" {
		scope = ClearAll
	}
	if scope != ClearAll && scope != ClearCompleted {
		return 0, fmt.Errorf("invalid clear scope: %q", scope)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	count := 0
	for id, task := range e.tasks {
		switch scope {
		case ClearCompleted:
			if task.Status != model.TaskCompleted {
				continue
			}
		default:
			if task.Status != model.TaskCompleted && task.Status != model.TaskFailed {
				continue
			}
		}
		e.deleteTaskLocked(id)
		count++
	}
	return count, nil
}

// RequeueFailedTasks moves every terminal task that has at least one failed job
// back to the queue. Completed jobs are kept unless
// enable-reset-completed-jobs-on-requeue-failed is true.
func (e *Engine) RequeueFailedTasks() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	count := 0
	for _, task := range e.tasks {
		if e.requeueFailedTaskLocked(task) {
			count++
		}
	}
	if count > 0 && e.loopState == LoopRunning {
		e.scheduleLocked()
	}
	return count
}

// RequeueFailedTask moves one terminal task with failed jobs back to the queue.
// It is a no-op when the task is not terminal or has no failed jobs.
func (e *Engine) RequeueFailedTask(taskID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	task, ok := e.tasks[taskID]
	if !ok {
		return errors.New("task not found")
	}
	if e.requeueFailedTaskLocked(task) && e.loopState == LoopRunning {
		e.scheduleLocked()
	}
	return nil
}

func (e *Engine) requeueFailedTaskLocked(task *model.Task) bool {
	if !task.IsTerminal() || !task.HasFailedJob() {
		return false
	}

	if e.cfg.EnableResetCompletedJobsOnRequeueFailed {
		for _, job := range task.FileJobs {
			if job.Status == model.JobCompleted || job.Status == model.JobFailed {
				if err := os.Remove(job.OutputPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					slog.Warn("remove output for requeue failed failed", "path", job.OutputPath, "error", err)
				}
			}
		}
		task.ResetAllJobs()
	} else {
		for _, job := range task.FileJobs {
			if job.Status == model.JobFailed {
				if err := os.Remove(job.OutputPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					slog.Warn("remove failed output for requeue failed failed", "path", job.OutputPath, "error", err)
				}
			}
		}
		task.ResetUnfinishedJobs()
	}

	task.Status = model.TaskQueued
	task.Error = ""
	task.StartedAt = nil
	task.FinishedAt = nil
	e.saveTaskLocked(task)
	e.broadcastTaskLocked(task)
	return true
}

func (e *Engine) ReorderQueue(taskIDs []string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	queued := make(map[string]*model.Task, len(taskIDs))
	for _, task := range e.tasks {
		if task.Status == model.TaskQueued {
			queued[task.ID] = task
		}
	}
	if len(taskIDs) != len(queued) {
		return ErrQueueChanged
	}
	seen := make(map[string]struct{}, len(taskIDs))
	for _, id := range taskIDs {
		if _, ok := queued[id]; !ok {
			return ErrQueueChanged
		}
		if _, dup := seen[id]; dup {
			return ErrQueueChanged
		}
		seen[id] = struct{}{}
	}
	for i, id := range taskIDs {
		task := queued[id]
		task.QueueOrder = int64(i + 1)
		e.saveTaskLocked(task)
	}
	e.hub.Broadcast(QueueReorderedEvent{Type: "queue_reordered", TaskIDs: slices.Clone(taskIDs)})
	return nil
}

func (e *Engine) DeleteQueuedTask(taskID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	task, ok := e.tasks[taskID]
	if !ok {
		return errors.New("task not found")
	}
	if task.Status != model.TaskQueued {
		return errors.New("only queued tasks can be deleted")
	}
	e.deleteTaskLocked(taskID)
	return nil
}

func (e *Engine) scheduleLocked() {
	if e.loopState == LoopIdle {
		return
	}
	if e.loopState == LoopRunning {
		e.admitTasksLocked()
	}
	e.startTranscodesLocked()
	e.startUploadsLocked()
	if !e.hasUnfinishedWorkLocked() {
		e.finishBatchLocked()
	}
}

// admitTasksLocked moves queued tasks into the Runner while the Runner's
// transcode window (transcode_pending + transcoding) is below the limit.
// Moving a whole multi-job task may intentionally overshoot the limit.
func (e *Engine) admitTasksLocked() {
	limit := e.cfg.MaxTranscodingJob
	if limit < 1 {
		limit = 1
	}
	for len(e.transcodeQueue)+e.transcoding < limit {
		task := e.nextQueuedTaskLocked()
		if task == nil {
			return
		}
		e.admitTaskLocked(task)
	}
}

func (e *Engine) nextQueuedTaskLocked() *model.Task {
	var tasks []*model.Task
	for _, task := range e.tasks {
		if task.Status == model.TaskQueued && task.HasQueuedJob() {
			tasks = append(tasks, task)
		}
	}
	if len(tasks) == 0 {
		return nil
	}
	slices.SortFunc(tasks, func(a, b *model.Task) int {
		if c := cmpInt64(a.QueueOrder, b.QueueOrder); c != 0 {
			return c
		}
		if c := cmpInt64(a.CreatedAt, b.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return tasks[0]
}

func (e *Engine) admitTaskLocked(task *model.Task) {
	task.ResetUnfinishedJobs()
	task.Status = model.TaskRunning
	now := time.Now().UnixMilli()
	task.StartedAt = &now
	task.FinishedAt = nil
	task.Error = ""
	for _, job := range task.FileJobs {
		if job.Status != model.JobQueued {
			continue
		}
		job.Status = model.JobTranscodePending
		e.transcodeQueue = append(e.transcodeQueue, jobRef{taskID: task.ID, jobID: job.ID})
	}
	e.saveTaskLocked(task)
	e.broadcastTaskLocked(task)
}

func (e *Engine) popTranscodePendingLocked() (*model.Task, *model.FileJob) {
	for len(e.transcodeQueue) > 0 {
		ref := e.transcodeQueue[0]
		e.transcodeQueue = e.transcodeQueue[1:]
		task := e.tasks[ref.taskID]
		if task == nil || task.Status != model.TaskRunning {
			continue
		}
		job := findJob(task, ref.jobID)
		if job == nil || job.Status != model.JobTranscodePending {
			continue
		}
		return task, job
	}
	return nil, nil
}

func (e *Engine) startTranscodesLocked() {
	limit := e.cfg.MaxTranscodingJob
	if limit < 1 {
		limit = 1
	}
	for e.transcoding < limit {
		task, job := e.popTranscodePendingLocked()
		if task == nil || job == nil {
			return
		}
		now := time.Now().UnixMilli()
		job.Error = ""
		job.Command = ""
		job.Progress = 0
		job.Speed = 0
		job.Elapsed = 0
		job.ETA = nil
		job.UploadProgress = nil
		job.UploadElapsed = 0
		job.UploadStartedAt = nil
		job.FinishedAt = nil
		job.Status = model.JobTranscoding
		job.StartedAt = &now

		ctx, cancel := context.WithCancel(e.rootCtx)
		e.jobRuns[job.ID] = &jobRun{cancel: cancel, done: make(chan struct{})}
		e.transcoding++

		tmpl, _ := e.templates.Get(task.Template)
		e.saveTaskLocked(task)
		e.broadcastTaskLocked(task)
		go e.runTranscode(ctx, task.ID, job.ID, tmpl, job.InputPath, job.OutputPath)
	}
}

func (e *Engine) popUploadPendingLocked() (*model.Task, *model.FileJob) {
	for len(e.uploadQueue) > 0 {
		ref := e.uploadQueue[0]
		e.uploadQueue = e.uploadQueue[1:]
		task := e.tasks[ref.taskID]
		if task == nil || task.Status != model.TaskRunning {
			continue
		}
		job := findJob(task, ref.jobID)
		if job == nil || job.Status != model.JobUploadPending {
			continue
		}
		return task, job
	}
	return nil, nil
}

func (e *Engine) startUploadsLocked() {
	limit := e.cfg.Upload.MaxUploadingJob
	if limit < 1 {
		limit = 1
	}
	for e.uploading < limit {
		task, job := e.popUploadPendingLocked()
		if task == nil || job == nil {
			return
		}
		now := time.Now().UnixMilli()
		job.Status = model.JobUploading
		job.Error = ""
		job.Command = ""
		job.Progress = 100
		job.Speed = 0
		job.ETA = new(0.0)
		job.UploadProgress = new(0.0)
		job.UploadStartedAt = &now
		job.UploadElapsed = 0
		job.FinishedAt = nil

		ctx, cancel := context.WithCancel(e.rootCtx)
		e.jobRuns[job.ID] = &jobRun{cancel: cancel, done: make(chan struct{})}
		e.uploading++

		e.saveTaskLocked(task)
		e.broadcastTaskLocked(task)
		go e.runUpload(ctx, task.ID, job.ID, job.InputPath, job.OutputPath)
	}
}

func (e *Engine) hasUnfinishedWorkLocked() bool {
	return slices.ContainsFunc(e.sortedTasksLocked(), func(t *model.Task) bool {
		return t.HasUnfinishedJob()
	})
}

func (e *Engine) uploadEnabledLocked(task *model.Task) bool {
	return task.Upload && e.cfg.Upload.Enable && e.uploader != nil
}

func (e *Engine) finishBatchLocked() {
	if e.loopState == LoopIdle {
		return
	}
	e.loopState = LoopIdle
	e.hub.Broadcast(RuntimeEvent{Type: "runtime", State: LoopIdle})
	summary := notify.BatchSummary{
		StartedAt:  e.batchStartedAt,
		FinishedAt: time.Now(),
		Tasks:      slices.Clone(e.batchTasks),
	}
	go func() {
		if err := e.notifier.NotifyBatch(e.rootCtx, summary); err != nil {
			slog.Warn("notify batch failed", "error", err)
		}
	}()
}

func (e *Engine) runTranscode(ctx context.Context, taskID, jobID string, tmpl *template.Template, input, output string) {
	result := jobResult{}
	defer func() {
		e.finishTranscode(taskID, jobID, result)
	}()

	if _, err := os.Stat(output); err == nil {
		result.err = fmt.Errorf("output file already exists: %s", output)
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		result.err = fmt.Errorf("check output file: %w", err)
		return
	}

	duration, err := ffmpeg.ProbeDuration(ctx, e.tools, input)
	if err != nil {
		result.err = err
		return
	}
	e.updateDuration(taskID, jobID, duration)

	args := tmpl.BuildCommand(e.tools.FFmpeg, input, output)
	withVSPipe := tmpl.VSPipe != nil
	var producer ffmpeg.Producer
	if withVSPipe {
		producer = ffmpeg.Producer{
			Binary: "vspipe",
			Args:   tmpl.VSPipeArgs(input),
			Dir:    e.cfg.Workspace,
		}
		if e.cfg.VapourSynth.Source == "uv" {
			producer.Binary = "uv"
			producer.Args = append([]string{"run", "vspipe"}, producer.Args...)
		}
	}
	onProgress := func(p ffmpeg.Progress) {
		e.updateProgress(taskID, jobID, p)
	}
	if withVSPipe {
		err = ffmpeg.RunTranscodeWithProducer(ctx, producer, args, duration, onProgress)
	} else {
		err = ffmpeg.RunTranscode(ctx, args, duration, onProgress)
	}
	if err != nil {
		if ctx.Err() != nil {
			_ = os.Remove(output)
		} else {
			result.command = formatJobCommand(withVSPipe, producer, args)
		}
		result.err = err
		return
	}

	result.completed = true
}

func (e *Engine) runUpload(ctx context.Context, taskID, jobID, input, output string) {
	result := jobResult{}
	defer func() {
		e.finishUpload(taskID, jobID, result)
	}()

	source := output
	isDir := false
	var tempDir string
	if e.cfg.Upload.EnableEncryptUpload {
		packed, err := upload.Pack(ctx, e.cfg, filepath.Join(e.cfg.Workspace, "tmp"), output)
		if err != nil {
			if ctx.Err() != nil {
				_ = os.Remove(output)
			}
			result.err = err
			return
		}
		tempDir = packed.TempDir
		source = packed.TempDir
		isDir = true
	}

	uploadErr := e.uploader.Upload(ctx, upload.Request{
		Source: source,
		IsDir:  isDir,
	}, func(p upload.Progress) {
		e.updateUploadProgress(taskID, jobID, p.Percent)
	})
	if tempDir != "" {
		_ = os.RemoveAll(tempDir)
	}
	if uploadErr != nil {
		if ctx.Err() != nil {
			_ = os.Remove(output)
		}
		result.err = uploadErr
		return
	}

	if e.cfg.Upload.EnableDeleteOriginalFile {
		if err := os.Remove(input); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("delete original file failed", "path", input, "error", err)
		}
	}
	if !e.cfg.Upload.DisableDeleteTranscodedFile {
		if err := os.Remove(output); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("delete transcoded file failed", "path", output, "error", err)
		}
	}

	result.completed = true
}

func formatJobCommand(withVSPipe bool, producer ffmpeg.Producer, ffmpegArgs []string) string {
	ffmpegCmd := ffmpeg.FormatCommand(ffmpegArgs)
	if !withVSPipe {
		return ffmpegCmd
	}
	prodArgs := append([]string{producer.Binary}, producer.Args...)
	return ffmpeg.FormatCommand(prodArgs) + " | " + ffmpegCmd
}

func (e *Engine) takeJobRunLocked(jobID string) *jobRun {
	run := e.jobRuns[jobID]
	if run == nil {
		return nil
	}
	delete(e.jobRuns, jobID)
	run.cancel()
	close(run.done)
	return run
}

func (e *Engine) finishTranscode(taskID, jobID string, res jobResult) {
	e.mu.Lock()

	task := e.tasks[taskID]
	var job *model.FileJob
	if task != nil {
		job = findJob(task, jobID)
	}
	run := e.takeJobRunLocked(jobID)
	e.transcoding = max(e.transcoding-1, 0)

	if task == nil || job == nil {
		e.mu.Unlock()
		return
	}

	if run != nil && run.canceled {
		if run.stopOnError {
			e.mu.Unlock()
			return
		}
		// A job may finish right as Cancel arrives; remove any output it produced
		// so the requeued retry starts from a clean state.
		if res.completed {
			if err := os.Remove(job.OutputPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				slog.Warn("remove canceled output failed", "path", job.OutputPath, "error", err)
			}
		}
		task.ResetJob(job)
		e.recomputeTaskLocked(task)
		e.saveTaskLocked(task)
		e.broadcastTaskLocked(task)
		if e.loopState != LoopIdle {
			e.scheduleLocked()
		}
		e.mu.Unlock()
		return
	}

	now := time.Now().UnixMilli()
	if job.StartedAt != nil {
		job.Elapsed = max(time.Since(time.UnixMilli(*job.StartedAt)).Seconds(), job.Elapsed)
	}

	var notifyTask *model.Task
	switch {
	case res.err != nil:
		job.Status = model.JobFailed
		job.Error = res.err.Error()
		job.Command = res.command
		job.ETA = nil
		job.FinishedAt = &now
		notifyTask = e.handleJobTerminalLocked(task, job, true, now)
	case !e.uploadEnabledLocked(task):
		job.Status = model.JobCompleted
		job.Error = ""
		job.Command = ""
		job.Progress = 100
		job.Speed = 0
		job.ETA = new(0.0)
		if task.Upload {
			job.UploadProgress = new(100.0)
		}
		job.FinishedAt = &now
		notifyTask = e.handleJobTerminalLocked(task, job, false, now)
	default:
		job.Status = model.JobUploadPending
		job.Error = ""
		job.Command = ""
		job.Progress = 100
		job.Speed = 0
		job.ETA = new(0.0)
		job.UploadProgress = nil
		job.UploadElapsed = 0
		job.UploadStartedAt = nil
		job.FinishedAt = nil
		e.uploadQueue = append(e.uploadQueue, jobRef{taskID: task.ID, jobID: job.ID})
		e.saveTaskLocked(task)
		e.broadcastTaskLocked(task)
		if e.loopState != LoopIdle {
			e.scheduleLocked()
		}
	}
	e.mu.Unlock()

	e.launchTaskNotify(notifyTask)
}

func (e *Engine) finishUpload(taskID, jobID string, res jobResult) {
	e.mu.Lock()

	task := e.tasks[taskID]
	var job *model.FileJob
	if task != nil {
		job = findJob(task, jobID)
	}
	run := e.takeJobRunLocked(jobID)
	e.uploading = max(e.uploading-1, 0)

	if task == nil || job == nil {
		e.mu.Unlock()
		return
	}

	if run != nil && run.canceled {
		if run.stopOnError {
			e.mu.Unlock()
			return
		}
		if res.completed {
			if err := os.Remove(job.OutputPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				slog.Warn("remove canceled output failed", "path", job.OutputPath, "error", err)
			}
		}
		task.ResetJob(job)
		e.recomputeTaskLocked(task)
		e.saveTaskLocked(task)
		e.broadcastTaskLocked(task)
		if e.loopState != LoopIdle {
			e.scheduleLocked()
		}
		e.mu.Unlock()
		return
	}

	now := time.Now().UnixMilli()
	if job.UploadStartedAt != nil {
		job.UploadElapsed = max(time.Since(time.UnixMilli(*job.UploadStartedAt)).Seconds(), job.UploadElapsed)
	}

	var notifyTask *model.Task
	if res.err != nil {
		job.Status = model.JobFailed
		job.Error = res.err.Error()
		job.Command = res.command
		job.ETA = nil
		job.FinishedAt = &now
		notifyTask = e.handleJobTerminalLocked(task, job, true, now)
	} else {
		job.Status = model.JobCompleted
		job.Error = ""
		job.Command = ""
		job.Progress = 100
		job.Speed = 0
		job.ETA = new(0.0)
		job.UploadProgress = new(100.0)
		job.FinishedAt = &now
		notifyTask = e.handleJobTerminalLocked(task, job, false, now)
	}
	e.mu.Unlock()

	e.launchTaskNotify(notifyTask)
}

func (e *Engine) handleJobTerminalLocked(task *model.Task, job *model.FileJob, failed bool, now int64) *model.Task {
	wasRunning := task.Status == model.TaskRunning
	if failed && e.cfg.DisableSkipErrorJob {
		e.stopOnErrorLocked(task, job, now)
		var notifyTask *model.Task
		if wasRunning {
			notifyTask = task.Clone()
			e.batchTasks = append(e.batchTasks, notifyTask)
		}
		return notifyTask
	}

	e.recomputeTaskLocked(task)

	var notifyTask *model.Task
	if wasRunning && task.IsTerminal() {
		notifyTask = task.Clone()
		e.batchTasks = append(e.batchTasks, notifyTask)
	}

	if task.Status == model.TaskCompleted && e.cfg.EnableAutoHideCompletedTasks {
		e.deleteTaskLocked(task.ID)
	} else {
		e.saveTaskLocked(task)
		e.broadcastTaskLocked(task)
	}

	if e.loopState != LoopIdle {
		e.scheduleLocked()
	}
	return notifyTask
}

func (e *Engine) stopOnErrorLocked(failedTask *model.Task, failedJob *model.FileJob, now int64) {
	e.loopState = LoopIdle
	e.hub.Broadcast(RuntimeEvent{Type: "runtime", State: LoopIdle})
	e.transcodeQueue = nil
	e.uploadQueue = nil

	for _, task := range e.tasks {
		if task == failedTask {
			for _, j := range task.FileJobs {
				if j.IsTerminal() {
					continue
				}
				j.Status = model.JobFailed
				j.Error = "skipped: stopped after previous error"
				j.ETA = nil
				j.FinishedAt = &now
				if run := e.jobRuns[j.ID]; run != nil {
					run.canceled = true
					run.stopOnError = true
					run.cancel()
				}
			}
			task.Status = model.TaskFailed
			task.FinishedAt = &now
			if task.Error == "" {
				task.Error = failedJob.Error
				if task.Error == "" {
					for _, j := range task.FileJobs {
						if j.Status == model.JobFailed && j.Error != "" {
							task.Error = j.Error
							break
						}
					}
				}
			}
			e.saveTaskLocked(task)
			e.broadcastTaskLocked(task)
			continue
		}

		if task.Status != model.TaskRunning {
			continue
		}
		changed := false
		for _, j := range task.FileJobs {
			switch j.Status {
			case model.JobCompleted, model.JobFailed:
				continue
			case model.JobTranscoding, model.JobUploading:
				if run := e.jobRuns[j.ID]; run != nil {
					if !run.canceled {
						run.canceled = true
						run.cancel()
					}
					continue
				}
				task.ResetJob(j)
				changed = true
			case model.JobUploadPending:
				if err := os.Remove(j.OutputPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					slog.Warn("remove pending upload output failed", "path", j.OutputPath, "error", err)
				}
				task.ResetJob(j)
				changed = true
			default:
				task.ResetJob(j)
				changed = true
			}
		}
		if changed {
			e.recomputeTaskLocked(task)
			e.saveTaskLocked(task)
			e.broadcastTaskLocked(task)
		}
	}
}

func (e *Engine) launchTaskNotify(task *model.Task) {
	if task == nil || e.notifier == nil {
		return
	}
	go func() {
		if err := e.notifier.NotifyTask(e.rootCtx, notify.TaskNotification{Task: task}); err != nil {
			slog.Warn("notify task failed", "error", err)
		}
	}()
}

func (e *Engine) recomputeTaskLocked(task *model.Task) {
	now := time.Now().UnixMilli()
	switch {
	case task.HasActiveJob():
		task.Status = model.TaskRunning
		task.FinishedAt = nil
	case task.HasQueuedJob():
		task.Status = model.TaskQueued
		task.StartedAt = nil
		task.FinishedAt = nil
		task.Error = ""
	default:
		if task.AllJobsCompleted() {
			task.Status = model.TaskCompleted
			task.Error = ""
			if task.FinishedAt == nil {
				task.FinishedAt = &now
			}
		} else {
			task.Status = model.TaskFailed
			if task.Error == "" {
				for _, j := range task.FileJobs {
					if j.Status == model.JobFailed && j.Error != "" {
						task.Error = j.Error
						break
					}
				}
			}
			if task.FinishedAt == nil {
				task.FinishedAt = &now
			}
		}
	}
}

func (e *Engine) updateDuration(taskID, jobID string, duration float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	task, job := e.findTaskJobLocked(taskID, jobID)
	if task == nil || job == nil || job.Status != model.JobTranscoding {
		return
	}
	if run := e.jobRuns[jobID]; run != nil && run.canceled {
		return
	}
	job.Duration = duration
	e.saveTaskLocked(task)
	e.broadcastTaskLocked(task)
}

func (e *Engine) updateProgress(taskID, jobID string, p ffmpeg.Progress) {
	e.mu.Lock()
	defer e.mu.Unlock()
	task, job := e.findTaskJobLocked(taskID, jobID)
	if task == nil || job == nil || job.Status != model.JobTranscoding {
		return
	}
	if run := e.jobRuns[jobID]; run != nil && run.canceled {
		return
	}
	job.Progress = p.Percent
	job.Speed = p.Speed
	job.Elapsed = p.Elapsed
	if p.ETA != nil {
		v := *p.ETA
		job.ETA = &v
	} else {
		job.ETA = nil
	}
	e.broadcastTaskLocked(task)
}

func (e *Engine) updateUploadProgress(taskID, jobID string, percent float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	task, job := e.findTaskJobLocked(taskID, jobID)
	if task == nil || job == nil || job.Status != model.JobUploading {
		return
	}
	if run := e.jobRuns[jobID]; run != nil && run.canceled {
		return
	}
	v := min(max(percent, 0), 100)
	job.UploadProgress = &v
	if job.UploadStartedAt != nil {
		job.UploadElapsed = max(time.Since(time.UnixMilli(*job.UploadStartedAt)).Seconds(), job.UploadElapsed)
	}
	e.broadcastTaskLocked(task)
}

func (e *Engine) findTaskJobLocked(taskID, jobID string) (*model.Task, *model.FileJob) {
	task := e.tasks[taskID]
	if task == nil {
		return nil, nil
	}
	return task, findJob(task, jobID)
}

func findJob(task *model.Task, jobID string) *model.FileJob {
	for _, job := range task.FileJobs {
		if job.ID == jobID {
			return job
		}
	}
	return nil
}

func (e *Engine) saveTaskLocked(task *model.Task) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.store.SaveTask(ctx, task); err != nil {
		slog.Error("save task failed", "taskId", task.ID, "error", err)
	}
}

func (e *Engine) deleteTaskLocked(taskID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.store.DeleteTask(ctx, taskID); err != nil {
		slog.Error("delete task failed", "taskId", taskID, "error", err)
	}
	delete(e.tasks, taskID)
	e.hub.Broadcast(TaskRemovedEvent{Type: "task_removed", TaskID: taskID})
}

func (e *Engine) broadcastTaskLocked(task *model.Task) {
	e.hub.Broadcast(TaskEvent{Type: "task_updated", Task: task.Clone()})
}
