package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	yaml "gopkg.in/yaml.v3"
)

type Config struct {
	Host string     `yaml:"host"`
	Port int        `yaml:"port"`
	Auth AuthConfig `yaml:"auth"`

	// Workspace holds temporary files and the SQLite database. Empty means the
	// directory containing the config file. Relative paths are resolved against
	// BaseDir; all other relative paths are resolved against Workspace.
	Workspace string `yaml:"workspace"`

	// InitialSelectPath is the starting directory for the server-side file/folder
	// browser. Empty means starting from the filesystem roots. Relative paths are
	// resolved against Workspace.
	InitialSelectPath string `yaml:"initial-select-path"`

	// MaxTranscodingJob is the maximum number of File Jobs transcoding at the
	// same time (not Tasks).
	MaxTranscodingJob int `yaml:"max-transcoding-job"`

	// LegacyMaxJob catches the removed "max-job" key so old configs fail loudly
	// instead of silently falling back to the default.
	LegacyMaxJob *int `yaml:"max-job"`

	// DisableSkipErrorJob: true stops the whole batch on the first failed File Job,
	// false (default) continues with the remaining jobs.
	DisableSkipErrorJob bool `yaml:"disable-skip-error-job"`

	// EnableAutoHideCompletedTasks: true hides/removes completed tasks automatically;
	// false (default) keeps them until Clear.
	EnableAutoHideCompletedTasks bool `yaml:"enable-auto-hide-completed-tasks"`

	// EnableResetCompletedJobsOnCancel: true resets every job, including completed
	// ones, when Cancel is pressed so the task restarts from scratch; false
	// (default) only resets unfinished jobs and keeps completed ones.
	EnableResetCompletedJobsOnCancel bool `yaml:"enable-reset-completed-jobs-on-cancel"`

	// EnableResetCompletedJobsOnRequeueFailed: true resets every job, including
	// completed ones, when a failed task is requeued so it restarts from scratch;
	// false (default) only resets failed jobs and keeps completed ones.
	EnableResetCompletedJobsOnRequeueFailed bool `yaml:"enable-reset-completed-jobs-on-requeue-failed"`

	Upload      UploadConfig      `yaml:"upload"`
	FFmpeg      FFmpegConfig      `yaml:"ffmpeg"`
	VapourSynth VapourSynthConfig `yaml:"vapour-synth"`
	Rclone      RcloneConfig      `yaml:"rclone"`
	Aliyunpan   AliyunpanConfig   `yaml:"aliyunpan"`
	SevenZip    SevenZipConfig    `yaml:"7z"`

	Notify NotifyConfig `yaml:"notify"`
	Email  EmailConfig  `yaml:"email"`

	// BaseDir is the directory containing the config file. The workspace and the
	// relative workspace path are resolved against it.
	BaseDir string `yaml:"-"`
}

