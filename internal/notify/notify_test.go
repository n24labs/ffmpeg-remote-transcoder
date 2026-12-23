package notify

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	json "encoding/json/v2"

	"ffmpeg-remote-transcoder/internal/config"
	"ffmpeg-remote-transcoder/internal/model"
)

func TestTaskOutcome(t *testing.T) {
	cases := []struct {
		name   string
		jobs   []*model.FileJob
		status string
		want   Outcome
	}{
		{
			name:   "all completed",
			jobs:   []*model.FileJob{{Status: model.JobCompleted}, {Status: model.JobCompleted}},
			status: model.TaskCompleted,
			want:   OutcomeCompleted,
		},
		{
			name:   "all failed",
			jobs:   []*model.FileJob{{Status: model.JobFailed}, {Status: model.JobFailed}},
			status: model.TaskFailed,
			want:   OutcomeFailed,
		},
		{
			name:   "partial",
			jobs:   []*model.FileJob{{Status: model.JobCompleted}, {Status: model.JobFailed}},
			status: model.TaskFailed,
			want:   OutcomePartial,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			task := &model.Task{Status: tc.status, FileJobs: tc.jobs}
			if got := TaskOutcome(task); got != tc.want {
				t.Fatalf("TaskOutcome() = %q, want %q", got, tc.want)
			}
		})
	}
}

func sampleTasks() []*model.Task {
	started := int64(1700000000000)
	finished := int64(1700000060000)
	return []*model.Task{
		{
			ID: "task-1", Template: "t1", TemplateType: "folder",
			InputPath: "/input/a", OutputDir: "/output/a",
			Status: model.TaskCompleted, StartedAt: &started, FinishedAt: &finished,
			FileJobs: []*model.FileJob{
				{ID: "j1", InputPath: "/input/a/1.mp4", OutputPath: "/output/a/1-out.mp4", Status: model.JobCompleted},
				{ID: "j2", InputPath: "/input/a/2.mp4", OutputPath: "/output/a/2-out.mp4", Status: model.JobCompleted},
			},
		},
		{
			ID: "task-2", Template: "t1", TemplateType: "file",
			InputPath: "/input/b.mp4", OutputDir: "/output/b",
			Status: model.TaskFailed, StartedAt: &started, FinishedAt: &finished,
			FileJobs: []*model.FileJob{
				{ID: "j3", InputPath: "/input/b.mp4", OutputPath: "/output/b/b-out.mp4", Status: model.JobFailed, Error: "ffmpeg failed: boom"},
			},
		},
		{
			ID: "task-3", Template: "t1", TemplateType: "folder",
			InputPath: "/input/c", OutputDir: "/output/c",
			Status: model.TaskFailed, StartedAt: &started, FinishedAt: &finished,
			FileJobs: []*model.FileJob{
				{ID: "j4", InputPath: "/input/c/1.mp4", OutputPath: "/output/c/1-out.mp4", Status: model.JobCompleted},
				{ID: "j5", InputPath: "/input/c/2.mp4", OutputPath: "/output/c/2-out.mp4", Status: model.JobFailed, Error: "ffmpeg failed: bad"},
			},
		},
	}
}

