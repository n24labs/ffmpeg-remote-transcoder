package notify

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"encoding/json/jsontext"
	json "encoding/json/v2"

	"ffmpeg-remote-transcoder/internal/model"
)

type Outcome string

const (
	OutcomeCompleted Outcome = "completed"
	OutcomeFailed    Outcome = "failed"
	OutcomePartial   Outcome = "partial"
)

type JobCounts struct {
	Total     int `json:"total"`
	Completed int `json:"completed"`
	Failed    int `json:"failed"`
}

type OutcomeCounts struct {
	Total     int `json:"total"`
	Completed int `json:"completed"`
	Failed    int `json:"failed"`
	Partial   int `json:"partial"`
}

type taskPayload struct {
	Event     string      `json:"event"`
	Timestamp string      `json:"timestamp"`
	Outcome   Outcome     `json:"outcome"`
	Counts    JobCounts   `json:"counts"`
	Task      *model.Task `json:"task"`
}

type batchCountsPayload struct {
	Tasks OutcomeCounts `json:"tasks"`
	Jobs  JobCounts     `json:"jobs"`
}

type batchTaskPayload struct {
	Outcome Outcome     `json:"outcome"`
	Counts  JobCounts   `json:"counts"`
	Task    *model.Task `json:"task"`
}

type batchPayload struct {
	Event      string             `json:"event"`
	Timestamp  string             `json:"timestamp"`
	StartedAt  string             `json:"startedAt"`
	FinishedAt string             `json:"finishedAt"`
	Counts     batchCountsPayload `json:"counts"`
	Tasks      []batchTaskPayload `json:"tasks"`
}

func CountJobs(task *model.Task) JobCounts {
	var c JobCounts
	if task == nil {
		return c
	}
	for _, job := range task.FileJobs {
		c.Total++
		switch job.Status {
		case model.JobCompleted:
			c.Completed++
		case model.JobFailed:
			c.Failed++
		}
	}
	return c
}

// TaskOutcome classifies a terminal task: all jobs completed, all jobs failed,
// or a mix of completed and failed jobs.
func TaskOutcome(task *model.Task) Outcome {
	c := CountJobs(task)
	switch {
	case c.Total > 0 && c.Completed == c.Total:
		return OutcomeCompleted
	case c.Completed > 0 && c.Failed > 0:
		return OutcomePartial
	case c.Failed > 0:
		return OutcomeFailed
	case task != nil && task.Status == model.TaskCompleted:
		return OutcomeCompleted
	default:
		return OutcomeFailed
	}
}

func renderTask(n TaskNotification, format string) (subject, body, contentType string, err error) {
	if n.Task == nil {
		return "", "", "", fmt.Errorf("notify task is nil")
	}
	task := n.Task
	outcome := TaskOutcome(task)
	counts := CountJobs(task)
	name := taskName(task)
	subject = sanitizeHeader(fmt.Sprintf("[Transcoder] Task %s: %s", outcome, name))

	if format == FormatJSON {
		payload := taskPayload{
			Event:     "task",
			Timestamp: time.Now().Format(time.RFC3339),
			Outcome:   outcome,
			Counts:    counts,
			Task:      task,
		}
		data, err := marshalIndented(payload)
		if err != nil {
			return "", "", "", err
		}
		return subject, string(data) + "\n", "application/json", nil
	}
	return subject, renderTaskMessage(task, outcome, counts), "text/plain", nil
}

func renderBatch(s BatchSummary, format string) (subject, body, contentType string, err error) {
	outcomes, jobs := summarizeBatch(s.Tasks)
	subject = sanitizeHeader(fmt.Sprintf(
		"[Transcoder] Batch finished: %d tasks (%d completed, %d failed, %d partial)",
		outcomes.Total, outcomes.Completed, outcomes.Failed, outcomes.Partial,
	))

	if format == FormatJSON {
		payload := batchPayload{
			Event:      "batch",
			Timestamp:  time.Now().Format(time.RFC3339),
			StartedAt:  formatTime(s.StartedAt),
			FinishedAt: formatTime(s.FinishedAt),
			Counts:     batchCountsPayload{Tasks: outcomes, Jobs: jobs},
			Tasks:      make([]batchTaskPayload, 0, len(s.Tasks)),
		}
		for _, task := range s.Tasks {
			if task == nil {
				continue
			}
			payload.Tasks = append(payload.Tasks, batchTaskPayload{
				Outcome: TaskOutcome(task),
				Counts:  CountJobs(task),
				Task:    task,
			})
		}
		data, err := marshalIndented(payload)
		if err != nil {
			return "", "", "", err
		}
		return subject, string(data) + "\n", "application/json", nil
	}
	return subject, renderBatchMessage(s, outcomes, jobs), "text/plain", nil
}

