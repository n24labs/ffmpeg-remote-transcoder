# ffmpeg-remote-transcoder — User Guide

A single binary that exposes a browser UI to queue and monitor batch `ffmpeg` jobs, with optional
cloud upload, email notifications and VapourSynth (`vspipe`) templates.

## 1. Run

A release package contains:

- the executable
- `LICENSE`
- `config.yaml` — minimal configuration to edit
- `tmpl.yaml` — empty command template file to fill in
- `docs/example.config.yaml`, `docs/example.tmpl.yaml` — full configuration and template examples
- `AGENTS.md` — this guide

To run:

1. Edit `config.yaml` for your listen address, workspace and optional upload/notify settings.
2. Add one or more command templates to `tmpl.yaml` (see `docs/example.tmpl.yaml` for patterns).
3. Start the server:

   ```bash
   transcoder -c config.yaml
   ```

4. Open `http://127.0.0.1:8611/` in a browser (or the configured `host`/`port`).

If the binary was built with a custom base URL path, open that subpath instead (for example
`http://127.0.0.1:8611/transcoder/`).

## 2. Requirements

- `ffmpeg` and `ffprobe` in `PATH`, or configured with `ffmpeg.install-path`.
- `7z` when `upload.enable-encrypt-upload` is enabled.
- `rclone` or `aliyunpan` in `PATH` only when upload is enabled for a task.
- For templates with `vspipe`: VapourSynth (`vspipe`) must be installed and runnable, either from
  `PATH` or through `uv` (see `vapour-synth.source`). The application does not install or manage
  VapourSynth, plugins or Python environments.

## 3. Configuration

Paths in the config file follow these rules:

- `workspace`: empty/omitted means the directory containing the config file. Otherwise absolute or
  relative to the config file directory.
- `initial-select-path`, `ffmpeg.install-path`, `ffmpeg.command-template-file` and
  `vspipe.script`: absolute, or relative to `workspace`.
- `ffmpeg.command-template-file` is required.

Key settings (see `example.config.yaml` for all options and defaults):

| Key | Purpose |
|---|---|
| `host`, `port` | Listen address (default `0.0.0.0:8611`). |
| `auth.enable`, `username`, `password` | Protect the UI/API/WebSocket with HTTP Basic Auth. The browser shows its native login dialog. |
| `workspace` | Directory for `transcoder.db` and temporary upload files (`tmp/`). |
| `initial-select-path` | Initial folder shown when browsing for task inputs. Empty starts from filesystem roots. |
| `max-transcoding-job` | Number of File Jobs transcoding concurrently (not number of tasks). Default `1`. Replaces the old `max-job` key. |
| `disable-skip-error-job` | `false` (default): failed File Jobs are skipped and remaining jobs continue. `true`: stop the whole batch on the first failure. |
| `enable-auto-hide-completed-tasks` | `true`: automatically hide completed tasks; `false` (default): keep them until Clear. |
| `enable-reset-completed-jobs-on-cancel` | `true`: Cancel also resets completed File Jobs (deleting their outputs) so tasks rerun from scratch; `false` (default): Cancel only resets unfinished jobs. |
| `enable-reset-completed-jobs-on-requeue-failed` | `true`: Requeue Failed also resets completed File Jobs (deleting their outputs) so the whole task reruns; `false` (default): only failed jobs are reset, completed jobs are kept. |
| `ffmpeg.install-path` | Directory containing `ffmpeg`/`ffprobe`; empty uses `PATH`. |
| `ffmpeg.command-template-file` | Required path to the template file. |
| `vapour-synth.source` | Empty: run `vspipe` from `PATH`. `uv`: run `uv run vspipe` with `workspace` as working directory. Only affects templates that define `vspipe`. |
| `upload.enable` | Globally enables upload and shows the upload checkbox in the task dialog. |
| `upload.tool` | `rclone` (default) or `aliyunpan`. |
| `upload.max-uploading-job` | Number of File Jobs uploading concurrently (not number of tasks). Default `1`. |
| `upload.enable-encrypt-upload` | Pack each transcoded file into an encrypted 7z archive before upload. |
| `upload.enable-delete-original-file` | Delete the original input file after a successful upload. |
| `upload.disable-delete-transcoded-file` | Default `false` deletes the transcoded file after a successful upload; set `true` to keep it. |
| `rclone.remote-dir` | rclone destination, e.g. `onedrive:/temp`. |
| `aliyunpan.uid`, `drive-id`, `remote-dir` | aliyunpan account UID, target drive ID and destination directory. Requires a previous interactive `aliyunpan login`; the app switches to the configured account if needed. |
| `7z.password`, `volume-size` | Archive password and split volume size in MB (`4000` default; `0` disables splitting). |
| `7z.enable-random-name` | Use a random 24-character lowercase alphanumeric archive name. |
| `7z.enable-encrypt-filename` | Encrypt file names inside the archive (`-mhe=on`). |
| `7z.disable-only-archive` | Default `false` only packs without compression (`-mx0`); `true` uses 7z's default compression level. |
| `7z.enable-generate-checksum-file` | Generate a `<file>.sha256` checksum and pack it inside the archive with the transcoded file. |
| `notify.enable`, `notify.channel` | Enable notifications and choose channels (currently `email`). |
| `email.mode` | `batch` (default): one notification after all tasks in the batch finish; `per-task`: one notification per finished task. |
| `email.format` | `message` (default, human-readable text) or `json` (structured payload). |
| `email.smtp_server`, `mail`, `password`, `recipient` | SMTP host (port defaults to 587/STARTTLS; use `host:465` for implicit TLS), sender credentials and recipient addresses. |