func TestRenderTaskMessageAndJSON(t *testing.T) {
	tasks := sampleTasks()
	partial := tasks[2]

	subject, body, contentType, err := renderTask(TaskNotification{Task: partial}, FormatMessage)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(subject, "Task partial: c") {
		t.Fatalf("unexpected subject %q", subject)
	}
	if contentType != "text/plain" {
		t.Fatalf("content type = %q", contentType)
	}
	for _, want := range []string{
		"Transcoder task partial",
		"Jobs: 2 total, 1 completed, 1 failed",
		"Failed jobs:",
		"/input/c/2.mp4",
		"ffmpeg failed: bad",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("message body missing %q:\n%s", want, body)
		}
	}

	subject, body, contentType, err = renderTask(TaskNotification{Task: partial}, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(subject, "Task partial: c") || contentType != "application/json" {
		t.Fatalf("unexpected json subject/content type: %q %q", subject, contentType)
	}
	var payload struct {
		Event   string    `json:"event"`
		Outcome Outcome   `json:"outcome"`
		Counts  JobCounts `json:"counts"`
		Task    struct {
			ID string `json:"id"`
		} `json:"task"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("unmarshal task json: %v\n%s", err, body)
	}
	if payload.Event != "task" || payload.Outcome != OutcomePartial || payload.Counts.Total != 2 ||
		payload.Counts.Completed != 1 || payload.Counts.Failed != 1 || payload.Task.ID != "task-3" {
		t.Fatalf("unexpected task payload: %+v", payload)
	}
}

func TestRenderBatchMessageAndJSON(t *testing.T) {
	tasks := sampleTasks()
	summary := BatchSummary{
		StartedAt:  time.UnixMilli(1700000000000),
		FinishedAt: time.UnixMilli(1700000060000),
		Tasks:      tasks,
	}

	subject, body, contentType, err := renderBatch(summary, FormatMessage)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(subject, "3 tasks (1 completed, 1 failed, 1 partial)") || contentType != "text/plain" {
		t.Fatalf("unexpected batch subject/content type: %q %q", subject, contentType)
	}
	for _, want := range []string{
		"Transcoder batch finished",
		"Tasks: 3 total (1 completed, 1 failed, 1 partial)",
		"Jobs: 5 total (3 completed, 2 failed)",
		"- [completed] /input/a",
		"- [failed] /input/b.mp4",
		"- [partial] /input/c",
		"/input/c/2.mp4",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("batch message missing %q:\n%s", want, body)
		}
	}

	subject, body, contentType, err = renderBatch(summary, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "application/json" {
		t.Fatalf("content type = %q", contentType)
	}
	var payload struct {
		Event  string `json:"event"`
		Counts struct {
			Tasks OutcomeCounts `json:"tasks"`
			Jobs  JobCounts     `json:"jobs"`
		} `json:"counts"`
		Tasks []struct {
			Outcome Outcome   `json:"outcome"`
			Counts  JobCounts `json:"counts"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("unmarshal batch json: %v\n%s", err, body)
	}
	if payload.Event != "batch" || payload.Counts.Tasks != (OutcomeCounts{Total: 3, Completed: 1, Failed: 1, Partial: 1}) ||
		payload.Counts.Jobs != (JobCounts{Total: 5, Completed: 3, Failed: 2}) || len(payload.Tasks) != 3 {
		t.Fatalf("unexpected batch payload: %+v", payload)
	}
	if payload.Tasks[2].Outcome != OutcomePartial || payload.Tasks[2].Counts.Failed != 1 {
		t.Fatalf("unexpected third task payload: %+v", payload.Tasks[2])
	}
}

type stubChannel struct {
	name     string
	mode     string
	tasks    int
	batches  int
	taskErr  error
	batchErr error
}

func (s *stubChannel) Name() string { return s.name }
func (s *stubChannel) Mode() string { return s.mode }
func (s *stubChannel) NotifyTask(context.Context, TaskNotification) error {
	s.tasks++
	return s.taskErr
}
func (s *stubChannel) NotifyBatch(context.Context, BatchSummary) error {
	s.batches++
	return s.batchErr
}

func TestMultiRoutesByMode(t *testing.T) {
	perTask := &stubChannel{name: "per", mode: ModePerTask}
	batch := &stubChannel{name: "batch", mode: ModeBatch}
	failing := &stubChannel{name: "failing", mode: ModePerTask, taskErr: errors.New("smtp down")}
	m := &Multi{channels: []channel{perTask, batch, failing}}

	err := m.NotifyTask(context.Background(), TaskNotification{Task: sampleTasks()[0]})
	if err == nil || !strings.Contains(err.Error(), "failing") || !strings.Contains(err.Error(), "smtp down") {
		t.Fatalf("expected failing channel error, got %v", err)
	}
	if perTask.tasks != 1 || failing.tasks != 1 || batch.tasks != 0 {
		t.Fatalf("unexpected task call counts: per=%d failing=%d batch=%d", perTask.tasks, failing.tasks, batch.tasks)
	}

	err = m.NotifyBatch(context.Background(), BatchSummary{Tasks: sampleTasks()})
	if err != nil {
		t.Fatalf("NotifyBatch returned unexpected error: %v", err)
	}
	if batch.batches != 1 || perTask.batches != 0 || failing.batches != 0 {
		t.Fatalf("unexpected batch call counts: batch=%d per=%d failing=%d", batch.batches, perTask.batches, failing.batches)
	}
}

