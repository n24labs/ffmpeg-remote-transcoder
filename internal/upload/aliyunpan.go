package upload

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrAliyunpanNotLoggedIn is returned when the CLI has no logged-in account.
var ErrAliyunpanNotLoggedIn = errors.New(`aliyunpan is not logged in; run "aliyunpan login" first`)

var (
	whoUIDPattern   = regexp.MustCompile(`当前帐号UID:\s*([0-9A-Za-z]+)`)
	taskIDPattern   = regexp.MustCompile(`^\[(\d+)\]`)
	progressPattern = regexp.MustCompile(`^\[(\d+)\]\s*↑.*?\((\d+(?:\.\d+)?)%\)`)
)

// Aliyunpan uploads files through the tickstep/aliyunpan CLI
// (https://github.com/tickstep/aliyunpan).
type Aliyunpan struct {
	Binary    string
	UID       string
	DriveID   string
	RemoteDir string

	accountMu    sync.Mutex
	accountReady bool
}

func (a *Aliyunpan) Name() string { return "aliyunpan" }

func (a *Aliyunpan) Upload(ctx context.Context, req Request, onProgress func(Progress)) error {
	if err := a.ensureAccount(ctx); err != nil {
		return err
	}
	files, err := resolveUploadFiles(req.Source, req.IsDir)
	if err != nil {
		return err
	}

	// The CLI stores a directory's own name under the target directory, so pass
	// each archive volume as an individual file argument to land directly in
	// RemoteDir. Flags must come before positional arguments.
	args := []string{"upload", "-p", "1", "-retry", "3", "-ow", "-driveId", a.DriveID}
	args = append(args, files...)
	args = append(args, a.RemoteDir)

	cmd := exec.CommandContext(ctx, a.Binary, args...)
	cmd.WaitDelay = 5 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("create aliyunpan stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("create aliyunpan stderr pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start aliyunpan: %w", err)
	}

	var (
		tailMu       sync.Mutex
		tailLines    []string
		successCount int
		failedTable  bool
		notLoggedIn  bool
	)
	addTail := func(line string) {
		line = strings.TrimSpace(line)
		if line == "" {
			return
		}
		if len(line) > 400 {
			line = line[:400] + "..."
		}
		tailMu.Lock()
		tailLines = append(tailLines, line)
		if len(tailLines) > 30 {
			tailLines = tailLines[len(tailLines)-30:]
		}
		tailMu.Unlock()
	}
	tailTextJoined := func() string {
		tailMu.Lock()
		defer tailMu.Unlock()
		return tailText(strings.Join(tailLines, "\n"), 2000)
	}

	var wg sync.WaitGroup
	wg.Go(func() {
		scanner := bufio.NewScanner(stderr)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		scanner.Split(splitCRLF)
		for scanner.Scan() {
			addTail(scanner.Text())
		}
	})

	tracker := &aliyunpanProgress{
		total:      len(files),
		percent:    make(map[int]float64),
		onProgress: onProgress,
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	scanner.Split(splitCRLF)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if id, pct, ok := parseAliyunpanProgress(line); ok {
			tracker.record(id, pct)
			continue
		}
		if id, ok := parseAliyunpanTaskID(line); ok {
			if strings.Contains(line, "上传文件成功") || strings.Contains(line, "秒传成功") {
				tracker.complete(id)
			}
		}
		if strings.Contains(line, "文件上传结果： 成功") {
			successCount++
		}
		if strings.Contains(line, "以下文件上传失败") {
			failedTable = true
		}
		if strings.Contains(line, "未登录账号") {
			notLoggedIn = true
		}
		addTail(line)
	}
	wg.Wait()
	waitErr := cmd.Wait()

	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if notLoggedIn {
		return ErrAliyunpanNotLoggedIn
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			if detail := tailTextJoined(); detail != "" {
				return fmt.Errorf("aliyunpan upload failed (exit code %d): %s", exitErr.ExitCode(), detail)
			}
			return fmt.Errorf("aliyunpan upload failed (exit code %d)", exitErr.ExitCode())
		}
		return fmt.Errorf("aliyunpan upload failed: %w", waitErr)
	}
	// The CLI exits 0 even when uploads fail, so verify from its output instead.
	if failedTable || successCount < len(files) {
		detail := tailTextJoined()
		if detail == "" {
			detail = "no success report from aliyunpan"
		}
		return fmt.Errorf("aliyunpan upload failed (%d/%d files succeeded): %s", successCount, len(files), detail)
	}
	if onProgress != nil {
		onProgress(Progress{Percent: 100})
	}
	return nil
}

