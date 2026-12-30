package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"ffmpeg-remote-transcoder/internal/config"
	"ffmpeg-remote-transcoder/internal/hub"
	"ffmpeg-remote-transcoder/internal/model"
	"ffmpeg-remote-transcoder/internal/store"
)

func newRequeueTestEngine(t *testing.T, resetCompleted bool) *Engine {
	t.Helper()
	ws := t.TempDir()
	st, err := store.Open(filepath.Join(ws, "transcoder.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return &Engine{
		cfg: &config.Config{
			Workspace:                               ws,
			EnableResetCompletedJobsOnRequeueFailed: resetCompleted,
		},
		store:     st,
		hub:       hub.New(func() any { return nil }),
		tasks:     make(map[string]*model.Task),
		jobRuns:   make(map[string]*jobRun),
		loopState: LoopIdle,
	}
}

func writeTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func addTestTask(e *Engine, task *model.Task) {
	e.tasks[task.ID] = task
	e.saveTaskLocked(task)
}

func TestAdmitTasksRespectsWindowAndFIFO(t *testing.T) {
	e := newRequeueTestEngine(t, false)
	e.cfg.MaxTranscodingJob = 2
	e.loopState = LoopRunning
	mkTask := func(id string, order int64, jobIDs ...string) *model.Task {
		task := &model.Task{
			ID:         id,
			Status:     model.TaskQueued,
			QueueOrder: order,
			FileJobs:   make([]*model.FileJob, 0, len(jobIDs)),
		}
		for _, jid := range jobIDs {
			task.FileJobs = append(task.FileJobs, &model.FileJob{ID: jid, Status: model.JobQueued})
		}
		return task
	}
	a := mkTask("A", 1, "A1", "A2")
	b := mkTask("B", 2, "B1")
	c := mkTask("C", 3, "C1")
	for _, task := range []*model.Task{a, b, c} {
		addTestTask(e, task)
	}

	e.admitTasksLocked()

	if a.Status != model.TaskRunning || b.Status != model.TaskQueued || c.Status != model.TaskQueued {
		t.Fatalf("statuses = A:%s B:%s C:%s, want A running, B/C queued", a.Status, b.Status, c.Status)
	}
	for _, j := range a.FileJobs {
		if j.Status != model.JobTranscodePending {
			t.Fatalf("A job %s status = %s, want transcode_pending", j.ID, j.Status)
		}
	}
	if len(e.transcodeQueue) != 2 || e.transcodeQueue[0].jobID != "A1" || e.transcodeQueue[1].jobID != "A2" {
		t.Fatalf("transcode FIFO = %+v, want [A1 A2]", e.transcodeQueue)
	}

	// With one pending job left, the next queued task is admitted at the tail.
	e.transcodeQueue = e.transcodeQueue[1:]
	e.admitTasksLocked()
	if b.Status != model.TaskRunning || b.FileJobs[0].Status != model.JobTranscodePending {
		t.Fatalf("B was not admitted: %+v", b)
	}
	if c.Status != model.TaskQueued {
		t.Fatalf("C status = %s, want queued (window full)", c.Status)
	}
	if len(e.transcodeQueue) != 2 || e.transcodeQueue[0].jobID != "A2" || e.transcodeQueue[1].jobID != "B1" {
		t.Fatalf("transcode FIFO = %+v, want [A2 B1]", e.transcodeQueue)
	}

	task, job := e.popTranscodePendingLocked()
	if task == nil || job == nil || job.ID != "A2" {
		t.Fatalf("first pop = %v/%v, want A2", task, job)
	}
	task, job = e.popTranscodePendingLocked()
	if task == nil || job == nil || job.ID != "B1" {
		t.Fatalf("second pop = %v/%v, want B1", task, job)
	}
}

func TestPendingStatesKeepTaskRunning(t *testing.T) {
	e := newRequeueTestEngine(t, false)
	for _, status := range []string{model.JobTranscodePending, model.JobUploadPending} {
		task := &model.Task{
			ID:     "T-" + status,
			Status: model.TaskRunning,
			FileJobs: []*model.FileJob{
				{ID: "done", Status: model.JobCompleted},
				{ID: "job", Status: status},
			},
		}
		e.recomputeTaskLocked(task)
		if task.Status != model.TaskRunning {
			t.Fatalf("status %s: task = %s, want running", status, task.Status)
		}
	}
}

func TestClearScopes(t *testing.T) {
	e := newRequeueTestEngine(t, false)
	out := t.TempDir()
	completed := &model.Task{
		ID:     "completed",
		Status: model.TaskCompleted,
		FileJobs: []*model.FileJob{
			{ID: "j1", OutputPath: filepath.Join(out, "c.mp4"), Status: model.JobCompleted},
		},
	}
	failed := &model.Task{
		ID:     "failed",
		Status: model.TaskFailed,
		FileJobs: []*model.FileJob{
			{ID: "j2", OutputPath: filepath.Join(out, "f.mp4"), Status: model.JobFailed},
		},
	}
	queued := &model.Task{
		ID:     "queued",
		Status: model.TaskQueued,
		FileJobs: []*model.FileJob{
			{ID: "j3", OutputPath: filepath.Join(out, "q.mp4"), Status: model.JobQueued},
		},
	}
	running := &model.Task{
		ID:     "running",
		Status: model.TaskRunning,
		FileJobs: []*model.FileJob{
			{ID: "j4", OutputPath: filepath.Join(out, "r.mp4"), Status: model.JobTranscoding},
		},
	}
	for _, task := range []*model.Task{completed, failed, queued, running} {
		addTestTask(e, task)
	}

	n, err := e.Clear(ClearCompleted)
	if err != nil || n != 1 {
		t.Fatalf("Clear(ClearCompleted) = %d, %v; want 1, nil", n, err)
	}
	if _, ok := e.tasks["completed"]; ok {
		t.Fatal("completed task should be removed")
	}
	for _, id := range []string{"failed", "queued", "running"} {
		if _, ok := e.tasks[id]; !ok {
			t.Fatalf("%s task should be kept by ClearCompleted", id)
		}
	}

	n, err = e.Clear(ClearAll)
	if err != nil || n != 1 {
		t.Fatalf("Clear(ClearAll) = %d, %v; want 1, nil", n, err)
	}
	if _, ok := e.tasks["failed"]; ok {
		t.Fatal("failed task should be removed by ClearAll")
	}
	for _, id := range []string{"queued", "running"} {
		if _, ok := e.tasks[id]; !ok {
			t.Fatalf("%s task should be kept by ClearAll", id)
		}
	}

	if _, err := e.Clear(ClearScope("bogus")); err == nil {
		t.Fatal("Clear with invalid scope should return an error")
	}

	loaded, err := e.store.LoadTasks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 2 {
		t.Fatalf("loadTasks returned %d tasks, want 2", len(loaded))
	}
}

func TestRequeueFailedTasksKeepsCompletedJobsByDefault(t *testing.T) {
	e := newRequeueTestEngine(t, false)
	out := t.TempDir()
	completedOut := filepath.Join(out, "completed.mp4")
	failedOut := filepath.Join(out, "failed.mp4")
	skippedOut := filepath.Join(out, "skipped.mp4")
	writeTestFile(t, completedOut)
	writeTestFile(t, failedOut)
	writeTestFile(t, skippedOut)

	failedTask := &model.Task{
		ID:         "A",
		Status:     model.TaskFailed,
		Error:      "boom",
		QueueOrder: 1,
		StartedAt:  new(int64(1)),
		FinishedAt: new(int64(2)),
		FileJobs: []*model.FileJob{
			{ID: "j1", OutputPath: completedOut, Status: model.JobCompleted, Progress: 100},
			{ID: "j2", OutputPath: failedOut, Status: model.JobFailed, Error: "ffmpeg failed", Command: "ffmpeg ...", Progress: 20},
			{ID: "j3", OutputPath: skippedOut, Status: model.JobFailed, Error: "skipped: stopped after previous error"},
		},
	}
	completedTask := &model.Task{
		ID:         "B",
		Status:     model.TaskCompleted,
		QueueOrder: 2,
		FileJobs: []*model.FileJob{
			{ID: "j4", OutputPath: filepath.Join(out, "b.mp4"), Status: model.JobCompleted, Progress: 100},
		},
	}
	queuedTask := &model.Task{
		ID:         "C",
		Status:     model.TaskQueued,
		QueueOrder: 3,
		FileJobs: []*model.FileJob{
			{ID: "j5", OutputPath: filepath.Join(out, "c.mp4"), Status: model.JobQueued},
		},
	}
	runningTask := &model.Task{
		ID:         "D",
		Status:     model.TaskRunning,
		QueueOrder: 4,
		FileJobs: []*model.FileJob{
			{ID: "j6", OutputPath: filepath.Join(out, "d.mp4"), Status: model.JobFailed, Error: "failed"},
			{ID: "j7", OutputPath: filepath.Join(out, "d2.mp4"), Status: model.JobQueued},
		},
	}
	for _, task := range []*model.Task{failedTask, completedTask, queuedTask, runningTask} {
		addTestTask(e, task)
	}

	if got := e.RequeueFailedTasks(); got != 1 {
		t.Fatalf("RequeueFailedTasks() = %d, want 1", got)
	}

	if failedTask.Status != model.TaskQueued || failedTask.Error != "" ||
		failedTask.StartedAt != nil || failedTask.FinishedAt != nil {
		t.Fatalf("failed task not cleanly requeued: %+v", failedTask)
	}
	if failedTask.QueueOrder != 1 {
		t.Fatalf("QueueOrder = %d, want 1", failedTask.QueueOrder)
	}
	if failedTask.FileJobs[0].Status != model.JobCompleted || failedTask.FileJobs[0].Progress != 100 {
		t.Fatalf("completed job should be kept: %+v", failedTask.FileJobs[0])
	}
	for _, job := range failedTask.FileJobs[1:] {
		if job.Status != model.JobQueued || job.Error != "" || job.Command != "" || job.Progress != 0 {
			t.Fatalf("failed/skipped job not reset: %+v", job)
		}
	}
	if _, err := os.Stat(completedOut); err != nil {
		t.Fatalf("completed output should be kept: %v", err)
	}
	for _, path := range []string{failedOut, skippedOut} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("failed output %s should be removed, stat err = %v", path, err)
		}
	}
	if completedTask.Status != model.TaskCompleted || queuedTask.Status != model.TaskQueued ||
		runningTask.Status != model.TaskRunning || runningTask.FileJobs[0].Status != model.JobFailed {
		t.Fatalf("non-eligible tasks changed: completed=%+v queued=%+v running=%+v",
			completedTask, queuedTask, runningTask)
	}

	if got := e.RequeueFailedTasks(); got != 0 {
		t.Fatalf("second RequeueFailedTasks() = %d, want 0", got)
	}

	loaded, err := e.store.LoadTasks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range loaded {
		if task.ID == "A" && (task.Status != model.TaskQueued || task.FileJobs[1].Status != model.JobQueued) {
			t.Fatalf("requeued state not persisted: %+v", task)
		}
	}
}

