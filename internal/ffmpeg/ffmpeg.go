package ffmpeg

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Tools struct {
	FFmpeg  string
	FFprobe string
}

type Progress struct {
	Percent float64
	Speed   float64 // 0 means unknown
	Elapsed float64
	ETA     *float64 // nil means unknown
	Done    bool
}

func Resolve(installPath string) (*Tools, error) {
	ffmpegName := "ffmpeg"
	ffprobeName := "ffprobe"
	if installPath != "" {
		ffmpegName = filepath.Join(installPath, exeName("ffmpeg"))
		ffprobeName = filepath.Join(installPath, exeName("ffprobe"))
	}
	ffmpegPath, err := exec.LookPath(ffmpegName)
	if err != nil {
		return nil, fmt.Errorf("ffmpeg not found (%s): %w", ffmpegName, err)
	}
	ffprobePath, err := exec.LookPath(ffprobeName)
	if err != nil {
		return nil, fmt.Errorf("ffprobe not found (%s): %w", ffprobeName, err)
	}
	return &Tools{FFmpeg: ffmpegPath, FFprobe: ffprobePath}, nil
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func ProbeDuration(ctx context.Context, tools *Tools, input string) (float64, error) {
	cmd := exec.CommandContext(ctx, tools.FFprobe,
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		input,
	)
	out, err := cmd.Output()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, ctxErr
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			msg := strings.TrimSpace(string(exitErr.Stderr))
			if msg != "" {
				return 0, fmt.Errorf("ffprobe failed: %s", msg)
			}
		}
		return 0, fmt.Errorf("ffprobe failed: %w", err)
	}
	value := strings.TrimSpace(string(out))
	if value == "" || value == "N/A" {
		return 0, errors.New("ffprobe returned no duration")
	}
	duration, err := strconv.ParseFloat(value, 64)
	if err != nil || duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return 0, fmt.Errorf("invalid video duration: %q", value)
	}
	return duration, nil
}

// Producer describes a helper command (vspipe) whose stdout is piped into
// ffmpeg's stdin.
type Producer struct {
	Binary string
	Args   []string
	Dir    string
}

// RunTranscode runs ffmpeg (args[0] is the binary) and reports progress parsed
// from -progress pipe:1.
func RunTranscode(ctx context.Context, args []string, duration float64, onProgress func(Progress)) error {
	return runTranscode(ctx, nil, args, duration, onProgress)
}

// RunTranscodeWithProducer runs producer and pipes its stdout into ffmpeg's
// stdin, reporting progress parsed from ffmpeg's -progress pipe:1.
func RunTranscodeWithProducer(ctx context.Context, producer Producer, args []string, duration float64, onProgress func(Progress)) error {
	return runTranscode(ctx, &producer, args, duration, onProgress)
}

