// Package upload contains the upload pipeline backends.
//
// rclone and aliyunpan are the implemented backends; each one resolves its
// remote destination from config so the engine does not need tool-specific
// knowledge.
package upload

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"ffmpeg-remote-transcoder/internal/config"
)

type Request struct {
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
	if cfg.Upload.EnableEncryptUpload {
		if _, err := exec.LookPath("7z"); err != nil {
			return nil, fmt.Errorf("7z not found in PATH: %w", err)
		}
	}
	switch cfg.Upload.Tool {
	case "rclone":
		if _, err := exec.LookPath("rclone"); err != nil {
			return nil, fmt.Errorf("rclone not found in PATH: %w", err)
		}
		if cfg.Rclone.RemoteDir == "" {
			return nil, errors.New("rclone.remote-dir must not be empty when upload is enabled")
		}
		return &Rclone{RemoteDir: cfg.Rclone.RemoteDir, Binary: "rclone"}, nil
	case "aliyunpan":
		binary, err := exec.LookPath("aliyunpan")
		if err != nil {
			return nil, fmt.Errorf("aliyunpan not found in PATH: %w", err)
		}
		uid := strings.TrimSpace(cfg.Aliyunpan.UID)
		driveID := strings.TrimSpace(cfg.Aliyunpan.DriveID)
		remoteDir := strings.TrimSpace(cfg.Aliyunpan.RemoteDir)
		if uid == "" || driveID == "" || remoteDir == "" {
			return nil, errors.New("aliyunpan.uid, aliyunpan.drive-id and aliyunpan.remote-dir must be set when upload is enabled")
		}
		return &Aliyunpan{
			Binary:    binary,
			UID:       uid,
			DriveID:   driveID,
			RemoteDir: remoteDir,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported upload tool: %q", cfg.Upload.Tool)
	}
}