type AuthConfig struct {
	Enable   bool   `yaml:"enable"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type UploadConfig struct {
	Enable                      bool   `yaml:"enable"`
	Tool                        string `yaml:"tool"`
	MaxUploadingJob             int    `yaml:"max-uploading-job"`
	EnableEncryptUpload         bool   `yaml:"enable-encrypt-upload"`
	EnableDeleteOriginalFile    bool   `yaml:"enable-delete-original-file"`
	DisableDeleteTranscodedFile bool   `yaml:"disable-delete-transcoded-file"`
}

type FFmpegConfig struct {
	InstallPath         string `yaml:"install-path"`
	CommandTemplateFile string `yaml:"command-template-file"`
}

type VapourSynthConfig struct {
	// Source selects how vspipe is started: empty runs vspipe from PATH,
	// "uv" runs "uv run vspipe" with the workspace as working directory.
	Source string `yaml:"source"`
}

type RcloneConfig struct {
	RemoteDir string `yaml:"remote-dir"`
}

type AliyunpanConfig struct {
	UID       string `yaml:"uid"`
	DriveID   string `yaml:"drive-id"`
	RemoteDir string `yaml:"remote-dir"`
}

type SevenZipConfig struct {
	Password                   string `yaml:"password"`
	VolumeSize                 int    `yaml:"volume-size"`
	EnableRandomName           bool   `yaml:"enable-random-name"`
	EnableEncryptFilename      bool   `yaml:"enable-encrypt-filename"`
	DisableOnlyArchive         bool   `yaml:"disable-only-archive"`
	EnableGenerateChecksumFile bool   `yaml:"enable-generate-checksum-file"`
}

type NotifyConfig struct {
	Enable  bool     `yaml:"enable"`
	Channel []string `yaml:"channel"`
}

type EmailConfig struct {
	Mode       string   `yaml:"mode"`
	Format     string   `yaml:"format"`
	SMTPServer string   `yaml:"smtp_server"`
	Mail       string   `yaml:"mail"`
	Password   string   `yaml:"password"`
	Recipient  []string `yaml:"recipient"`
}

func defaults() Config {
	return Config{
		Host:              "0.0.0.0",
		Port:              8611,
		MaxTranscodingJob: 1,
		Upload: UploadConfig{
			Tool:            "rclone",
			MaxUploadingJob: 1,
		},
		SevenZip: SevenZipConfig{
			VolumeSize: 4000,
		},
		Email: EmailConfig{
			Mode:   "batch",
			Format: "message",
		},
	}
}

func Load(path string) (*Config, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve config path: %w", err)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	cfg := defaults()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	cfg.BaseDir = filepath.Dir(absPath)

	// workspace: empty -> config directory; absolute or relative to config directory.
	if ws := strings.TrimSpace(cfg.Workspace); ws == "" {
		cfg.Workspace = cfg.BaseDir
	} else {
		cfg.Workspace = resolvePath(cfg.BaseDir, ws)
	}

	cfg.Email.Mode = strings.ToLower(strings.TrimSpace(cfg.Email.Mode))
	if cfg.Email.Mode == "" {
		cfg.Email.Mode = "batch"
	}
	cfg.Email.Format = strings.ToLower(strings.TrimSpace(cfg.Email.Format))
	if cfg.Email.Format == "" {
		cfg.Email.Format = "message"
	}
	cfg.VapourSynth.Source = strings.ToLower(strings.TrimSpace(cfg.VapourSynth.Source))

	// Remaining paths: empty stays empty; absolute or relative to workspace.
	if p := strings.TrimSpace(cfg.InitialSelectPath); p != "" {
		cfg.InitialSelectPath = resolvePath(cfg.Workspace, p)
	} else {
		cfg.InitialSelectPath = ""
	}
	if p := strings.TrimSpace(cfg.FFmpeg.InstallPath); p != "" {
		cfg.FFmpeg.InstallPath = resolvePath(cfg.Workspace, p)
	} else {
		cfg.FFmpeg.InstallPath = ""
	}
	if p := strings.TrimSpace(cfg.FFmpeg.CommandTemplateFile); p != "" {
		cfg.FFmpeg.CommandTemplateFile = resolvePath(cfg.Workspace, p)
	} else {
		cfg.FFmpeg.CommandTemplateFile = ""
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("invalid port: %d", c.Port)
	}
	if c.LegacyMaxJob != nil {
		return errors.New("max-job has been renamed to max-transcoding-job")
	}
	if c.MaxTranscodingJob < 1 {
		return fmt.Errorf("max-transcoding-job must be >= 1, got %d", c.MaxTranscodingJob)
	}
	if c.Upload.MaxUploadingJob < 1 {
		return fmt.Errorf("upload.max-uploading-job must be >= 1, got %d", c.Upload.MaxUploadingJob)
	}
	if c.Workspace == "" {
		return errors.New("workspace must not be empty")
	}
	if c.Auth.Enable && (c.Auth.Username == "" || c.Auth.Password == "") {
		return errors.New("auth.username and auth.password must be set when auth.enable is true")
	}
	switch c.Upload.Tool {
	case "rclone":
	case "aliyunpan":
		if c.Upload.Enable {
			if strings.TrimSpace(c.Aliyunpan.UID) == "" {
				return errors.New("aliyunpan.uid must be set when upload.enable is true and upload.tool is aliyunpan")
			}
			if strings.TrimSpace(c.Aliyunpan.DriveID) == "" {
				return errors.New("aliyunpan.drive-id must be set when upload.enable is true and upload.tool is aliyunpan")
			}
			if strings.TrimSpace(c.Aliyunpan.RemoteDir) == "" {
				return errors.New("aliyunpan.remote-dir must be set when upload.enable is true and upload.tool is aliyunpan")
			}
		}
	default:
		return fmt.Errorf("unsupported upload.tool: %q", c.Upload.Tool)
	}
	if strings.TrimSpace(c.FFmpeg.CommandTemplateFile) == "" {
		return errors.New("ffmpeg.command-template-file must not be empty")
	}
	switch c.VapourSynth.Source {
	case "", "uv":
	default:
		return fmt.Errorf("vapour-synth.source must be empty or %q, got %q", "uv", c.VapourSynth.Source)
	}
	if c.SevenZip.EnableEncryptFilename && c.SevenZip.Password == "" {
		return errors.New("7z.password must be set when 7z.enable-encrypt-filename is true")
	}
	if c.SevenZip.VolumeSize < 0 {
		return fmt.Errorf("7z.volume-size must be >= 0, got %d", c.SevenZip.VolumeSize)
	}
	if c.InitialSelectPath != "" {
		info, err := os.Stat(c.InitialSelectPath)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("initial-select-path must be an existing directory: %s", c.InitialSelectPath)
		}
	}
	if c.Notify.Enable {
		if len(c.Notify.Channel) == 0 {
			return errors.New("notify.channel must not be empty when notify.enable is true")
		}
		seen := make(map[string]struct{}, len(c.Notify.Channel))
		for _, raw := range c.Notify.Channel {
			name := strings.ToLower(strings.TrimSpace(raw))
			if name == "" {
				return errors.New("notify.channel must not contain empty names")
			}
			if _, dup := seen[name]; dup {
				return fmt.Errorf("duplicate notify channel: %q", raw)
			}
			seen[name] = struct{}{}
			switch name {
			case "email":
				if err := c.validateEmail(); err != nil {
					return err
				}
			default:
				return fmt.Errorf("unsupported notify channel: %q", raw)
			}
		}
	}
	return nil
}

func (c *Config) validateEmail() error {
	switch c.Email.Mode {
	case "batch", "per-task":
	default:
		return fmt.Errorf("email.mode must be batch or per-task, got %q", c.Email.Mode)
	}
	switch c.Email.Format {
	case "message", "json":
	default:
		return fmt.Errorf("email.format must be message or json, got %q", c.Email.Format)
	}
	if strings.TrimSpace(c.Email.SMTPServer) == "" {
		return errors.New("email.smtp_server must be set when notify.enable is true and email channel is enabled")
	}
	if strings.TrimSpace(c.Email.Mail) == "" {
		return errors.New("email.mail must be set when notify.enable is true and email channel is enabled")
	}
	if len(c.Email.Recipient) == 0 {
		return errors.New("email.recipient must contain at least one address when notify.enable is true and email channel is enabled")
	}
	for _, r := range c.Email.Recipient {
		if strings.TrimSpace(r) == "" {
			return errors.New("email.recipient must not contain empty addresses")
		}
	}
	return nil
}

func resolvePath(baseDir, p string) string {
	if p == "" {
		return p
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(baseDir, p)
}
