# ffmpeg-remote-transcoder

A self-hosted, single-binary web transcoder driven entirely by `config.yaml` (sample: `example.config.yaml`) and a template file (sample: `example.tmpl.yaml`).

- Go backend (REST + WebSocket + SQLite) with an embedded Vite + React + Base UI + Tailwind frontend
- Dark-only, minimal, English UI
- Template-driven ffmpeg commands; no transcode parameters in the GUI
- Per File Job live progress, speed, elapsed time, ETA and upload progress
- Optional rclone upload with 7z encryption / volume split / sha256 checksum
- Optional rclone or aliyunpan upload pipeline; optional email notifications (per-task or batch, message or JSON)

## Build

Requirements: Go 1.27+, Node.js 22+ and pnpm (`corepack enable pnpm`), `ffmpeg`/`ffprobe` in `PATH` (or `ffmpeg.install-path` in config), plus `7z` for encrypted uploads and the selected uploader (`rclone` or `aliyunpan`) in `PATH`.

```bash
# Build frontend + binary into ./bin/transcoder
make build

# Custom base URL path (default "/")
make build BASE_URL_PATH=/transcoder/

# Cross-compile Windows / Linux / macOS binaries into ./build
make build-all
```

The equivalent manual build step is:

```bash
cd web && pnpm install --frozen-lockfile && pnpm run build && cd ..
go build -ldflags "-X main.baseURLPath=/" -o bin/transcoder .
```

`base_url_path` is a build-time option injected with `-X main.baseURLPath=...`; it affects the UI assets, REST API and WebSocket path. It defaults to `/`.

## Run

```bash
transcoder -c config.yaml
transcoder -h
```

Path rules: `workspace` accepts an absolute path or a path relative to the config file directory, and empty/omitted means the config file directory itself. `initial-select-path`, `ffmpeg.install-path` and `ffmpeg.command-template-file` each accept an absolute path or a path relative to the workspace.

## Configuration (`config.yaml`, sample: `example.config.yaml`)

Naming convention: `enable-*` means opt-in (default disabled), `disable-*` means opt-out (default enabled).

| Key | Description |
|---|---|
| `host`, `port` | HTTP listen address. |
| `auth.enable` | When true, HTTP Basic Auth protects the UI, API and WebSocket. The browser shows its native login dialog (no custom login page). `username` and `password` must be set. |
| `workspace` | Working directory for SQLite (`transcoder.db`) and temporary upload files (`tmp/`). Empty or omitted uses the config file directory. Absolute or relative to the config file directory. |
| `initial-select-path` | Optional initial directory for the server-side file/folder browser. Empty starts from the filesystem roots. Absolute or relative to `workspace`. |
| `max-transcoding-job` | Maximum number of File Jobs transcoding concurrently (not Tasks). Default 1. Older `max-job` configs are rejected with a rename error. |
| `disable-skip-error-job` | `false` (default): a failed File Job does not stop remaining jobs. `true`: stop the whole batch immediately on the first failure. |
| `enable-auto-hide-completed-tasks` | `false` (default): keep completed tasks until Clear. `true`: successfully completed tasks are hidden/removed automatically. |
| `enable-reset-completed-jobs-on-cancel` | `false` (default): Cancel only resets unfinished jobs (queued / running / failed) and keeps completed ones. `true`: Cancel resets every job including completed ones (deleting their local transcoded outputs) so the task reruns from scratch. |
| `enable-reset-completed-jobs-on-requeue-failed` | `false` (default): Requeue Failed resets only failed jobs and keeps completed ones. `true`: Requeue Failed resets every job including completed ones (deleting their local transcoded outputs) so the task reruns from scratch. |
| `upload.enable` | Globally enables upload; hides the upload checkbox in the UI when false. |
| `upload.tool` | `rclone` or `aliyunpan`. |
| `upload.max-uploading-job` | Maximum number of File Jobs uploading concurrently (not Tasks). Default 1. |
| `upload.enable-encrypt-upload` | Pack each transcoded file into a 7z archive before upload. |
| `upload.enable-delete-original-file` | Delete the original input file after a successful upload. |
| `upload.disable-delete-transcoded-file` | Default `false` means the transcoded file is deleted after a successful upload; set `true` to keep it. |
| `ffmpeg.install-path` | Directory containing `ffmpeg`/`ffprobe`; empty uses `PATH`. Absolute or relative to `workspace`. |
| `ffmpeg.command-template-file` | Required path to the template file. Absolute or relative to `workspace`. |
| `vapour-synth.source` | Empty (default) runs `vspipe` from `PATH`; `uv` runs `uv run vspipe ...` with `workspace` as working directory. Only used by templates with a `vspipe` section. |
| `rclone.remote-dir` | rclone upload destination, e.g. `onedrive:/temp`. |
| `aliyunpan.uid` | UID of the logged-in aliyunpan CLI account to use. |
| `aliyunpan.drive-id` | Target aliyunpan drive ID (backup drive / resource drive). |
| `aliyunpan.remote-dir` | aliyunpan upload directory, e.g. `/temp`. |
| `7z.password` | Archive password. |
| `7z.volume-size` | Split volume size in MB (`-v<size>m`). |
| `7z.enable-random-name` | Use a random 24-char lowercase alphanumeric archive name. |
| `7z.enable-encrypt-filename` | Encrypt archive file names (`-mhe=on`). |
| `7z.disable-only-archive` | Default `false` archives without compression (`-mx0`); `true` uses 7z default compression level. |
| `7z.enable-generate-checksum-file` | Generate a sha256 checksum file of the transcoded file and pack it inside the archive. |
| `notify.enable` | Enable notifications (default `false`). |
| `notify.channel` | List of channels to send through; currently `email`. |
| `email.mode` | `batch` (one notification when all tasks in the batch reach terminal state) or `per-task` (one notification per terminal task). |
| `email.format` | `message` (human-readable text) or `json` (machine-readable payload). |
| `email.smtp_server` | SMTP host; defaults to port 587 when omitted; `host:465` uses implicit TLS. |
| `email.mail`, `email.password` | SMTP account and password/auth code (empty password skips AUTH). |
| `email.recipient` | Recipient email addresses. |

