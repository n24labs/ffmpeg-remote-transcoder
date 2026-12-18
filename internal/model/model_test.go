package model

import "testing"

func TestResetUnfinishedJobs(t *testing.T) {
	eta := 12.5
	upload := 30.0
	started := int64(1000)
	finished := int64(2000)
	uploadStarted := int64(1500)
	task := &Task{
		Error: "stale task error",
		FileJobs: []*FileJob{
			{ID: "done", Status: JobCompleted, Progress: 100},
			{
				ID: "failed", Status: JobFailed, Error: "output file already exists",
				Progress: 40, Speed: 1.2, Elapsed: 3, ETA: &eta,
				UploadProgress: &upload, UploadElapsed: 5,
				UploadStartedAt: &uploadStarted, StartedAt: &started, FinishedAt: &finished,
				Duration: 60,
			},
			{ID: "active", Status: JobTranscoding, Progress: 10, StartedAt: &started},
		},
	}

	task.ResetUnfinishedJobs()

	done := task.FileJobs[0]
	if done.Status != JobCompleted || done.Progress != 100 {
		t.Fatalf("completed job was modified: %+v", done)
	}
	for _, job := range task.FileJobs[1:] {
		if job.Status != JobQueued || job.Error != "" || job.Progress != 0 || job.Speed != 0 ||
			job.Elapsed != 0 || job.ETA != nil || job.UploadProgress != nil || job.UploadElapsed != 0 ||
			job.UploadStartedAt != nil || job.StartedAt != nil || job.FinishedAt != nil || job.Duration != 0 {
			t.Fatalf("job %s was not fully reset: %+v", job.ID, job)
		}
	}
}

func TestResetAllJobs(t *testing.T) {
	task := &Task{
		FileJobs: []*FileJob{
			{ID: "done", Status: JobCompleted, Progress: 100},
			{ID: "failed", Status: JobFailed, Error: "boom"},
		},
	}

	task.ResetAllJobs()

	for _, job := range task.FileJobs {
		if job.Status != JobQueued || job.Error != "" || job.Progress != 0 {
			t.Fatalf("job %s was not reset: %+v", job.ID, job)
		}
	}
}
