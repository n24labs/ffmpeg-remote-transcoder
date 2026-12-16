package upload

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	json "encoding/json/v2"
)

type Rclone struct {
	RemoteDir string
	Binary    string
}

func (r *Rclone) Name() string { return "rclone" }

type rcloneLogLine struct {
	Level string `json:"level"`
	Msg   string `json:"msg"`
	Stats *struct {
		Bytes      int64    `json:"bytes"`
		TotalBytes int64    `json:"totalBytes"`
		ETA        *float64 `json:"eta"`
		Speed      float64  `json:"speed"`
	} `json:"stats"`
}

func (r *Rclone) Upload(ctx context.Context, req Request, onProgress func(Progress)) error {
	remoteDir := req.RemoteDir
	if remoteDir == "" {
		remoteDir = r.RemoteDir
	}

	args := []string{"--use-json-log", "--log-level", "INFO", "--stats", "500ms", "--stats-one-line"}
	if req.IsDir {
		args = append(args, "copy", req.Source, remoteDir)
	} else {
		dest := strings.TrimRight(remoteDir, "/\\") + "/" + filepath.Base(req.Source)
		args = append(args, "copyto", req.Source, dest)
	}

	cmd := exec.CommandContext(ctx, r.Binary, args...)
	cmd.WaitDelay = 5 * time.Second
	cmd.Stdout = io.Discard
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("create rclone stderr pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start rclone: %w", err)
	}

	var (
		mu       sync.Mutex
		messages []string
	)
	addMessage := func(msg string) {
		msg = strings.TrimSpace(msg)
		if msg == "" {
			return
		}
		mu.Lock()
		messages = append(messages, msg)
		if len(messages) > 10 {
			messages = messages[len(messages)-10:]
		}
		mu.Unlock()
	}

	scanner := bufio.NewScanner(stderr)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry rcloneLogLine
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			addMessage(line)
			continue
		}
		if entry.Stats != nil && entry.Stats.TotalBytes > 0 && onProgress != nil {
			percent := float64(entry.Stats.Bytes) / float64(entry.Stats.TotalBytes) * 100
			percent = min(max(percent, 0), 100)
			onProgress(Progress{Percent: percent})
		}
		if strings.EqualFold(entry.Level, "error") || strings.EqualFold(entry.Level, "critical") || strings.EqualFold(entry.Level, "fatal") {
			addMessage(entry.Msg)
		}
	}

	waitErr := cmd.Wait()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if waitErr != nil {
		mu.Lock()
		detail := strings.Join(messages, "; ")
		mu.Unlock()
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			if detail != "" {
				return fmt.Errorf("rclone exited with code %d: %s", exitErr.ExitCode(), detail)
			}
			return fmt.Errorf("rclone exited with code %d", exitErr.ExitCode())
		}
		return fmt.Errorf("rclone failed: %w", waitErr)
	}
	if onProgress != nil {
		onProgress(Progress{Percent: 100})
	}
	return nil
}