func TestRequeueFailedTaskResetsCompletedWhenConfigured(t *testing.T) {
	e := newRequeueTestEngine(t, true)
	out := t.TempDir()
	completedOut := filepath.Join(out, "completed.mp4")
	failedOut := filepath.Join(out, "failed.mp4")
	writeTestFile(t, completedOut)
	writeTestFile(t, failedOut)

	task := &model.Task{
		ID:         "A",
		Status:     model.TaskFailed,
		Error:      "boom",
		QueueOrder: 5,
		FileJobs: []*model.FileJob{
			{ID: "j1", OutputPath: completedOut, Status: model.JobCompleted, Progress: 100},
			{ID: "j2", OutputPath: failedOut, Status: model.JobFailed, Error: "err", Command: "cmd"},
		},
	}
	addTestTask(e, task)

	if err := e.RequeueFailedTask("A"); err != nil {
		t.Fatal(err)
	}
	if task.Status != model.TaskQueued || task.Error != "" || task.QueueOrder != 5 {
		t.Fatalf("task not requeued correctly: %+v", task)
	}
	for _, job := range task.FileJobs {
		if job.Status != model.JobQueued || job.Error != "" || job.Command != "" || job.Progress != 0 {
			t.Fatalf("job not fully reset: %+v", job)
		}
	}
	for _, path := range []string{completedOut, failedOut} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("output %s should be removed, stat err = %v", path, err)
		}
	}

	// Repeated requeue of an already-queued task is a no-op.
	if err := e.RequeueFailedTask("A"); err != nil {
		t.Fatalf("second requeue error = %v", err)
	}
	if err := e.RequeueFailedTask("missing"); err == nil {
		t.Fatal("requeue missing task: want error")
	}

	queuedTask := &model.Task{
		ID:     "Q",
		Status: model.TaskQueued,
		FileJobs: []*model.FileJob{
			{ID: "q1", Status: model.JobQueued},
		},
	}
	addTestTask(e, queuedTask)
	if err := e.RequeueFailedTask("Q"); err != nil {
		t.Fatal(err)
	}
	if queuedTask.Status != model.TaskQueued || queuedTask.FileJobs[0].Status != model.JobQueued {
		t.Fatalf("queued task should not change: %+v", queuedTask)
	}
}
