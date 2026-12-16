package upload

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseAliyunpanProgress(t *testing.T) {
	line := `[1] ↑ 21.00MB/21.00MB(21.50%) 702.53KB/s(702.70KB/s) in 15s, left 0s ............`
	id, pct, ok := parseAliyunpanProgress(line)
	if !ok || id != 1 || pct != 21.5 {
		t.Fatalf("parseAliyunpanProgress = (%d, %v, %v)", id, pct, ok)
	}
	if _, _, ok := parseAliyunpanProgress("加入上传队列: C:/a.mp4"); ok {
		t.Fatal("non-progress line should not parse")
	}
}

func TestAliyunpanProgressAggregation(t *testing.T) {
	var got []float64
	tracker := &aliyunpanProgress{
		total:   2,
		percent: make(map[int]float64),
		onProgress: func(p Progress) {
			got = append(got, p.Percent)
		},
	}
	tracker.record(1, 50)
	tracker.record(1, 100)
	tracker.complete(2)
	if len(got) != 3 || got[0] != 25 || got[1] != 50 || got[2] != 100 {
		t.Fatalf("aggregated progress = %v, want [25 50 100]", got)
	}

	var rapid []float64
	quick := &aliyunpanProgress{
		total:   3,
		percent: make(map[int]float64),
		onProgress: func(p Progress) {
			rapid = append(rapid, p.Percent)
		},
	}
	quick.complete(1)
	quick.complete(2)
	quick.record(2, 10) // late lower value for an earlier file must not regress
	quick.complete(3)
	if len(rapid) == 0 || rapid[len(rapid)-1] != 100 {
		t.Fatalf("rapid progress = %v, want final 100", rapid)
	}
	for i := 1; i < len(rapid); i++ {
		if rapid[i] < rapid[i-1] {
			t.Fatalf("progress regressed: %v", rapid)
		}
	}
}

func TestSplitCRLF(t *testing.T) {
	input := "[1] ↑ 10%\r[1] ↑ 20%\r\n[1] done\n"
	scanner := bufio.NewScanner(strings.NewReader(input))
	scanner.Split(splitCRLF)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{"[1] ↑ 10%", "[1] ↑ 20%", "[1] done"}
	if len(lines) != len(want) {
		t.Fatalf("lines = %q, want %q", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("lines[%d] = %q, want %q", i, lines[i], want[i])
		}
	}
}

func TestResolveUploadFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.7z.002", "a.7z.001"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := resolveUploadFiles(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || !strings.HasSuffix(files[0], "a.7z.001") || !strings.HasSuffix(files[1], "b.7z.002") {
		t.Fatalf("resolveUploadFiles = %v", files)
	}
}
