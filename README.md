<div align="center">

# ffmpeg-remote-transcoder

**A self-hosted, single-binary web application for remote batch video transcoding.**

[![Windows](https://img.shields.io/badge/Windows-x86__64-0078D4?logo=windows)](https://github.com/xy24-dev/ffmpeg-remote-transcoder/releases)
[![macOS](https://img.shields.io/badge/macOS-ARM64-black?logo=apple)](https://github.com/xy24-dev/ffmpeg-remote-transcoder/releases)
[![Linux](https://img.shields.io/badge/Linux-x86__64-FCC624?logo=linux&logoColor=black)](https://github.com/xy24-dev/ffmpeg-remote-transcoder/releases)
[![License](https://img.shields.io/github/license/xy24-dev/ffmpeg-remote-transcoder)](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/.images/readme-main.png">
  <img src="./docs/.images/readme-main.png" width="960" alt="ffmpeg-remote-transcoder">
</picture>

</div>

# Features

- **Remote transcoding**: run it on a more powerful server and control it from any browser.
- **Single-file deployment**: one executable with the web UI embedded; no additional dependencies required.
- **Task management**: organize batch transcoding tasks with a queue.
- **Customizable command templates**: define FFmpeg command templates to control encoding, filtering, audio, subtitles and output options.
- **VapourSynth support**: preprocess frames with `.vpy` scripts through `vspipe` ([VapourSynth](https://www.vapoursynth.com/)).
- **Cloud storage upload**: upload transcoded outputs using [rclone](https://rclone.org) or [aliyunpan-cli](https://github.com/tickstep/aliyunpan).
  - **Encrypted upload**: optionally pack outputs into encrypted 7z archives before upload ([7-Zip](https://www.7-zip.org/)).

# Downloads

| Platform | Arch | Download |
| --- | --- | --- |
| Windows | x86_64 | [Download](https://github.com/xy24-dev/ffmpeg-remote-transcoder/releases/download/v0.2.1/transcoder-windows-amd64.zip) |
| macOS | ARM64 | [Download](https://github.com/xy24-dev/ffmpeg-remote-transcoder/releases/download/v0.2.1/transcoder-darwin-arm64.zip) |
| Linux | x86_64 | [Download](https://github.com/xy24-dev/ffmpeg-remote-transcoder/releases/download/v0.2.1/transcoder-linux-amd64.zip) |

# Quick Start

**Prerequisites**

- FFmpeg installed and available in PATH.
- Additional tools such as `vspipe`, `rclone` and `7z` are only required when using.

**Configuration**

- Edit `config.yaml` and `tmpl.yaml` to configure the transcoder and command templates.

**Run**

```bash
transcoder -c config.yaml
```
Open `http://127.0.0.1:8611/` in a browser (or the configured `host`/`port`).

# Start with an AI Agent

1. Unzip the downloaded package.
2. Open the extracted folder as your AI agent workspace.
3. Send a prompt like the following, filling in your own input/output folders and requirements:

```text
Read AGENTS.md and the examples under docs/.

Help me configure config.yaml and tmpl.yaml for my video transcoding workflow.

Ask me about any missing information, such as:
- Input files or directories
- Output directory
- Video encoding and processing requirements
- Audio and subtitle handling
- Upload settings

Validate the configuration before starting the server.

Then start the transcoder:
- Windows: .\transcoder.exe -c config.yaml
- Linux/macOS: ./transcoder -c config.yaml

Finally, tell me the URL to open in my browser.
```

## License

BSD 3-Clause License. See [LICENSE](LICENSE).