## Templates (`tmpl.yaml`, sample: `example.tmpl.yaml`)

```yaml
- name: my-template
  type: folder            # folder | file
  input-file-suffix-filter: ['.mp4', '.mov', '.avi']   # folder mode only
  outfile-file-suffix: -4k.mp4                          # common: .mp4 .mkv .webm .mov (others warn)
  command-template:
    - 'ffmpeg -y'
    - '${INPUTFILE}'
    - '-map 0:v:0'
    - '-map 0:a'
    - '-c:v hevc_videotoolbox'
    - '-c:a copy'
    - '${OUTFILE}'
```

- Each line is a human-readable command fragment; quotes are honored and lines are tokenized into argv.
- `${INPUTFILE}` on its own line is expanded to `-i <input>`; writing `-i ${INPUTFILE}` explicitly is also supported and is not duplicated.
- `${OUTFILE}` is replaced with the output path. `-progress pipe:1 -nostats -stats_period 0.5` is injected before `${OUTFILE}` automatically (unless the template already contains `-progress`).
- The first token must be `ffmpeg`; it is resolved to `ffmpeg.install-path` when configured.
- Output name = input stem + `outfile-file-suffix`, written to the chosen output directory.
- Folder templates are non-recursive, match suffixes case-insensitively, ignore subdirectories and files that already end with the output suffix.

### VapourSynth templates (`vspipe`)

A template may include an optional `vspipe` section (omit or `null` to disable; presence enables it). VapourSynth, `uv` and plugins are user-managed dependencies; the app never installs or configures them.

```yaml
- name: vpy
  type: folder
  input-file-suffix-filter: ['.mp4', '.mov', '.avi']
  outfile-file-suffix: -out.mp4
  vspipe:
    script: 'script.vpy'   # absolute, or relative to workspace
  command-template:
    - 'ffmpeg -y'
    - '${INPUT_FROM_VSPIPE}'
    - '${INPUTFILE}'
    - '-map 0:v:0'
    - '-map 1:a?'
    - '-map_metadata 1'
    - '-c:v libx264'
    - '-preset ultrafast'
    - '-c:a copy'
    - '${OUTFILE}'
```