Naming convention: keys starting with `enable-` are opt-in (disabled by default), keys starting with
`disable-` are opt-out (enabled by default).

## 4. Command templates

Templates live in the file referenced by `ffmpeg.command-template-file`.

```yaml
- name: hevc-4k
  type: folder                                  # folder | file
  input-file-suffix-filter: ['.mp4', '.mov']    # folder mode only
  outfile-file-suffix: -4k.mp4                  # common: .mp4 .mkv .webm .mov (other suffixes warn)
  command-template:
    - 'ffmpeg -y'
    - '${INPUTFILE}'
    - '-map 0:v:0'
    - '-map 0:a?'
    - '-c:v hevc_videotoolbox'
    - '-c:a copy'
    - '${OUTFILE}'
```

- `folder` templates process every matching file in the selected folder (non-recursive).
  Suffix matching is case-insensitive; files already ending with `outfile-file-suffix` are ignored.
- `file` templates process a single selected file.
- Each line is a readable command fragment; quotes are honored when splitting arguments.
- `${INPUTFILE}` on its own line becomes `-i <input>`; `-i ${INPUTFILE}` is also supported.
- `${OUTFILE}` is the output path. The output file name is the input stem plus
  `outfile-file-suffix`, placed in the chosen output directory.
- `-progress pipe:1 -nostats -stats_period 0.5` is injected before `${OUTFILE}` automatically unless
  the template already contains `-progress`.
- If the output file already exists, the File Job fails with an output conflict error.

### VapourSynth templates

Add an optional `vspipe` section to a template to pipe frames from a `.vpy` script into ffmpeg:

```yaml
- name: vpy
  type: folder
  input-file-suffix-filter: ['.mp4', '.mov', '.avi']
  outfile-file-suffix: -out.mp4
  vspipe:
    script: 'script.vpy'          # absolute, or relative to workspace
  command-template:
    - 'ffmpeg -y'
    - '${INPUT_FROM_VSPIPE}'     # becomes -i - (Y4M video from vspipe)
    - '${INPUTFILE}'             # original file for audio / metadata
    - '-map 0:v:0'
    - '-map 1:a?'
    - '-map_metadata 1'
    - '-c:v libx264'
    - '-c:a copy'
    - '${OUTFILE}'
```

- `vspipe` present (not null) enables VapourSynth for that template; omit it or write `vspipe:`
  (null) to disable.
- `vspipe.script` is required and must exist. It is passed to `vspipe` as an absolute path.
- `${INPUT_FROM_VSPIPE}` is required when `vspipe` is enabled and rejected otherwise.
- Runner executes `[uv run] vspipe -c y4m --arg input_file=<input> <script> - | ffmpeg ...`; the
  original input file is still available as `${INPUTFILE}` (typically input 1 for audio and metadata).
  The script receives the input path in its `input_file` global variable.
- Do not `print()` to stdout in the `.vpy` script: stdout carries the Y4M stream. Write logs to stderr.
- Progress, speed and ETA still come from ffmpeg's `-progress pipe:1` output.

## 5. Web UI workflow

The page has two panels: **Queue** and **Runner**.

### Queue

