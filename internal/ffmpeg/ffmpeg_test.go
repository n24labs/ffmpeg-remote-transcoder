package ffmpeg

import "testing"

func TestFormatCommand(t *testing.T) {
	args := []string{
		"C:/Program Files/ffmpeg/ffmpeg.exe",
		"-y",
		"-i",
		"C:/Videos/clip with space.mp4",
		"-vf",
		"select='eq(pict_type,I)'",
		"-c:a",
		"aac",
	}
	want := `"C:/Program Files/ffmpeg/ffmpeg.exe" -y -i "C:/Videos/clip with space.mp4" -vf "select='eq(pict_type,I)'" -c:a aac`
	if got := FormatCommand(args); got != want {
		t.Fatalf("FormatCommand() = %q, want %q", got, want)
	}
}