- Template load validates: `vspipe.script` must be non-empty and an existing file (relative paths resolve against `workspace`); `${INPUT_FROM_VSPIPE}` is required when `vspipe` is configured and rejected when it is not.
- Runner pipeline: `[uv run] vspipe -c y4m --arg input_file=<input> <script> - | ffmpeg ...`, with the vspipe/uv process running in `workspace` (both `source: ''` and `source: 'uv'`). `${INPUT_FROM_VSPIPE}` expands to `-i -`; `${INPUTFILE}` remains available as the second input for audio/metadata. Y4M video from stdin is input 0; the original file is input 1.
- Progress and duration still come from ffmpeg (`-progress pipe:1`) and ffprobe on the original input. VapourSynth script `print()` output goes to stdout and would corrupt the Y4M pipe.
- On failure, errors from both `vspipe` and `ffmpeg` stderr are reported, and the stored command shows the full `vspipe ... | ffmpeg ...` pipeline.

## Behaviour

- **Task**: a created job with input path, output directory, template and upload flag. Folder tasks expand into multiple File Jobs at creation.
- **Lifecycle**: a task is `queued -> running -> completed | failed`. Jobs are `queued` only while their task is in the Queue; once the task is admitted into Runner they become `transcode_pending -> transcoding -> upload_pending (when upload is enabled) -> uploading -> completed | failed`. Transcoding and uploading are decoupled: finishing a transcode frees a transcode slot immediately, moves the job to `upload_pending` (or `completed` when upload is not enabled), and the next transcode can start while earlier jobs upload. Both `transcode_pending` and `upload_pending` queues are FIFO; `upload_pending` may accumulate without limit when upload is slower. In Runner, waiting jobs are `transcode_pending`/`upload_pending` (no queued jobs). Pending wait time is not counted in transcode/upload elapsed timers.
- **Queue / Runner**: two GUI regions with their own control buttons. The Queue header has `New Task` (opens the Create Task panel: template select, server-side file/folder browser, output directory, upload checkbox if enabled), `Start` and `Pause`, plus an infinity icon while the add-task loop is running: the bright segment circles the ∞ path only when the Queue has tasks, and the ∞ is shown static when the Queue is empty. The Runner header has `Cancel`, `Requeue Failed` and `Clear`, plus a spinning execution icon while any task/job is running. Queued tasks can be reordered by drag and drop, and removed from the queue with the × button (with inline confirmation).
- **Start**: enables the add-task loop, which admits queued tasks into Runner while `transcode_pending + transcoding < max-transcoding-job` (moving a whole multi-job task may overshoot the limit) and runs up to `max-transcoding-job` transcodes and `upload.max-uploading-job` uploads concurrently, each in FIFO order. New tasks can be added while the loop runs: if the Queue admission window allows they enter immediately, otherwise they wait in the Queue. The loop continues until all jobs are terminal (including pending uploads) or until Pause/Cancel.
- **Pause**: stops admitting new tasks from the Queue; tasks already in Runner keep running their remaining jobs (including promoting `transcode_pending` to `transcoding`) and uploads continue draining. `Start` resumes admitting tasks. Button enabled states indicate the loop state (running: Start disabled, Pause enabled; paused/idle: Pause disabled, Start enabled when the Queue has tasks).
- **Cancel**: stops the loop, cancels all currently running File Jobs (transcoding or uploading), deletes their partial/output files and temporary archives, and puts unfinished tasks back into the queue. Already completed File Jobs/Tasks are not revoked. With `enable-reset-completed-jobs-on-cancel: true`, completed File Jobs inside requeued tasks are also reset and their local outputs removed.
- **Confirmations**: `Pause` and `Cancel` open a confirmation dialog before applying. The dialog explains the exact effects, including whether completed jobs in requeued tasks are reset (`enable-reset-completed-jobs-on-cancel`).
- **Requeue Failed**: terminal tasks with at least one failed job can be moved back to the Queue via the Runner header `Requeue Failed` button (all such tasks) or the per-task `Requeue Failed` button on the task card. Failed jobs are reset to queued and their partial outputs deleted; completed jobs are kept unless `enable-reset-completed-jobs-on-requeue-failed` is true, in which case all jobs are reset and all local outputs deleted. Requeued tasks keep their original queue order; if the loop is running they are scheduled immediately, otherwise they wait in the Queue for Start. Requeueing a task that is not terminal or has no failed jobs is a no-op.
- **Clear**: removes completed tasks from the Runner area. When the terminal tasks to clear include failed tasks, a confirmation dialog offers `Clear Completed Only` (removes only completed tasks), `Clear All` (also removes failed tasks) or `Cancel`; when only completed tasks exist, Clear runs immediately. Clearing only removes records, local output files are kept.
- **Errors**: output conflicts (existing output file) and ffmpeg/probe/upload errors are shown on the task and File Job. When the command itself fails, the File Job also stores and displays the full executed command (including the `vspipe ... | ffmpeg ...` pipeline when vspipe is used) with a copy button; other error types do not show a command.
- **Persistence**: tasks and File Jobs are stored in SQLite; interrupted jobs (including `transcode_pending`/`upload_pending`) are reset to queued on restart for minimal recovery, matching the pre-existing behavior.

