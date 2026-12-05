package ffmpeg

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProbeJetsonFrameChecksDecoderGraphInput(t *testing.T) {
	for _, tc := range []struct {
		name, lines, errorText string
	}{
		{"automatic conversion",
			"[graph -1 input from stream 0:0 @ 0x1] w:1280 h:720 pixfmt:p012le tb:1/24000\n" +
				"[Parsed_showinfo_0 @ 0x2] fmt:yuv420p", ""},
		{"lower decoder precision",
			"[graph -1 input from stream 0:0 @ 0x1] w:1280 h:720 pixfmt:nv12 tb:1/24000\n" +
				"[Parsed_showinfo_0 @ 0x2] fmt:p012le", "decoder produced nv12 for 12-bit input"},
		{"lower precision after graph reinitialization",
			"[graph -1 input from stream 0:0 @ 0x1] w:1280 h:720 pixfmt:p012le tb:1/24000\n" +
				"[graph -1 input from stream 0:0 @ 0x2] w:1280 h:720 pixfmt:nv12 tb:1/24000",
			"decoder produced nv12 for 12-bit input"},
		{"unrelated pixel format",
			"[auto_scale_0 @ 0x1] pixfmt:p012le", "decoder did not report the decoded pixel format"},
		{"unverified decoder format",
			"[Parsed_showinfo_0 @ 0x2] fmt:p012le", "decoder did not report the decoded pixel format"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := baseSpec()
			spec.Bin = filepath.Join(t.TempDir(), "ffmpeg")
			spec.JetsonMMAPI, spec.CodecName, spec.BitDepth = true, "hevc", 12
			require.NoError(t, os.WriteFile(spec.Bin, []byte("#!/bin/sh\nprintf '%s\n' '"+tc.lines+"' >&2\n"), 0755))
			err := ProbeJetsonFrame(context.Background(), spec)
			if tc.errorText == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.errorText)
			}
		})
	}
}
