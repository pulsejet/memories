package ffmpeg

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseFrameRate(t *testing.T) {
	require.Equal(t, 30, parseFrameRate("30/1"))
	require.Equal(t, 29, parseFrameRate("30000/1001"))
	require.Equal(t, 0, parseFrameRate("0/1"))
	require.Equal(t, 30, parseFrameRate("0/0"))
	require.Equal(t, 30, parseFrameRate("bogus"))
	require.Equal(t, 30, parseFrameRate(""))
}

func TestProbeDecoderFormatAndRate(t *testing.T) {
	info, err := ParseProbeJSON([]byte(`{"streams":[{"codec_type":"video","pix_fmt":"yuv444p","avg_frame_rate":"24/1","r_frame_rate":"60000/1001"}]}`))
	require.NoError(t, err)
	require.Equal(t, "yuv444p", info.PixFmt)
	require.Equal(t, 24, info.FrameRate)
	require.Equal(t, 60000.0/1001, info.NominalFPS)
}

func TestParseProbeJSONHDR(t *testing.T) {
	probe := func(stream string) bool {
		info, err := ParseProbeJSON([]byte(`{"streams":[` + stream + `]}`))
		require.NoError(t, err)
		return info.HDR
	}

	require.True(t, probe(`{"codec_type":"video","codec_name":"hevc","width":3840,"height":2160,`+
		`"pix_fmt":"yuv420p10le","color_space":"bt2020nc",`+
		`"color_transfer":"smpte2084","color_primaries":"bt2020"}`))
	require.True(t, probe(`{"codec_type":"video","codec_name":"hevc","pix_fmt":"yuv420p10le",`+
		`"color_transfer":"arib-std-b67"}`))
	require.True(t, probe(`{"codec_type":"video","codec_name":"hevc","pix_fmt":"p010le",`+
		`"color_space":"bt2020nc","color_primaries":"bt2020"}`))
	require.False(t, probe(`{"codec_type":"video","codec_name":"h264","pix_fmt":"yuv420p10le",`+
		`"color_space":"bt709","color_transfer":"bt709"}`))
	require.False(t, probe(`{"codec_type":"video","codec_name":"h264","pix_fmt":"yuv420p"}`))
	require.True(t, probe(`{"codec_type":"video","codec_name":"hevc","pix_fmt":"yuv420p14le",`+
		`"color_space":"bt2020nc"}`))
	require.False(t, probe(`{"codec_type":"video","codec_name":"h264","pix_fmt":"nv12",`+
		`"color_space":"bt2020nc"}`))
	// Dolby Vision as ffprobe reports it: codec_name stays hevc, and the
	// stream carries a DOVI configuration record.
	dovi := func(compat string) string {
		return `{"codec_type":"video","codec_name":"hevc","pix_fmt":"yuv420p10le",` +
			`"side_data_list":[{"side_data_type":"DOVI configuration record","dv_profile":5` + compat + `}]}`
	}
	require.True(t, probe(dovi(`,"dv_bl_signal_compatibility_id":0`)))
	require.True(t, probe(dovi(``)))
	require.False(t, probe(dovi(`,"dv_bl_signal_compatibility_id":2`)))
	require.False(t, probe(`{"codec_type":"video","codec_name":"dvvideo","pix_fmt":"yuv411p"}`))
}

func TestParseProbeJSONBitDepth(t *testing.T) {
	probe := func(pixFmt string) int {
		info, err := ParseProbeJSON([]byte(`{"streams":[{"codec_type":"video","pix_fmt":"` + pixFmt + `"}]}`))
		require.NoError(t, err)
		return info.BitDepth
	}

	for pix, depth := range map[string]int{
		"yuv420p10le": 10, "p010le": 10, "p010be": 10,
		"yuv420p12be": 12, "p012le": 12, "gray16le": 16, "p016le": 16,
	} {
		require.Equal(t, depth, probe(pix), pix)
	}
	for _, pix := range []string{"yuv420p", "nv12", "yuv444p", ""} {
		require.Equal(t, 8, probe(pix), pix)
	}
}

func TestParseProbeJSONAudio(t *testing.T) {
	withAudio, err := ParseProbeJSON([]byte(`{"streams":[` +
		`{"codec_type":"video","codec_name":"h264","width":64,"height":64},` +
		`{"codec_type":"audio","codec_name":"aac","channels":2,` +
		`"sample_rate":"48000","bit_rate":"128000"}]}`))
	require.NoError(t, err)
	require.Equal(t, "h264", withAudio.CodecName)
	require.Equal(t, AudioInfo{CodecName: "aac", Channels: 2, SampleRate: 48000, BitRate: 128000}, withAudio.Audio)

	silent, err := ParseProbeJSON([]byte(`{"streams":[` +
		`{"codec_type":"video","codec_name":"h264","width":64,"height":64}]}`))
	require.NoError(t, err)
	require.Equal(t, AudioInfo{}, silent.Audio)

	_, err = ParseProbeJSON([]byte(`{"streams":[` +
		`{"codec_type":"audio","codec_name":"aac"}]}`))
	require.Error(t, err)
}

func TestParseKeyframes(t *testing.T) {
	require.Equal(t,
		[]float64{0, 2.5},
		ParseKeyframes([]byte("0.000000,K__\n0.016683,___\n2.500000,K__\n")),
	)
	// Missing timestamps are skipped, not fatal
	require.Equal(t,
		[]float64{1.5},
		ParseKeyframes([]byte("N/A,___\n\n1.500000,K__\n")),
	)
	// Packets carrying side data gain trailing empty CSV fields
	require.Equal(t,
		[]float64{0},
		ParseKeyframes([]byte("0.000000,K__,\n")),
	)
	require.Empty(t, ParseKeyframes([]byte("")))
	// Probe JSON is not a keyframe grid
	require.Empty(t, ParseKeyframes([]byte(`{"streams":[]}`)))
}
