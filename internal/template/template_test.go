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

func TestLoadAllowsNonStandardOutputSuffixWithWarning(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tmpl.yaml")
	content := `- name: audio
  type: folder
  input-file-suffix-filter: ['.mp4']
  outfile-file-suffix: -out.m4a
  command-template:
    - 'ffmpeg -y'
    - '${INPUTFILE}'
    - '${OUTFILE}'
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := Load(path, dir)
	if err != nil {
		t.Fatalf("Load() error = %v, want non-standard suffix to be allowed", err)
	}
	if _, ok := set.Get("audio"); !ok {
		t.Fatal("audio template not loaded")
	}
}

func loadTestSet(t *testing.T) *Set {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tmpl.yaml")
	if err := os.WriteFile(path, []byte(testTemplateYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := Load(path, filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

const testVSPipeYAML = `- name: vpy
  type: folder
  input-file-suffix-filter: ['.mp4']
  outfile-file-suffix: -out.mp4
  vspipe:
    script: 'script.vpy'
  command-template:
    - 'ffmpeg -y'
    - '${INPUT_FROM_VSPIPE}'
    - '${INPUTFILE}'
    - '-map 0:v:0'
    - '${OUTFILE}'
`

func writeTemplate(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "tmpl.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeScript(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("import vapoursynth as vs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestVSPipeScriptResolvesAgainstWorkspaceAndBuildsCommands(t *testing.T) {
	workspace := t.TempDir()
	scriptPath := filepath.Join(workspace, "script.vpy")
	writeScript(t, scriptPath)

	tmplPath := writeTemplate(t, t.TempDir(), testVSPipeYAML)
	set, err := Load(tmplPath, workspace)
	if err != nil {
		t.Fatal(err)
	}
	tmpl, ok := set.Get("vpy")
	if !ok {
		t.Fatal("template not found")
	}
	if tmpl.VSPipe == nil || tmpl.VSPipe.Script != scriptPath {
		t.Fatalf("VSPipe script = %+v, want %q", tmpl.VSPipe, scriptPath)
	}

	inputs := tmpl.VSPipeArgs("IN.mp4")
	wantInputs := []string{"-c", "y4m", "--arg", "input_file=IN.mp4", scriptPath, "-"}
	if strings.Join(inputs, "|") != strings.Join(wantInputs, "|") {
		t.Fatalf("VSPipeArgs = %q, want %q", inputs, wantInputs)
	}

	args := tmpl.BuildCommand("FFMPEGBIN", "IN.mp4", "OUT.mp4")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-i - -i IN.mp4") {
		t.Fatalf("expected vspipe input then original input: %q", joined)
	}
	if strings.Count(joined, "-i") != 2 {
		t.Fatalf("expected exactly two -i flags: %q", joined)
	}
	if !strings.Contains(joined, "-progress pipe:1") || !strings.HasSuffix(joined, "OUT.mp4") {
		t.Fatalf("progress flags or output position wrong: %q", joined)
	}
}

func TestVSPipeAbsoluteScriptPathIsPreserved(t *testing.T) {
	scriptDir := t.TempDir()
	scriptPath := filepath.Join(scriptDir, "abs.vpy")
	writeScript(t, scriptPath)

	content := strings.Replace(testVSPipeYAML, "script: 'script.vpy'", "script: '"+scriptPath+"'", 1)
	tmplPath := writeTemplate(t, t.TempDir(), content)
	set, err := Load(tmplPath, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tmpl, _ := set.Get("vpy")
	if tmpl.VSPipe == nil || tmpl.VSPipe.Script != scriptPath {
		t.Fatalf("VSPipe script = %+v, want %q", tmpl.VSPipe, scriptPath)
	}
}

func TestVSPipeValidation(t *testing.T) {
	workspace := t.TempDir()
	writeScript(t, filepath.Join(workspace, "script.vpy"))
	dirAsScript := filepath.Join(workspace, "adir")
	if err := os.Mkdir(dirAsScript, 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name: "empty script",
			content: `- name: t
  type: folder
  outfile-file-suffix: -out.mp4
  vspipe: {}
  command-template: ['ffmpeg', '${INPUT_FROM_VSPIPE}', '${OUTFILE}']
`,
			wantErr: "vspipe.script must not be empty",
		},
		{
			name: "blank script",
			content: `- name: t
  type: folder
  outfile-file-suffix: -out.mp4
  vspipe:
    script: '   '
  command-template: ['ffmpeg', '${INPUT_FROM_VSPIPE}', '${OUTFILE}']
`,
			wantErr: "vspipe.script must not be empty",
		},
		{
			name: "missing script file",
			content: `- name: t
  type: folder
  outfile-file-suffix: -out.mp4
  vspipe:
    script: 'missing.vpy'
  command-template: ['ffmpeg', '${INPUT_FROM_VSPIPE}', '${OUTFILE}']
`,
			wantErr: "missing.vpy",
		},
		{
			name: "script is directory",
			content: `- name: t
  type: folder
  outfile-file-suffix: -out.mp4
  vspipe:
    script: 'adir'
  command-template: ['ffmpeg', '${INPUT_FROM_VSPIPE}', '${OUTFILE}']
`,
			wantErr: "is a directory",
		},
		{
			name: "enabled without placeholder",
			content: `- name: t
  type: folder
  outfile-file-suffix: -out.mp4
  vspipe:
    script: 'script.vpy'
  command-template: ['ffmpeg', '${INPUTFILE}', '${OUTFILE}']
`,
			wantErr: "command-template must contain ${INPUT_FROM_VSPIPE}",
		},
		{
			name: "placeholder without vspipe",
			content: `- name: t
  type: folder
  outfile-file-suffix: -out.mp4
  command-template: ['ffmpeg', '${INPUT_FROM_VSPIPE}', '${OUTFILE}']
`,
			wantErr: "command-template uses ${INPUT_FROM_VSPIPE} but vspipe is not configured",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tmplPath := writeTemplate(t, t.TempDir(), tc.content)
			_, err := Load(tmplPath, workspace)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load error = %v, want containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestVSPipeNullIsDisabled(t *testing.T) {
	content := `- name: t
  type: folder
  outfile-file-suffix: -out.mp4
  vspipe:
  command-template: ['ffmpeg', '${INPUTFILE}', '${OUTFILE}']
`
	tmplPath := writeTemplate(t, t.TempDir(), content)
	set, err := Load(tmplPath, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tmpl, _ := set.Get("t")
	if tmpl.VSPipe != nil {
		t.Fatalf("VSPipe = %+v, want nil for null vspipe", tmpl.VSPipe)
	}
}

func TestVSPipeExplicitInputFlagNotDuplicated(t *testing.T) {
	workspace := t.TempDir()
	writeScript(t, filepath.Join(workspace, "script.vpy"))
	content := `- name: t
  type: folder
  outfile-file-suffix: -out.mp4
  vspipe:
    script: 'script.vpy'
  command-template:
    - 'ffmpeg'
    - '-i ${INPUT_FROM_VSPIPE}'
    - '-i ${INPUTFILE}'
    - '${OUTFILE}'
`
	tmplPath := writeTemplate(t, t.TempDir(), content)
	set, err := Load(tmplPath, workspace)
	if err != nil {
		t.Fatal(err)
	}
	tmpl, _ := set.Get("t")
	args := tmpl.BuildCommand("FFMPEGBIN", "IN.mp4", "OUT.mp4")
	joined := strings.Join(args, " ")
	if strings.Count(joined, "-i") != 2 || !strings.Contains(joined, "-i - -i IN.mp4") {
		t.Fatalf("explicit -i handling wrong: %q", joined)
	}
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
