package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"

	"ffmpeg-remote-transcoder/internal/config"
	"ffmpeg-remote-transcoder/internal/engine"
	"ffmpeg-remote-transcoder/internal/ffmpeg"
	"ffmpeg-remote-transcoder/internal/httpapi"
	"ffmpeg-remote-transcoder/internal/hub"
	"ffmpeg-remote-transcoder/internal/notify"
	"ffmpeg-remote-transcoder/internal/store"
	"ffmpeg-remote-transcoder/internal/template"
	"ffmpeg-remote-transcoder/internal/upload"
	"ffmpeg-remote-transcoder/web"
)

// baseURLPath is injected at build time:
//
//	go build -ldflags "-X main.baseURLPath=/transcoder/"
var baseURLPath = "/"

func main() {
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintln(out, "Usage: transcoder -c config.yaml")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Options:")
		flag.PrintDefaults()
	}
	configPath := flag.String("c", "config.yaml", "path to config.yaml")
	flag.Parse()

	if err := run(*configPath); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.Workspace, 0o755); err != nil {
		return fmt.Errorf("create workspace: %w", err)
	}
	templates, err := template.Load(cfg.FFmpeg.CommandTemplateFile, cfg.Workspace)
	if err != nil {
		return err
	}
	tools, err := ffmpeg.Resolve(cfg.FFmpeg.InstallPath)
	if err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(cfg.Workspace, "transcoder.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	uploader, err := upload.New(cfg)
	if err != nil {
		return err
	}
	notifier, err := notify.New(cfg)
	if err != nil {
		return err
	}

	var eng *engine.Engine
	h := hub.New(func() any {
		if eng == nil {
			return nil
		}
		return eng.Snapshot()
	})
	eng, err = engine.New(cfg, templates, tools, st, h, uploader, notifier)
	if err != nil {
		return err
	}

	api := httpapi.New(cfg, eng, h, templates, web.Dist(), baseURLPath)
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("transcoder starting",
		"config", configPath,
		"templates", len(templates.List()),
		"workspace", cfg.Workspace,
		"maxTranscodingJob", cfg.MaxTranscodingJob,
		"maxUploadingJob", cfg.Upload.MaxUploadingJob,
	)

	serveErr := httpapi.Run(ctx, api, addr)
	eng.Cancel()
	return serveErr
}
