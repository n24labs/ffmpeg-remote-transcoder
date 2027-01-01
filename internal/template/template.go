package template

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

const (
	TypeFolder = "folder"
	TypeFile   = "file"

	PlaceholderInput           = "${INPUTFILE}"
	PlaceholderInputFromVSPipe = "${INPUT_FROM_VSPIPE}"
	PlaceholderOutput          = "${OUTFILE}"
)

var allowedOutputExt = []string{".mp4", ".mkv", ".webm", ".mov"}

type VSPipeConfig struct {
	// Script is the VapourSynth script path. After Load it is an absolute path:
	// relative values are resolved against the workspace.
	Script string `yaml:"script"`
}

type Template struct {
	Name                  string        `yaml:"name"`
	Type                  string        `yaml:"type"`
	InputFileSuffixFilter []string      `yaml:"input-file-suffix-filter"`
	OutfileFileSuffix     string        `yaml:"outfile-file-suffix"`
	VSPipe                *VSPipeConfig `yaml:"vspipe"`
	CommandTemplate       []string      `yaml:"command-template"`

	tokens []string
}

type Set struct {
	list   []*Template
	byName map[string]*Template
}

// Load parses the template file. workspace is used to resolve relative vspipe
// script paths.
func Load(path, workspace string) (*Set, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read templates: %w", err)
	}

	var list []*Template
	if err := yaml.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}
	if len(list) == 0 {
		return nil, errors.New("no templates defined")
	}

	set := &Set{byName: make(map[string]*Template, len(list))}
	for i, t := range list {
		if err := t.prepare(workspace); err != nil {
			return nil, fmt.Errorf("template[%d] (%s): %w", i, t.Name, err)
		}
		if _, exists := set.byName[t.Name]; exists {
			return nil, fmt.Errorf("duplicate template name: %q", t.Name)
		}
		set.byName[t.Name] = t
		set.list = append(set.list, t)
	}
	return set, nil
}

func (t *Template) prepare(workspace string) error {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		return errors.New("name must not be empty")
	}
	if t.Type != TypeFolder && t.Type != TypeFile {
		return fmt.Errorf("type must be %q or %q, got %q", TypeFolder, TypeFile, t.Type)
	}
	if t.OutfileFileSuffix == "" {
		return errors.New("outfile-file-suffix must not be empty")
	}
	ext := strings.ToLower(filepath.Ext(t.OutfileFileSuffix))
	if !slices.Contains(allowedOutputExt, ext) {
		slog.Warn("outfile-file-suffix is not a common media extension; continuing, but transcoding or playback may fail",
			"template", t.Name, "outfile-file-suffix", t.OutfileFileSuffix, "common", allowedOutputExt)
	}

	for i, s := range t.InputFileSuffixFilter {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" && !strings.HasPrefix(s, ".") {
			s = "." + s
		}
		t.InputFileSuffixFilter[i] = s
	}

	if len(t.CommandTemplate) == 0 {
		return errors.New("command-template must not be empty")
	}

	var tokens []string
	for lineNo, line := range t.CommandTemplate {
		parts, err := splitCommandLine(line)
		if err != nil {
			return fmt.Errorf("command-template line %d: %w", lineNo+1, err)
		}
		tokens = append(tokens, parts...)
	}
	if len(tokens) == 0 {
		return errors.New("command-template is empty")
	}
	if !strings.EqualFold(tokens[0], "ffmpeg") {
		return fmt.Errorf("command-template must start with ffmpeg, got %q", tokens[0])
	}
	if !slices.ContainsFunc(tokens, func(s string) bool {
		return strings.Contains(s, PlaceholderOutput)
	}) {
		return fmt.Errorf("command-template must contain %s", PlaceholderOutput)
	}

	hasVSPipeInput := slices.ContainsFunc(tokens, func(s string) bool {
		return strings.Contains(s, PlaceholderInputFromVSPipe)
	})
	if t.VSPipe != nil {
		script := strings.TrimSpace(t.VSPipe.Script)
		if script == "" {
			return errors.New("vspipe.script must not be empty")
		}
		if !filepath.IsAbs(script) {
			script = filepath.Join(workspace, script)
		}
		script = filepath.Clean(script)
		info, err := os.Stat(script)
		if err != nil {
			return fmt.Errorf("vspipe.script %q: %w", script, err)
		}
		if info.IsDir() {
			return fmt.Errorf("vspipe.script %q is a directory, want a file", script)
		}
		t.VSPipe.Script = script
		if !hasVSPipeInput {
			return fmt.Errorf("command-template must contain %s when vspipe is configured", PlaceholderInputFromVSPipe)
		}
	} else if hasVSPipeInput {
		return fmt.Errorf("command-template uses %s but vspipe is not configured", PlaceholderInputFromVSPipe)
	}

	t.tokens = tokens
	return nil
}

