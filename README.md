# ffmpeg-remote-transcoder

A self-hosted, single-binary web transcoder for batch ffmpeg jobs, with optional cloud upload.
Everything is driven by `config.yaml` and a template file; the browser UI is only used to create
tasks, manage the queue and watch progress.

## Features

- **Single binary**: Go backend (REST + WebSocket + SQLite) with an embedded Vite + React + Base UI + Tailwind frontend.
- **Template-driven ffmpeg**: `folder` templates expand a folder into one File Job per matching file (non-recursive); `file` templates process a single file. Transcode parameters live only in the template file.
- **Queue control**: create tasks, drag to reorder queued tasks, remove queued tasks, Start / Pause / Cancel / Clear. While the add-task loop runs, queued tasks flow into Runner automatically; Pause stops admitting new tasks without interrupting active ones.
- **Live progress**: per File Job progress, speed, elapsed time, ETA, plus a separate elapsed timer for uploads, pushed over WebSocket.
- **Persistent queue**: tasks and jobs are stored in SQLite; interrupted jobs return to the queue after a restart.
- **Optional auth**: HTTP Basic Auth using the browser's native login dialog.
- **Optional upload**: rclone or aliyunpan, with optional 7z archive encryption, volume splitting, random archive names, filename encryption and a packed sha256 checksum file.
- **Optional notifications**: email notifications per task or per batch, in human-readable text or JSON format.
- **Custom base URL**: build with `BASE_URL_PATH=/transcoder/` to serve the UI and API under a subpath.

## Requirements

Runtime:

- `ffmpeg` and `ffprobe` in `PATH` (or set `ffmpeg.install-path`)
- `7z` when `upload.enable-encrypt-upload` is enabled
- `rclone` or `aliyunpan` in `PATH` when upload is enabled

Build:

- Go 1.27+
- Node.js 22+ and pnpm (`corepack enable pnpm`)

## Build

```bash
# Build frontend and binary into ./bin/transcoder
make build

# Cross-compile Windows / Linux / macOS binaries into ./build
./scripts/build.sh --all

# Build with a custom base URL path (default "/")
make build BASE_URL_PATH=/transcoder/
# or
BASE_URL_PATH=/transcoder/ ./scripts/build.sh
```

## Run

```bash
transcoder -c config.yaml
transcoder -h
```

The default listen address is `0.0.0.0:8611`. Open `http://127.0.0.1:8611/` in a browser.

Relative paths in `config.yaml` (`workspace`, `initial-select-path`, `ffmpeg.command-template-file`)
are resolved against the directory containing the config file.

## Configuration

See the annotated `config.yaml` for all options. A few important ones:

| Key | Description |
|---|---|
| `host`, `port` | HTTP listen address (default `0.0.0.0:8611`). |
| `auth.enable` | Enable HTTP Basic Auth (`username` / `password` required when true). |
| `workspace` | SQLite database and upload temp files. Defaults to `./workspace` next to the config file when omitted or empty. |
| `initial-select-path` | Initial directory for the server-side file/folder browser; empty starts from filesystem roots. |
| `max-job` | Maximum concurrently running File Jobs (not Tasks). |
| `disable-skip-error-job` | `false` (default): continue after a failed File Job; `true`: stop the batch on first failure. |
| `enable-auto-hide-completed-tasks` | `true`: remove completed tasks automatically; `false` (default): keep them until Clear. |
| `enable-reset-completed-jobs-on-cancel` | `false` (default): Cancel resets only unfinished jobs and keeps completed ones; `true`: reset every job (deleting local outputs of completed jobs) so the task reruns from scratch. |
| `upload.enable` | Globally enable upload and show the upload checkbox in the UI. |
| `upload.tool` | `rclone` or `aliyunpan`. |
| `notify.enable` | Enable notifications (default `false`). |
| `notify.channel` | Channels to send through, e.g. `['email']`. |
| `email.mode` | `batch` (one notification when every task in the batch reaches a terminal state) or `per-task` (one notification per terminal task). |
| `email.format` | `message` for human-readable text or `json` for machine-readable JSON. |
| `email.smtp_server` | SMTP server host; port defaults to 587 when omitted, add `:465` for implicit TLS. |
| `email.mail`, `email.password` | SMTP account and password/auth code. |
| `email.recipient` | List of recipient email addresses. |
| `ffmpeg.command-template-file` | Path to the template file. |

Naming convention: `enable-*` options are opt-in (default disabled), `disable-*` options are
opt-out (default enabled).

## Templates

```yaml
- name: hevc-4k
  type: folder            # folder | file
  input-file-suffix-filter: ['.mp4', '.mov', '.avi']   # folder mode only
  outfile-file-suffix: -4k.mp4                          # .mp4 .mkv .webm .mov
  command-template:
    - 'ffmpeg -y'
    - '${INPUTFILE}'
    - '-map 0:v:0'
    - '-map 0:a'
    - '-c:v hevc_videotoolbox'
    - '-c:a copy'
    - '${OUTFILE}'
```

- `${INPUTFILE}` on its own line expands to `-i <input>`; `-i ${INPUTFILE}` is also accepted.
- `${OUTFILE}` becomes the output path; progress flags (`-progress pipe:1 -nostats -stats_period 0.5`)
  are injected before it automatically.
- Output file name is `<input stem><outfile-file-suffix>` in the selected output directory.
- Folder templates are non-recursive and match suffixes case-insensitively.

## Upload

1. Transcode finishes and the File Job enters the upload phase (only when upload is enabled for the task).
2. If `upload.enable-encrypt-upload` is true, each transcoded file is packed into its own 7z archive
   (optionally split, encrypted and renamed, with a packed `.sha256` checksum).
3. The archive or transcoded file is uploaded with `rclone` (`rclone.remote-dir`) or `aliyunpan`
   (`aliyunpan.uid`, `aliyunpan.drive-id`, `aliyunpan.remote-dir`). aliyunpan requires a prior
   interactive `aliyunpan login`; the app switches to the configured account if needed.
4. On success, original/transcoded files are deleted according to
   `upload.enable-delete-original-file` and `upload.disable-delete-transcoded-file`.

## Notifications

When `notify.enable` is true, each configured channel sends notifications using its own `mode` and `format`:

- A task reaches a terminal state in one of three outcomes: **completed** (all jobs completed), **failed** (all jobs failed) or **partial** (some jobs completed and some failed).
- `per-task` mode sends one notification for each task when it reaches a terminal state.
- `batch` mode sends one notification after every task in the batch has reached a terminal state.
- `message` format produces a readable plain-text email; `json` format puts a structured JSON payload in the email body (`event`, `outcome`, `counts`, `task` / `tasks`).
- Multiple channels can be listed in `notify.channel` (currently `email` is implemented).

## Development

```bash
# Frontend dev server (proxies /api to 127.0.0.1:8611)
cd web && pnpm dev

# Backend
go run . -c config.yaml

# Tests
go test ./...
```

See [AGENTS.md](AGENTS.md) for the full configuration reference, architecture notes, upload
pipeline details and extension points.

## License

BSD 3-Clause License. See [LICENSE](LICENSE).