- **New Task** opens the task dialog: choose a template, select an input file or folder (browse the
  server's filesystem starting from `initial-select-path`), choose the output directory, and tick
  **Upload** if `upload.enable` is true.
- **Start** begins the add-task loop: queued tasks are admitted into Runner while
  `transcode_pending + transcoding < max-transcoding-job`, and File Jobs transcode up to
  `max-transcoding-job` at a time. When a transcode finishes it releases its transcode slot
  immediately and the job enters `upload_pending` (or `completed` if upload is not enabled); the next
  transcode can start while earlier jobs upload (up to `upload.max-uploading-job` at once). Both
  transcode and upload queues are FIFO, and `upload_pending` may intentionally accumulate when upload
  is slow. The loop keeps running to pick up newly created tasks until all jobs are finished or you
  Pause/Cancel.
- **Pause** stops admitting new tasks. Tasks already in Runner finish their remaining File Jobs.
  Press **Start** again to resume.
- Queued tasks can be reordered by drag-and-drop; the `×` button removes a queued task (with inline
  confirmation).
- The infinity icon shows the add-task loop state: hidden when idle/paused, moving when the loop is
  running with queued tasks waiting, static when running with an empty queue.

### Runner

- **Cancel** stops the loop, cancels all running File Jobs (transcode and upload), removes their
  partial/output and temporary files, and returns unfinished tasks to the Queue. Completed jobs are
  kept unless `enable-reset-completed-jobs-on-cancel` is true.
- **Clear** removes completed and failed tasks from Runner. When failed tasks are present, a
  confirmation dialog lets you `Clear Completed Only`, `Clear All` (including failed tasks) or
  `Cancel`; with only completed tasks it clears immediately. Failed tasks cannot be requeued once
  cleared; output files on disk are kept.
- **Requeue Failed** (Runner header, blue, between Cancel and Clear) moves every terminal task that
  has failed jobs back to the Queue. Failed jobs are reset and their partial outputs deleted;
  completed jobs are kept unless `enable-reset-completed-jobs-on-requeue-failed` is true (then
  completed jobs are reset too, their outputs deleted, and the task reruns from scratch). The same
  action is available per failed task from the `Requeue Failed` button on its card. Requeued tasks
  keep their queue order; if the queue loop is running they are picked up automatically, otherwise
  they wait in the Queue for Start.
- Pause and Cancel open a confirmation dialog explaining their effects.

### Task cards

- Each task shows a `FILE` or `FOLDER` badge, job count and status, plus collapsible details of its
  File Jobs. Completed tasks are collapsed by default.
- A File Job shows its state: `queued` (task still in Queue), `transcode_pending` (in Runner,
  waiting for a transcode slot), `transcoding`, `upload_pending` (transcoded, waiting for an upload
  slot), `uploading`, `completed` or `failed`. It shows transcode progress, speed, elapsed time, ETA
  and (when uploading) separate upload elapsed/progress bars. Wait times in `transcode_pending` /
  `upload_pending` are not added to the transcode/upload elapsed timers.
- Folder jobs and task metadata provide copy buttons for input/output paths.
- If a command fails, the File Job shows the error and a `COMMAND` block containing the executed
  command (including the full `vspipe ... | ffmpeg ...` pipeline when VapourSynth is used) with a
  copy button.

### Persistence

Tasks and File Jobs are stored in SQLite (`workspace/transcoder.db`). After a restart, interrupted
jobs (including `transcode_pending` and `upload_pending`) are minimally reset to queued and their
partial/pending outputs removed where applicable; completed jobs are preserved. Clear/Auto-hide and
Cancel rules apply as described above.

## 6. Upload

When a File Job is created with Upload enabled and `upload.enable` is true:

1. The transcode finishes and the File Job enters `upload_pending`, waiting in FIFO order for an
   `upload.max-uploading-job` slot before it starts `uploading`. Other transcodes can continue in the
   meantime.
2. If `upload.enable-encrypt-upload` is true, the transcoded file is packed into its own 7z archive
   (optionally split into volumes, encrypted, randomly named, and with a packed `.sha256` file).
3. The file or archive is uploaded with rclone (`rclone.remote-dir`) or aliyunpan.
4. On success, the original input and/or transcoded output may be deleted according to
   `upload.enable-delete-original-file` and `upload.disable-delete-transcoded-file`.

## 7. Notifications

Set `notify.enable: true` and `notify.channel: ['email']`, then configure the `email` section.

- Each task ends in one of three outcomes: **completed** (all jobs completed), **failed** (all jobs
  failed), or **partial** (some failed, some completed).
- `email.mode: batch` sends one summary email after every task in the batch reaches a terminal state;
  `per-task` sends an email each time a task reaches a terminal state.
- `email.format: message` sends readable text; `json` puts a structured payload in the email body
  (`event`, `outcome`, `counts`, `task` / `tasks`).
- Notification failures do not change task results.

## 8. Auth and networking

- Set `auth.enable: true` with a non-empty `username` and `password` to protect the UI, REST API and
  WebSocket. The browser's native Basic Auth dialog is used.
- The server listens on `host:port` (default `0.0.0.0:8611`); all processing happens on the machine
  running the binary. Inputs and outputs are paths on that machine's filesystem.
