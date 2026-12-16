package upload

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ffmpeg-remote-transcoder/internal/config"
)

type ArchiveResult struct {
	TempDir string
	Files   []string
}

// Pack creates one 7z archive (possibly split into volumes) for the transcoded
// output file. When checksum is enabled, the sha256 file of the transcoded file
// is created and packed together with it.
func Pack(ctx context.Context, cfg *config.Config, tempRoot, outputPath string) (*ArchiveResult, error) {
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		return nil, fmt.Errorf("create temp root: %w", err)
	}
	tempDir, err := os.MkdirTemp(tempRoot, "upload-*")
	if err != nil {
		return nil, fmt.Errorf("create upload temp dir: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }

	archiveBase := filepath.Base(outputPath) + ".7z"
	if cfg.SevenZip.EnableRandomName {
		archiveBase = randomName(24) + ".7z"
	}
	archivePath := filepath.Join(tempDir, archiveBase)

	files := []string{outputPath}
	var checksumPath string
	if cfg.SevenZip.EnableGenerateChecksumFile {
		checksumPath = filepath.Join(tempDir, filepath.Base(outputPath)+".sha256")
		if err := writeSHA256File(outputPath, checksumPath); err != nil {
			cleanup()
			return nil, err
		}
		files = append(files, checksumPath)
	}

	args := []string{"a", "-y", "-t7z"}
	if cfg.SevenZip.Password != "" {
		args = append(args, "-p"+cfg.SevenZip.Password)
	}
	if cfg.SevenZip.EnableEncryptFilename {
		args = append(args, "-mhe=on")
	}
	if !cfg.SevenZip.DisableOnlyArchive {
		args = append(args, "-mx0")
	}
	if cfg.SevenZip.VolumeSize > 0 {
		args = append(args, fmt.Sprintf("-v%dm", cfg.SevenZip.VolumeSize))
	}
	args = append(args, archivePath)
	args = append(args, files...)

	cmd := exec.CommandContext(ctx, "7z", args...)
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		cleanup()
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		detail := tailText(string(out), 800)
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if detail != "" {
				return nil, fmt.Errorf("7z exited with code %d: %s", exitErr.ExitCode(), detail)
			}
			return nil, fmt.Errorf("7z exited with code %d", exitErr.ExitCode())
		}
		return nil, fmt.Errorf("7z failed: %w", err)
	}

	// The checksum file is packed inside the archive; remove the staging copy so
	// the upload directory only contains the archive volumes.
	if checksumPath != "" {
		_ = os.Remove(checksumPath)
	}

	entries, err := os.ReadDir(tempDir)
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("read archive temp dir: %w", err)
	}
	var archiveFiles []string
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			archiveFiles = append(archiveFiles, filepath.Join(tempDir, entry.Name()))
		}
	}
	slices.Sort(archiveFiles)
	if len(archiveFiles) == 0 {
		cleanup()
		return nil, errors.New("7z produced no archive files")
	}
	return &ArchiveResult{TempDir: tempDir, Files: archiveFiles}, nil
}

func writeSHA256File(srcPath, checksumPath string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open transcoded file for checksum: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("hash transcoded file: %w", err)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	content := fmt.Sprintf("%s  %s\n", sum, filepath.Base(srcPath))
	if err := os.WriteFile(checksumPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write checksum file: %w", err)
	}
	return nil
}

func randomName(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, n)
	maxN := big.NewInt(int64(len(alphabet)))
	for i := range out {
		v, err := rand.Int(rand.Reader, maxN)
		if err != nil {
			out[i] = alphabet[i%len(alphabet)]
			continue
		}
		out[i] = alphabet[v.Int64()]
	}
	return string(out)
}

func tailText(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) > maxLen {
		return s[len(s)-maxLen:]
	}
	return s
}
