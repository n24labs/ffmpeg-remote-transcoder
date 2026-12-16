// Package upload contains the upload pipeline and its extension points.
//
// rclone is the implemented backend. aliyunpan is reserved as a stub provider
// (see aliyunpan.go) and can be filled in later without touching the engine.
package upload

import (
	"context"
	"errors"
	"fmt"
	"os/exec"

	"ffmpeg-remote-transcoder/internal/config"
)

var ErrNotImplemented = errors.New("not implemented yet")

type Request struct {
	// RemoteDir is the destination directory, e.g. "onedrive:/temp".
	RemoteDir string
	// Source is a local file or directory to upload.
	Source string
	// IsDir indicates Source is a directory whose contents are uploaded.
	IsDir bool
}

type Progress struct {
	Percent float64
}

type Uploader interface {
	Name() string
	Upload(ctx context.Context, req Request, onProgress func(Progress)) error
}

// New selects the uploader configured in upload.tool.
func New(cfg *config.Config) (Uploader, error) {
	if !cfg.Upload.Enable {
		return nil, nil
	}
	switch cfg.Upload.Tool {
	case "rclone":
		if _, err := exec.LookPath("rclone"); err != nil {
			return nil, fmt.Errorf("rclone not found in PATH: %w", err)
		}
		if cfg.Rclone.RemoteDir == "" {
			return nil, errors.New("rclone.remote-dir must not be empty when upload is enabled")
		}
		if cfg.Upload.EnableEncryptUpload {
			if _, err := exec.LookPath("7z"); err != nil {
				return nil, fmt.Errorf("7z not found in PATH: %w", err)
			}
		}
		return &Rclone{RemoteDir: cfg.Rclone.RemoteDir, Binary: "rclone"}, nil
	case "aliyunpan":
		return &Aliyunpan{}, nil
	default:
		return nil, fmt.Errorf("unsupported upload tool: %q", cfg.Upload.Tool)
	}
}
