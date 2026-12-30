package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadPathDefaultsAndRequiredTemplate(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, "ffmpeg:\n  command-template-file: tmpl.yaml\n")

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Workspace != filepath.Clean(dir) {
		t.Fatalf("Workspace = %q, want config dir %q", cfg.Workspace, dir)
	}
	if cfg.InitialSelectPath != "" {
		t.Fatalf("InitialSelectPath = %q, want empty", cfg.InitialSelectPath)
	}
	if cfg.FFmpeg.InstallPath != "" {
		t.Fatalf("InstallPath = %q, want empty", cfg.FFmpeg.InstallPath)
	}
	if want := filepath.Join(dir, "tmpl.yaml"); cfg.FFmpeg.CommandTemplateFile != want {
		t.Fatalf("CommandTemplateFile = %q, want %q", cfg.FFmpeg.CommandTemplateFile, want)
	}
}

func TestLoadRelativePathsResolveAgainstWorkspace(t *testing.T) {
	dir := t.TempDir()
	ws := filepath.Join(dir, "ws")
	if err := os.MkdirAll(filepath.Join(ws, "input"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := writeConfig(t, dir, `workspace: './ws'
initial-select-path: 'input'
ffmpeg:
  install-path: 'tools/ffmpeg'
  command-template-file: '../tmpl.yaml'
`)
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Workspace != ws {
		t.Fatalf("Workspace = %q, want %q", cfg.Workspace, ws)
	}
	if want := filepath.Join(ws, "input"); cfg.InitialSelectPath != want {
		t.Fatalf("InitialSelectPath = %q, want %q", cfg.InitialSelectPath, want)
	}
	if want := filepath.Join(ws, "tools", "ffmpeg"); cfg.FFmpeg.InstallPath != want {
		t.Fatalf("InstallPath = %q, want %q", cfg.FFmpeg.InstallPath, want)
	}
	if want := filepath.Join(dir, "tmpl.yaml"); cfg.FFmpeg.CommandTemplateFile != want {
		t.Fatalf("CommandTemplateFile = %q, want %q", cfg.FFmpeg.CommandTemplateFile, want)
	}
}

func TestLoadAbsolutePathsArePreserved(t *testing.T) {
	dir := t.TempDir()
	ws := filepath.Join(dir, "elsewhere", "ws")
	input := filepath.Join(dir, "elsewhere", "input")
	if err := os.MkdirAll(input, 0o755); err != nil {
		t.Fatal(err)
	}
	install := filepath.Join(dir, "bin")
	tmpl := filepath.Join(dir, "templates", "tmpl.yaml")
	cfgPath := writeConfig(t, dir, fmt.Sprintf(`workspace: '%s'
initial-select-path: '%s'
ffmpeg:
  install-path: '%s'
  command-template-file: '%s'
`, ws, input, install, tmpl))

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Workspace != ws {
		t.Fatalf("Workspace = %q, want %q", cfg.Workspace, ws)
	}
	if cfg.InitialSelectPath != input {
		t.Fatalf("InitialSelectPath = %q, want %q", cfg.InitialSelectPath, input)
	}
	if cfg.FFmpeg.InstallPath != install {
		t.Fatalf("InstallPath = %q, want %q", cfg.FFmpeg.InstallPath, install)
	}
	if cfg.FFmpeg.CommandTemplateFile != tmpl {
		t.Fatalf("CommandTemplateFile = %q, want %q", cfg.FFmpeg.CommandTemplateFile, tmpl)
	}
}

func TestLoadRequiresCommandTemplateFile(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{name: "missing", content: "host: 127.0.0.1\n"},
		{name: "blank", content: "ffmpeg:\n  command-template-file: '   '\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfgPath := writeConfig(t, t.TempDir(), tc.content)
			_, err := Load(cfgPath)
			if err == nil || !strings.Contains(err.Error(), "ffmpeg.command-template-file must not be empty") {
				t.Fatalf("Load error = %v, want command-template-file validation error", err)
			}
		})
	}
}

func TestLoadMaxJobSettings(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, "ffmpeg:\n  command-template-file: tmpl.yaml\n")
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxTranscodingJob != 1 || cfg.Upload.MaxUploadingJob != 1 {
		t.Fatalf("defaults = %d/%d, want 1/1", cfg.MaxTranscodingJob, cfg.Upload.MaxUploadingJob)
	}

	cfgPath = writeConfig(t, dir, "max-transcoding-job: 3\nupload:\n  max-uploading-job: 2\nffmpeg:\n  command-template-file: tmpl.yaml\n")
	cfg, err = Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxTranscodingJob != 3 || cfg.Upload.MaxUploadingJob != 2 {
		t.Fatalf("loaded = %d/%d, want 3/2", cfg.MaxTranscodingJob, cfg.Upload.MaxUploadingJob)
	}

	for _, tc := range []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "legacy max-job",
			content: "max-job: 2\nffmpeg:\n  command-template-file: tmpl.yaml\n",
			wantErr: "max-job has been renamed to max-transcoding-job",
		},
		{
			name:    "zero transcoding",
			content: "max-transcoding-job: 0\nffmpeg:\n  command-template-file: tmpl.yaml\n",
			wantErr: "max-transcoding-job must be >= 1",
		},
		{
			name:    "zero uploading",
			content: "upload:\n  max-uploading-job: 0\nffmpeg:\n  command-template-file: tmpl.yaml\n",
			wantErr: "upload.max-uploading-job must be >= 1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfgPath := writeConfig(t, t.TempDir(), tc.content)
			_, err := Load(cfgPath)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoadRequeueFailedResetOption(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, "ffmpeg:\n  command-template-file: tmpl.yaml\n")
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EnableResetCompletedJobsOnRequeueFailed {
		t.Fatal("EnableResetCompletedJobsOnRequeueFailed default should be false")
	}

	cfgPath = writeConfig(t, dir, "enable-reset-completed-jobs-on-requeue-failed: true\nffmpeg:\n  command-template-file: tmpl.yaml\n")
	cfg, err = Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.EnableResetCompletedJobsOnRequeueFailed {
		t.Fatal("EnableResetCompletedJobsOnRequeueFailed should be true")
	}
}

func TestLoadVapourSynthSource(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, "vapour-synth:\n  source: ' UV '\nffmpeg:\n  command-template-file: tmpl.yaml\n")
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.VapourSynth.Source != "uv" {
		t.Fatalf("VapourSynth.Source = %q, want uv", cfg.VapourSynth.Source)
	}

	cfgPath = writeConfig(t, dir, "vapour-synth:\n  source: 'portable'\nffmpeg:\n  command-template-file: tmpl.yaml\n")
	_, err = Load(cfgPath)
	if err == nil || !strings.Contains(err.Error(), `vapour-synth.source must be empty or "uv"`) {
		t.Fatalf("Load error = %v, want vapour-synth.source validation error", err)
	}
}

func TestLoadInitialSelectPathRelativeToWorkspaceMustExist(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, `workspace: './ws'
initial-select-path: 'missing'
ffmpeg:
  command-template-file: 'tmpl.yaml'
`)
	_, err := Load(cfgPath)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(dir, "ws", "missing")) {
		t.Fatalf("Load error = %v, want path resolved against workspace", err)
	}
}