func runTranscode(ctx context.Context, producer *Producer, args []string, duration float64, onProgress func(Progress)) error {
	if len(args) == 0 {
		return errors.New("empty ffmpeg command")
	}
	if producer != nil && producer.Binary == "" {
		return errors.New("empty producer command")
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(runCtx, args[0], args[1:]...)
	cmd.WaitDelay = 5 * time.Second

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("create stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("create stderr pipe: %w", err)
	}

	var (
		prod       *exec.Cmd
		prodStderr io.ReadCloser
		dataRead   *os.File
		dataWrite  *os.File
	)
	if producer != nil {
		prod = exec.CommandContext(runCtx, producer.Binary, producer.Args...)
		prod.Dir = producer.Dir
		prod.WaitDelay = 5 * time.Second

		prodStderr, err = prod.StderrPipe()
		if err != nil {
			return fmt.Errorf("create vspipe stderr pipe: %w", err)
		}
		dataRead, dataWrite, err = os.Pipe()
		if err != nil {
			return fmt.Errorf("create vspipe pipe: %w", err)
		}
		prod.Stdout = dataWrite
		cmd.Stdin = dataRead
	}

	startTime := time.Now()
	var stderrTail lineTail
	var stderrWG sync.WaitGroup
	var prodStderrTail lineTail
	var prodStderrWG sync.WaitGroup

	if prod != nil {
		if err := prod.Start(); err != nil {
			_ = dataRead.Close()
			_ = dataWrite.Close()
			return fmt.Errorf("start vspipe: %w", err)
		}
		_ = dataWrite.Close()
		prodStderrWG.Go(func() {
			scanLines(prodStderr, prodStderrTail.add)
		})
	}

	if err := cmd.Start(); err != nil {
		if prod != nil {
			_ = dataRead.Close()
			cancel()
			prodStderrWG.Wait()
			_ = prod.Wait()
		}
		return fmt.Errorf("start ffmpeg: %w", err)
	}
	if dataRead != nil {
		_ = dataRead.Close()
	}

	stderrWG.Go(func() {
		scanLines(stderr, stderrTail.add)
	})

	var currentTime float64
	var speed float64
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case strings.HasPrefix(line, "out_time_us="):
			if v, err := strconv.ParseFloat(strings.TrimPrefix(line, "out_time_us="), 64); err == nil {
				currentTime = max(v/1_000_000, 0)
			}
		case strings.HasPrefix(line, "speed="):
			raw := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(line, "speed="), "x"), "X")
			if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
				speed = v
			}
		case strings.HasPrefix(line, "progress="):
			done := strings.TrimPrefix(line, "progress=") == "end"
			elapsed := time.Since(startTime).Seconds()
			percent := 0.0
			if done {
				percent = 100
			} else if duration > 0 {
				percent = min(max(currentTime/duration*100, 0), 100)
			}

			var eta *float64
			switch {
			case done:
				eta = new(0.0)
			case speed > 0:
				eta = new(max(duration-currentTime, 0) / speed)
			case percent > 0:
				eta = new(elapsed * (100 - percent) / percent)
			}

			if onProgress != nil {
				onProgress(Progress{
					Percent: percent,
					Speed:   speed,
					Elapsed: elapsed,
					ETA:     eta,
					Done:    done,
				})
			}
		}
	}

	stderrWG.Wait()
	waitErr := cmd.Wait()

	var prodWaitErr error
	if prod != nil {
		if waitErr != nil && ctx.Err() == nil {
			cancel()
		}
		prodStderrWG.Wait()
		prodWaitErr = prod.Wait()
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	ffmpegErr := commandError("ffmpeg", waitErr, stderrTail.String())
	if prod == nil {
		return ffmpegErr
	}
	prodErr := commandError("vspipe", prodWaitErr, prodStderrTail.String())
	switch {
	case ffmpegErr == nil:
		return prodErr
	case prodErr == nil:
		return ffmpegErr
	default:
		return errors.Join(prodErr, ffmpegErr)
	}
}

func scanLines(r io.Reader, add func(string)) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		add(scanner.Text())
	}
}

func commandError(name string, err error, stderrTail string) error {
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if msg := strings.TrimSpace(stderrTail); msg != "" {
			return fmt.Errorf("%s failed: %s", name, msg)
		}
		return fmt.Errorf("%s failed (exit code %d)", name, exitErr.ExitCode())
	}
	return fmt.Errorf("%s failed: %w", name, err)
}

type lineTail struct {
	mu    sync.Mutex
	lines []string
}

func (t *lineTail) add(line string) {
	line = strings.TrimSpace(line)
	if line == "" || isBannerNoise(line) {
		return
	}
	if len(line) > 400 {
		line = line[:400] + "..."
	}
	t.mu.Lock()
	t.lines = append(t.lines, line)
	if len(t.lines) > 20 {
		t.lines = t.lines[len(t.lines)-20:]
	}
	t.mu.Unlock()
}

func isBannerNoise(line string) bool {
	for _, prefix := range []string{
		"ffmpeg version ", "built with ", "configuration:", "libav", "libsw",
		"ffmpeg stats and", "Press [q]", "x265 [",
	} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

func (t *lineTail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	msg := strings.Join(t.lines, "\n")
	if len(msg) > 2000 {
		msg = msg[len(msg)-2000:]
	}
	return msg
}

// FormatCommand renders an argv slice as a single command line for display.
// Arguments containing whitespace or shell metacharacters are double-quoted.
func FormatCommand(args []string) string {
	parts := make([]string, len(args))
	for i, arg := range args {
		parts[i] = quoteCommandArg(arg)
	}
	return strings.Join(parts, " ")
}

func quoteCommandArg(arg string) string {
	if arg == "" {
		return `""`
	}
	safe := true
	for _, r := range arg {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("_-./\\:=+@%", r):
		default:
			safe = false
		}
		if !safe {
			break
		}
	}
	if safe {
		return arg
	}
	return `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
}