func summarizeBatch(tasks []*model.Task) (OutcomeCounts, JobCounts) {
	var outcomes OutcomeCounts
	var jobs JobCounts
	for _, task := range tasks {
		if task == nil {
			continue
		}
		outcomes.Total++
		switch TaskOutcome(task) {
		case OutcomeCompleted:
			outcomes.Completed++
		case OutcomePartial:
			outcomes.Partial++
		default:
			outcomes.Failed++
		}
		counts := CountJobs(task)
		jobs.Total += counts.Total
		jobs.Completed += counts.Completed
		jobs.Failed += counts.Failed
	}
	return outcomes, jobs
}

func renderTaskMessage(task *model.Task, outcome Outcome, counts JobCounts) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Transcoder task %s\n\n", outcome)
	fmt.Fprintf(&b, "Task: %s\n", task.InputPath)
	fmt.Fprintf(&b, "ID: %s\n", task.ID)
	fmt.Fprintf(&b, "Template: %s (%s)\n", task.Template, task.TemplateType)
	fmt.Fprintf(&b, "Output: %s\n", task.OutputDir)
	fmt.Fprintf(&b, "Upload: %s\n", yesNo(task.Upload))
	fmt.Fprintf(&b, "Jobs: %d total, %d completed, %d failed\n", counts.Total, counts.Completed, counts.Failed)
	if task.StartedAt != nil {
		fmt.Fprintf(&b, "Started: %s\n", formatUnixMilli(*task.StartedAt))
	}
	if task.FinishedAt != nil {
		fmt.Fprintf(&b, "Finished: %s\n", formatUnixMilli(*task.FinishedAt))
	}
	if counts.Failed == 0 && task.Error != "" {
		fmt.Fprintf(&b, "Error: %s\n", task.Error)
	}
	appendFailedJobs(&b, []*model.Task{task})
	return b.String()
}

func renderBatchMessage(s BatchSummary, outcomes OutcomeCounts, jobs JobCounts) string {
	var b strings.Builder
	b.WriteString("Transcoder batch finished\n\n")
	fmt.Fprintf(&b, "Tasks: %d total (%d completed, %d failed, %d partial)\n",
		outcomes.Total, outcomes.Completed, outcomes.Failed, outcomes.Partial)
	fmt.Fprintf(&b, "Jobs: %d total (%d completed, %d failed)\n", jobs.Total, jobs.Completed, jobs.Failed)
	if !s.StartedAt.IsZero() {
		fmt.Fprintf(&b, "Started: %s\n", formatTime(s.StartedAt))
	}
	if !s.FinishedAt.IsZero() {
		fmt.Fprintf(&b, "Finished: %s\n", formatTime(s.FinishedAt))
	}
	if len(s.Tasks) > 0 {
		b.WriteString("\nTasks:\n")
		for _, task := range s.Tasks {
			if task == nil {
				continue
			}
			c := CountJobs(task)
			fmt.Fprintf(&b, "- [%s] %s (%s, %d/%d jobs, %d failed)\n",
				TaskOutcome(task), task.InputPath, task.Template, c.Completed, c.Total, c.Failed)
		}
		appendFailedJobs(&b, s.Tasks)
	}
	return b.String()
}

func appendFailedJobs(b *strings.Builder, tasks []*model.Task) {
	type failedJob struct {
		inputPath string
		errText   string
	}
	var failed []failedJob
	for _, task := range tasks {
		if task == nil {
			continue
		}
		for _, job := range task.FileJobs {
			if job.Status != model.JobFailed {
				continue
			}
			msg := strings.TrimSpace(job.Error)
			if msg == "" {
				msg = "failed"
			}
			msg = strings.ReplaceAll(msg, "\r\n", "\n")
			msg = strings.ReplaceAll(msg, "\r", "\n")
			msg = strings.ReplaceAll(msg, "\n", "\n  ")
			failed = append(failed, failedJob{inputPath: job.InputPath, errText: msg})
		}
	}
	if len(failed) == 0 {
		return
	}
	b.WriteString("\nFailed jobs:\n")
	for _, f := range failed {
		fmt.Fprintf(b, "- %s\n  %s\n", f.inputPath, f.errText)
	}
}

func taskName(task *model.Task) string {
	if task == nil {
		return "unknown"
	}
	if name := filepath.Base(task.InputPath); name != "" && name != "." && name != string(filepath.Separator) {
		return name
	}
	if task.ID != "" {
		return task.ID
	}
	return "unknown"
}

func sanitizeHeader(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func formatUnixMilli(ms int64) string {
	return time.UnixMilli(ms).Format(time.RFC3339)
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

func marshalIndented(v any) ([]byte, error) {
	data, err := json.Marshal(v, jsontext.Multiline(true), jsontext.WithIndent("  "))
	if err != nil {
		return nil, fmt.Errorf("marshal notification: %w", err)
	}
	return data, nil
}
