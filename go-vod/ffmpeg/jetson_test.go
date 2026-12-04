package ffmpeg

import (
	"strings"
	"testing"
)

func TestJetsonRendition(t *testing.T) {
	s := Spec{JetsonMMAPI: true, VAAPI: true, Width: 1920, Height: 1080, BitRate: 4000000, BitDepth: 8, FrameRate: 30, CodecName: "hevc", Quality: "1080p", Input: "clip.mp4"}
	args := strings.Join(BuildArgs(s), " ")
	for _, want := range []string{"-c:v hevc_nvmpi", "-c:v h264_nvmpi", "-level:v 4.1", "format=yuv420p,scale=", "-b:v 4000000"} {
		if !strings.Contains(args, want) {
			t.Fatal(args, "missing", want)
		}
	}
	for _, bad := range []string{"vaapi", "hwupload", "cuda"} {
		if strings.Contains(args, bad) {
			t.Fatal(args, "contains", bad)
		}
	}
	s.Copy = true
	if args := strings.Join(BuildArgs(s), " "); !strings.Contains(args, "-c:v copy") || strings.Contains(args, "nvmpi") {
		t.Fatal(args)
	}
	s.Copy, s.HDR, s.BitDepth = false, true, 10
	if args := strings.Join(BuildArgs(s), " "); strings.Contains(args, "hevc_nvmpi") || !strings.Contains(args, "tonemap") {
		t.Fatal(args)
	}
}
