// Package notify defines the notification extension point.
//
// Notifications are intentionally not implemented yet. Two modes are planned:
//   - per-task notifications: task failed, task succeeded (and upload succeeded
//     when upload is enabled);
//   - batch notifications: one summary sent after a Start -> finish cycle.
//
// A future implementation only needs to implement Notifier and be wired in New.
package notify

import (
	"context"
	"time"

	"ffmpeg-remote-transcoder/internal/config"
	"ffmpeg-remote-transcoder/internal/model"
)

type TaskNotification struct {
	Task *model.Task
}

type BatchSummary struct {
	Total      int
	Succeeded  int
	Failed     int
	StartedAt  time.Time
	FinishedAt time.Time
	Tasks      []*model.Task
}

type Notifier interface {
	NotifyTask(ctx context.Context, n TaskNotification) error
	NotifyBatch(ctx context.Context, s BatchSummary) error
}

// Noop is the default notifier used until a real notification backend is added.
type Noop struct{}

func (Noop) NotifyTask(context.Context, TaskNotification) error { return nil }
func (Noop) NotifyBatch(context.Context, BatchSummary) error    { return nil }

// New returns the notifier selected by config. The notify section of config.yaml
// is reserved for future configuration.
func New(*config.Config) Notifier {
	return Noop{}
}