// BuildCommand returns the ffmpeg argv with placeholders substituted and progress
// reporting flags injected before the output file argument.
func (t *Template) BuildCommand(ffmpegBin, input, output string) []string {
	hasProgress := slices.Contains(t.tokens, "-progress")
	args := make([]string, 0, len(t.tokens)+6)
	injected := false
	for _, tok := range t.tokens {
		if !injected && !hasProgress && strings.Contains(tok, PlaceholderOutput) {
			args = append(args, "-progress", "pipe:1", "-nostats", "-stats_period", "0.5")
			injected = true
		}
		// Templates write input placeholders on their own lines (without "-i"),
		// while some may explicitly write "-i <placeholder>". Support both.
		if tok == PlaceholderInputFromVSPipe {
			if len(args) == 0 || args[len(args)-1] != "-i" {
				args = append(args, "-i")
			}
			args = append(args, "-")
			continue
		}
		if tok == PlaceholderInput {
			if len(args) == 0 || args[len(args)-1] != "-i" {
				args = append(args, "-i")
			}
			args = append(args, input)
			continue
		}
		v := strings.ReplaceAll(tok, PlaceholderInput, input)
		v = strings.ReplaceAll(v, PlaceholderInputFromVSPipe, "-")
		v = strings.ReplaceAll(v, PlaceholderOutput, output)
		if len(args) == 0 && strings.EqualFold(v, "ffmpeg") {
			v = ffmpegBin
		}
		args = append(args, v)
	}
	return args
}

// VSPipeArgs returns the vspipe argv (excluding the executable name) used to
// decode input for a template with a configured vspipe script.
func (t *Template) VSPipeArgs(input string) []string {
	if t.VSPipe == nil {
		return nil
	}
	return []string{"-c", "y4m", "--arg", "input_file=" + input, t.VSPipe.Script, "-"}
}

// MatchesSuffix reports whether name has one of the folder template's input suffixes.
func (t *Template) MatchesSuffix(name string) bool {
	lower := strings.ToLower(name)
	return slices.ContainsFunc(t.InputFileSuffixFilter, func(s string) bool {
		return s != "" && strings.HasSuffix(lower, s)
	})
}

// IsOwnOutput reports whether name already ends with this template's output suffix.
func (t *Template) IsOwnOutput(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), strings.ToLower(t.OutfileFileSuffix))
}

// OutputName maps an input file name to the output file name (same directory).
func (t *Template) OutputName(inputPath string) string {
	base := filepath.Base(inputPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	return stem + t.OutfileFileSuffix
}

func (s *Set) List() []*Template {
	return slices.Clone(s.list)
}

func (s *Set) Get(name string) (*Template, bool) {
	t, ok := s.byName[name]
	return t, ok
}

// splitCommandLine tokenizes one human-readable template line, honoring single
// and double quotes and backslash escapes outside single quotes.
func splitCommandLine(line string) ([]string, error) {
	var (
		args     []string
		buf      strings.Builder
		inSingle bool
		inDouble bool
		escaped  bool
		hasToken bool
	)
	for _, r := range line {
		switch {
		case escaped:
			buf.WriteRune(r)
			escaped = false
			hasToken = true
		case r == '\\' && !inSingle:
			escaped = true
			hasToken = true
		case r == '\'' && !inDouble:
			inSingle = !inSingle
			hasToken = true
		case r == '"' && !inSingle:
			inDouble = !inDouble
			hasToken = true
		case unicode.IsSpace(r) && !inSingle && !inDouble:
			if hasToken {
				args = append(args, buf.String())
				buf.Reset()
				hasToken = false
			}
		default:
			buf.WriteRune(r)
			hasToken = true
		}
	}
	if inSingle || inDouble {
		return nil, errors.New("unterminated quote")
	}
	if escaped {
		buf.WriteRune('\\')
	}
	if hasToken {
		args = append(args, buf.String())
	}
	return args, nil
}
