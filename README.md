<h1>
  <a href="https://github.com/n24labs/ffmpeg-remote-transcoder">
    <img src="./docs/.images/readme-main.png" alt="ffmpeg-remote-transcoder">
  </a>
</h1>

# ffmpeg-remote-transcoder

A self-hosted, single-binary web transcoder for batch ffmpeg jobs.

# Downloads

| OS  | link |
| --- | --- |
| Windows x86_64     | placeholder |
| Linux x86_64 | placeholder |
| macOS ARM64                | placeholder |

# Quick Start

1. Edit config.yaml and tmpl.yaml
2. Start the server:

```bash
transcoder -c config.yaml
```
3. Open `http://127.0.0.1:8611/` in a browser (or the configured `host`/`port`).

# Start with an AI Agent

1. Unzip the downloaded package.
2. Open the extracted folder as your AI agent workspace.
3. Send a prompt like the following, filling in your own input/output folders and requirements:

```
Read `AGENTS.md` and the example files under `docs/`. Help me configure `config.yaml` and `tmpl.yaml` for my batch ffmpeg transcoding job. Ask me for any missing details (input folder or file, output folder, transcode options or target format, upload settings). Check that the configuration is valid, then start the server with `transcoder -c config.yaml` (on Windows: `.\transcoder.exe -c config.yaml`) and tell me the URL to open.
```

## License

BSD 3-Clause License. See [LICENSE](LICENSE).