## Upload pipeline

1. Transcode succeeds; if upload is enabled for the task, the File Job enters `upload_pending` (FIFO) and waits for an `upload.max-uploading-job` slot before entering `uploading`. Transcode slots are released at the end of transcoding, so the next transcode can start while this job waits/uploads.
2. When `upload.enable-encrypt-upload` is true, one 7z archive is created per transcoded file containing only that file (and its `<file>.sha256` checksum file when `7z.enable-generate-checksum-file` is true). Archive name is `<transcoded filename>.7z` (volumes `.7z.001`, `.7z.002`, ...) or a random 24-char name when `7z.enable-random-name` is set. Archives are staged in `workspace/tmp` and removed after upload/cancel.
3. `rclone copy`/`copyto` uploads to `rclone.remote-dir`; progress is parsed from rclone JSON stats.
4. With `upload.tool: aliyunpan`, the app first checks the active CLI account (via `aliyunpan who`) and switches to `aliyunpan.uid` with `aliyunpan su <uid>` if needed, then runs `aliyunpan upload -p 1 -retry 3 -ow -driveId <drive-id> <file...> <remote-dir>`. Archive volumes are passed as individual files so they land directly in the remote directory (uploading a directory would create an extra nested folder). Progress is parsed from the CLI's carriage-return progress lines; success/failure is determined from the CLI output because the CLI exits 0 even when uploads fail. The account must be logged in beforehand with `aliyunpan login`.
5. On success, the original/transcoded files are deleted according to `upload.enable-delete-original-file` and `upload.disable-delete-transcoded-file`.

## Notifications

- `internal/notify` implements the `Notifier` interface with `NotifyTask` (per-task) and `NotifyBatch` (batch) hooks. `notify.New` builds a `Multi` dispatcher from `notify.channel`; each channel carries its own `mode` (`batch` / `per-task`) and `format` (`message` / `json`), and `Multi` routes each notification only to channels matching the mode.
- A terminal task has one of three outcomes: `completed` (all jobs completed), `failed` (all jobs failed) or `partial` (some completed and some failed).
- The engine calls `NotifyTask` when a task reaches a terminal state and `NotifyBatch` when the batch loop ends with every task terminal (the batch includes tasks that reached a terminal state during the current Start -> finish cycle).
- Email channel uses `net/smtp` with STARTTLS on port 587 (or implicit TLS on 465); `message` format sends plain text, `json` format sends a structured JSON body with `event`, `outcome`, `counts` and `task` / `tasks`.
- New channels can be added by implementing the unexported `channel` interface in `internal/notify` and registering them in `notify.New` and config validation.

## Extension points

- **notify**: additional channels (e.g. telegram_bot) can be added in `internal/notify` and wired in `notify.New`; the `Notifier` interface and engine hooks are already in place.

## Development

```bash
# Frontend dev server (proxies /api to 127.0.0.1:8611)
cd web && pnpm dev

# Backend
go run . -c config.yaml

# Tests
go test ./...
```

The `testing/` directory in the workspace contains synthetic test data and Windows-friendly `tmpl.test.yaml` / test configs used during development.
