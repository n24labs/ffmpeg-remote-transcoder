package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testTemplateYAML = `- name: test-folder
  type: folder
  input-file-suffix-filter: ['.mp4', '.mov']
  outfile-file-suffix: -out.mp4
  command-template:
    - 'ffmpeg -y'
    - '${INPUTFILE}'
    - '-map 0:v:0'
    - '-map 0:a'
    - '-vf scale=w=1024:h=512'
    - '-c:v libx265'
    - '-c:a copy'
    - '${OUTFILE}'
- name: explicit-i
  type: file
  outfile-file-suffix: -4k.mkv
  command-template:
    - 'ffmpeg -y'
    - '-i ${INPUTFILE}'
    - '-c:v copy'
    - '${OUTFILE}'
`

func loadTestSet(t *testing.T) *Set {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tmpl.yaml")
	if err := os.WriteFile(path, []byte(testTemplateYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestBuildCommandAddsInputFlagAndProgress(t *testing.T) {
	set := loadTestSet(t)
	tmpl, ok := set.Get("test-folder")
	if !ok {
		t.Fatal("template not found")
	}
	args := tmpl.BuildCommand("FFMPEGBIN", "IN.mp4", "OUT.mp4")
	joined := strings.Join(args, " ")
	if args[0] != "FFMPEGBIN" {
		t.Fatalf("first arg = %q, want FFMPEGBIN", args[0])
	}
	if !strings.Contains(joined, "-i IN.mp4") {
		t.Fatalf("missing -i before input: %q", joined)
	}
	if !strings.Contains(joined, "-progress pipe:1") {
		t.Fatalf("missing progress flags: %q", joined)
	}
	if !strings.HasSuffix(joined, "OUT.mp4") {
		t.Fatalf("output is not last: %q", joined)
	}
}

func TestBuildCommandExplicitInputFlagNotDuplicated(t *testing.T) {
	set := loadTestSet(t)
	tmpl, _ := set.Get("explicit-i")
	args := tmpl.BuildCommand("FFMPEGBIN", "IN.mov", "OUT.mkv")
	joined := strings.Join(args, " ")
	if strings.Count(joined, "-i") != 1 {
		t.Fatalf("expected exactly one -i: %q", joined)
	}
	if !strings.Contains(joined, "-i IN.mov") {
		t.Fatalf("missing explicit input: %q", joined)
	}
}

func TestOutputNameAndSuffixMatching(t *testing.T) {
	set := loadTestSet(t)
	tmpl, _ := set.Get("test-folder")
	if got := tmpl.OutputName("/dir/clip.mov"); got != "clip-out.mp4" {
		t.Fatalf("OutputName = %q", got)
	}
	if !tmpl.MatchesSuffix("CLIP.MP4") {
		t.Fatal("suffix matching should be case-insensitive")
	}
	if tmpl.MatchesSuffix("clip.mkv") {
		t.Fatal("mkv should not match filter")
	}
	if !tmpl.IsOwnOutput("clip-out.mp4") {
		t.Fatal("own output should be detected")
	}
}
