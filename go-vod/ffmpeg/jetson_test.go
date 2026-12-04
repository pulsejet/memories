package ffmpeg

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestJetsonRendition(t *testing.T) {
	s := baseSpec()
	s.JetsonMMAPI, s.VAAPI = true, true
	s.CodecName, s.PixFmt = "hevc", "yuv420p"
	s.NominalFPS, s.BitRate = 30000.0/1001, 4_000_000

	args := func() string { return strings.Join(BuildArgs(s), " ") }
	c := args()
	require.Contains(t, c, "-c:v hevc_nvmpi")
	require.Contains(t, c, "-c:v h264_nvmpi -b:v 4000000 -level:v 4.1")
	require.Contains(t, c, "format=yuv420p,scale=")
	require.NotContains(t, c, "hwupload")

	for _, rate := range []float64{0, 30.9, 60} {
		s.NominalFPS = rate
		require.NotContains(t, args(), "-level:v", rate)
	}
	s.Copy = true
	require.Equal(t, EncoderCopy, Encoder(s))
	require.NotContains(t, args(), "nvmpi")
}

func TestJetsonNativeDecode(t *testing.T) {
	s := baseSpec()
	s.JetsonMMAPI, s.CodecName = true, "h264"
	for _, pix := range []string{"yuv444p", "yuv420p10le", ""} {
		s.PixFmt = pix
		args := BuildArgs(s)
		input, _, _ := strings.Cut(strings.Join(args, " "), " -i ")
		require.NotContains(t, input, "_nvmpi", pix)
		require.Contains(t, args, EncoderJetson, pix)
	}
	s.HDR, s.PixFmt = true, "yuv420p"
	c := strings.Join(BuildArgs(s), " ")
	require.Contains(t, c, "tonemap=hable")
	require.NotContains(t, strings.SplitN(c, " -i ", 2)[0], "_nvmpi")
}
