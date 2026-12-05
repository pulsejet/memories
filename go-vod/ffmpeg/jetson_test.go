package ffmpeg

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestJetsonRendition(t *testing.T) {
	s := baseSpec()
	s.JetsonMMAPI, s.VAAPI = true, true
	s.CodecName = "hevc"
	s.BitRate = 4_000_000

	args := func() string { return strings.Join(BuildArgs(s), " ") }
	c := args()
	require.Contains(t, c, "-max_error_rate 0 -c:v hevc_nvmpi")
	require.Contains(t, c, "-c:v h264_nvmpi -b:v 4000000")
	require.Contains(t, c, "format=yuv420p,scale=")
	require.Contains(t, c, "force_divisible_by=2:out_range=limited")
	require.NotContains(t, c, "hwupload")

	s.Copy = true
	require.Equal(t, EncoderCopy, Encoder(s))
	require.NotContains(t, args(), "nvmpi")
}

func TestJetsonHighBitDepthDecoderOutput(t *testing.T) {
	s := baseSpec()
	s.JetsonMMAPI, s.CodecName, s.BitDepth = true, "hevc", 10
	input, _, _ := strings.Cut(strings.Join(BuildArgs(s), " "), " -i ")
	require.Contains(t, input, "-c:v hevc_nvmpi -output_format p010le")
	s.CodecName = "vp9"
	input, _, _ = strings.Cut(strings.Join(BuildArgs(s), " "), " -i ")
	require.Contains(t, input, "-c:v vp9_nvmpi -output_format p010le")
	s.BitDepth = 12
	for _, codec := range []string{"vp9", "hevc"} {
		s.CodecName = codec
		input, _, _ = strings.Cut(strings.Join(BuildArgs(s), " "), " -i ")
		require.Contains(t, input, "-c:v "+codec+"_nvmpi -output_format p012le")
	}
	s.SoftwareDecode = true
	require.NotContains(t, BuildArgs(s), "-output_format")
}

func TestJetsonMP4MediaDescriptor(t *testing.T) {
	s := baseSpec()
	s.JetsonMMAPI = true
	require.Contains(t, MP4Args(s), "pipe:3")
}