func (a *Aliyunpan) ensureAccount(ctx context.Context) error {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	if a.accountReady {
		return nil
	}

	uid, err := a.whoUID(ctx)
	if err != nil {
		return err
	}
	if uid == a.UID {
		a.accountReady = true
		return nil
	}

	output, err := a.runCommand(ctx, "su", a.UID)
	if err != nil {
		return err
	}
	if strings.Contains(output, "切换用户失败") || strings.Contains(output, "未设置任何帐号") {
		return fmt.Errorf("aliyunpan switch to account %s failed: %s", a.UID, tailText(output, 300))
	}
	uid, err = a.whoUID(ctx)
	if err != nil {
		return err
	}
	if uid != a.UID {
		return fmt.Errorf("aliyunpan switch to account %s failed (active uid: %s)", a.UID, uid)
	}
	a.accountReady = true
	return nil
}

func (a *Aliyunpan) whoUID(ctx context.Context) (string, error) {
	output, err := a.runCommand(ctx, "who")
	if err != nil {
		if strings.Contains(output, "未登录账号") {
			return "", ErrAliyunpanNotLoggedIn
		}
		return "", err
	}
	if strings.Contains(output, "未登录账号") {
		return "", ErrAliyunpanNotLoggedIn
	}
	match := whoUIDPattern.FindStringSubmatch(output)
	if len(match) < 2 {
		return "", fmt.Errorf("cannot determine aliyunpan account: %s", tailText(output, 300))
	}
	return match[1], nil
}

func (a *Aliyunpan) runCommand(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, a.Binary, args...)
	cmd.WaitDelay = 5 * time.Second
	output, err := cmd.CombinedOutput()
	text := string(output)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return text, ctxErr
	}
	if err != nil {
		if detail := tailText(text, 400); detail != "" {
			return text, fmt.Errorf("aliyunpan %s failed: %s", args[0], detail)
		}
		return text, fmt.Errorf("aliyunpan %s failed: %w", args[0], err)
	}
	return text, nil
}

func resolveUploadFiles(source string, isDir bool) ([]string, error) {
	abs, err := filepath.Abs(source)
	if err != nil {
		return nil, fmt.Errorf("resolve upload source: %w", err)
	}
	if !isDir {
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("upload source not accessible: %w", err)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("upload source is a directory: %s", abs)
		}
		return []string{filepath.ToSlash(abs)}, nil
	}

	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, fmt.Errorf("read upload directory: %w", err)
	}
	var files []string
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			files = append(files, filepath.ToSlash(filepath.Join(abs, entry.Name())))
		}
	}
	slices.Sort(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("no files to upload in %s", abs)
	}
	return files, nil
}

func parseAliyunpanProgress(line string) (int, float64, bool) {
	match := progressPattern.FindStringSubmatch(line)
	if len(match) != 3 {
		return 0, 0, false
	}
	id, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, 0, false
	}
	pct, err := strconv.ParseFloat(match[2], 64)
	if err != nil {
		return 0, 0, false
	}
	return id, pct, true
}

func parseAliyunpanTaskID(line string) (int, bool) {
	match := taskIDPattern.FindStringSubmatch(line)
	if len(match) != 2 {
		return 0, false
	}
	id, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, false
	}
	return id, true
}

// aliyunpanProgress aggregates per-file progress lines into one overall
// percentage. With -p 1 files are uploaded sequentially, so the order of task
// ids matches the order of the local file arguments.
type aliyunpanProgress struct {
	total      int
	order      []int
	percent    map[int]float64
	maxEmitted float64
	onProgress func(Progress)
}

func (p *aliyunpanProgress) record(id int, pct float64) {
	pct = min(max(pct, 0), 100)
	index := slices.Index(p.order, id)
	if index < 0 {
		p.order = append(p.order, id)
		index = len(p.order) - 1
	}
	if prev, ok := p.percent[id]; ok && prev > pct {
		pct = prev
	}
	p.percent[id] = pct

	overall := 0.0
	if p.total > 0 {
		overall = (float64(index) + pct/100) / float64(p.total) * 100
	}
	overall = min(max(overall, 0), 100)
	if overall > p.maxEmitted {
		p.maxEmitted = overall
	}
	if p.onProgress != nil {
		p.onProgress(Progress{Percent: p.maxEmitted})
	}
}

func (p *aliyunpanProgress) complete(id int) {
	p.record(id, 100)
}

// splitCRLF splits on '\r', '\n' or "\r\n" so carriage-return progress lines
// from aliyunpan are emitted without waiting for a newline.
func splitCRLF(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i, b := range data {
		if b == '\r' || b == '\n' {
			if b == '\r' && i+1 < len(data) && data[i+1] == '\n' {
				return i + 2, data[:i], nil
			}
			return i + 1, data[:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}
