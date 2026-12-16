package browse

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type Entry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
	Ext   string `json:"ext,omitempty"`
}

type Response struct {
	Path    string  `json:"path"`
	Parent  string  `json:"parent"`
	Entries []Entry `json:"entries"`
}

// List returns directory entries for path. An empty path returns the filesystem roots.
func List(path string) (*Response, error) {
	if strings.TrimSpace(path) == "" {
		return &Response{Entries: roots()}, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("path is not accessible: %w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("path is not a directory")
	}

	dirEntries, err := os.ReadDir(abs)
	if err != nil {
		return nil, fmt.Errorf("read directory: %w", err)
	}
	entries := make([]Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		entryPath := filepath.Join(abs, de.Name())
		entry := Entry{
			Name:  de.Name(),
			Path:  entryPath,
			IsDir: de.IsDir(),
		}
		if !entry.IsDir {
			if info, err := de.Info(); err == nil {
				entry.Size = info.Size()
			}
			entry.Ext = strings.ToLower(filepath.Ext(de.Name()))
		}
		entries = append(entries, entry)
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		if a.IsDir != b.IsDir {
			if a.IsDir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	return &Response{
		Path:    abs,
		Parent:  parentOf(abs),
		Entries: entries,
	}, nil
}

func parentOf(abs string) string {
	parent := filepath.Dir(abs)
	if parent == abs {
		return ""
	}
	if runtime.GOOS == "windows" {
		// Drive roots such as C:\ have no parent; go back to the drive list.
		if filepath.VolumeName(abs) == abs && strings.HasSuffix(abs, string(filepath.Separator)) {
			return ""
		}
		if filepath.VolumeName(parent)+string(filepath.Separator) == parent {
			return ""
		}
	}
	return parent
}

func roots() []Entry {
	if runtime.GOOS != "windows" {
		return []Entry{{Name: "/", Path: "/", IsDir: true}}
	}
	var entries []Entry
	for c := 'A'; c <= 'Z'; c++ {
		root := fmt.Sprintf("%c:\\", c)
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			entries = append(entries, Entry{Name: root, Path: root, IsDir: true})
		}
	}
	return entries
}