func TestEmailChannelSendsTaskAndRespectsMode(t *testing.T) {
	srv := startFakeSMTP(t)
	defer srv.close()

	ch, err := newEmailChannel(config.EmailConfig{
		Mode:       ModePerTask,
		Format:     FormatJSON,
		SMTPServer: srv.addr(),
		Mail:       "from@example.com",
		Recipient:  []string{"to@example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.NotifyBatch(context.Background(), BatchSummary{Tasks: sampleTasks()}); err != nil {
		t.Fatal(err)
	}
	select {
	case mail := <-srv.messages:
		t.Fatalf("per-task channel sent batch mail: %s", mail)
	case <-time.After(100 * time.Millisecond):
	}

	if err := ch.NotifyTask(context.Background(), TaskNotification{Task: sampleTasks()[2]}); err != nil {
		t.Fatal(err)
	}
	mail := srv.nextMail(t)
	if !strings.Contains(mail, "Subject: [Transcoder] Task partial: c") {
		t.Fatalf("unexpected subject in mail:\n%s", mail)
	}
	if !strings.Contains(mail, "Content-Type: application/json; charset=UTF-8") {
		t.Fatalf("unexpected content type in mail:\n%s", mail)
	}
	_, body, ok := strings.Cut(mail, "\r\n\r\n")
	if !ok {
		t.Fatalf("mail missing body separator:\n%s", mail)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("mail body is not valid json: %v\n%s", err, body)
	}
}

func TestSMTPAddress(t *testing.T) {
	cases := []struct {
		in, addr, host string
	}{
		{"smtp.example.com", "smtp.example.com:587", "smtp.example.com"},
		{"smtp.example.com:465", "smtp.example.com:465", "smtp.example.com"},
		{"127.0.0.1:1025", "127.0.0.1:1025", "127.0.0.1"},
	}
	for _, tc := range cases {
		addr, host, err := smtpAddress(tc.in)
		if err != nil {
			t.Fatalf("smtpAddress(%q) error: %v", tc.in, err)
		}
		if addr != tc.addr || host != tc.host {
			t.Fatalf("smtpAddress(%q) = %q/%q, want %q/%q", tc.in, addr, host, tc.addr, tc.host)
		}
	}
}

type fakeSMTP struct {
	ln       net.Listener
	messages chan string
	mu       sync.Mutex
}

func startFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeSMTP{ln: ln, messages: make(chan string, 8)}
	go s.serve()
	return s
}

func (s *fakeSMTP) addr() string { return s.ln.Addr().String() }
func (s *fakeSMTP) close()       { _ = s.ln.Close() }

func (s *fakeSMTP) nextMail(t *testing.T) string {
	t.Helper()
	select {
	case msg := <-s.messages:
		return msg
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for SMTP message")
		return ""
	}
}

func (s *fakeSMTP) serve() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *fakeSMTP) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	write := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
	write("220 localhost ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			write("250 localhost")
		case strings.HasPrefix(cmd, "MAIL FROM"):
			write("250 OK")
		case strings.HasPrefix(cmd, "RCPT TO"):
			write("250 OK")
		case cmd == "DATA":
			write("354 End data with <CR><LF>.<CR><LF>")
			var data strings.Builder
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if line == ".\r\n" || line == ".\n" {
					break
				}
				data.WriteString(line)
			}
			s.messages <- data.String()
			write("250 OK")
		case cmd == "QUIT":
			write("221 Bye")
			return
		default:
			write("250 OK")
		}
	}
}
