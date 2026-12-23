// Package notify sends task and batch notifications to configured channels.
package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"ffmpeg-remote-transcoder/internal/config"
	"ffmpeg-remote-transcoder/internal/model"
)

const (
	ModeBatch   = "batch"
	ModePerTask = "per-task"

	FormatMessage = "message"
	FormatJSON    = "json"
)

// TaskNotification is sent for a single task when it reaches a terminal state.
type TaskNotification struct {
	Task *model.Task
}

// BatchSummary is sent once when every task in a batch has reached a terminal
// state.
type BatchSummary struct {
	StartedAt  time.Time
	FinishedAt time.Time
	Tasks      []*model.Task
}

type Notifier interface {
	NotifyTask(ctx context.Context, n TaskNotification) error
	NotifyBatch(ctx context.Context, s BatchSummary) error
}

// Noop is the default notifier when notifications are disabled.
type Noop struct{}

func (Noop) NotifyTask(context.Context, TaskNotification) error { return nil }
func (Noop) NotifyBatch(context.Context, BatchSummary) error    { return nil }

type channel interface {
	Name() string
	Mode() string
	NotifyTask(ctx context.Context, n TaskNotification) error
	NotifyBatch(ctx context.Context, s BatchSummary) error
}

// Multi fans notifications out to the channels matching the requested mode.
type Multi struct {
	channels []channel
}

func (m *Multi) NotifyTask(ctx context.Context, n TaskNotification) error {
	var errs []error
	for _, ch := range m.channels {
		if ch.Mode() != ModePerTask {
			continue
		}
		if err := ch.NotifyTask(ctx, n); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ch.Name(), err))
		}
	}
	return errors.Join(errs...)
}

func (m *Multi) NotifyBatch(ctx context.Context, s BatchSummary) error {
	var errs []error
	for _, ch := range m.channels {
		if ch.Mode() != ModeBatch {
			continue
		}
		if err := ch.NotifyBatch(ctx, s); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ch.Name(), err))
		}
	}
	return errors.Join(errs...)
}

// New builds the notifier from config. Notifications are disabled unless
// notify.enable is true.
func New(cfg *config.Config) (Notifier, error) {
	if cfg == nil || !cfg.Notify.Enable {
		return Noop{}, nil
	}
	var channels []channel
	seen := make(map[string]struct{}, len(cfg.Notify.Channel))
	for _, raw := range cfg.Notify.Channel {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			return nil, fmt.Errorf("duplicate notify channel: %q", raw)
		}
		seen[name] = struct{}{}
		switch name {
		case "email":
			ch, err := newEmailChannel(cfg.Email)
			if err != nil {
				return nil, fmt.Errorf("notify channel email: %w", err)
			}
			channels = append(channels, ch)
		default:
			return nil, fmt.Errorf("unsupported notify channel: %q", raw)
		}
	}
	if len(channels) == 0 {
		return nil, errors.New("notify.enable is true but no notify channel is configured")
	}
	return &Multi{channels: channels}, nil
}
