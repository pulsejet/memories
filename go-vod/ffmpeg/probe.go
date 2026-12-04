// Package ffmpeg owns everything that shells out to the ffmpeg toolchain:
// probing inputs, building transcoder arguments and naming output segments.
package ffmpeg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	ffprobe "github.com/vansante/go-ffprobe"
)

const (
	EncoderCopy   = "copy"
	EncoderX264   = "libx264"
	EncoderVAAPI  = "h264_vaapi"
	EncoderNVENC  = "h264_nvenc"
	EncoderJetson = "h264_nvmpi"

	QualityMax = "max"
	CodecH264  = "h264"

	probeTimeout    = 5 * time.Second
	keyframeTimeout = 5 * time.Minute
	defaultBitRate  = 5000000
	defaultFrameNum = 30
)

type VideoInfo struct {
	Width      int
	Height     int
	Duration   time.Duration
	FrameRate  int
	CodecName  string
	BitRate    int
	Rotation   int
	HDR        bool
	BitDepth   int
	PixFmt     string
	NominalFPS float64
	Audio      AudioInfo
}

// AudioInfo describes the first audio stream; empty when silent.
type AudioInfo struct {
	CodecName  string
	Channels   int
	SampleRate int
	BitRate    int
}

type sideData struct {
	SideDataType string `json:"side_data_type"`
	Rotation     int    `json:"rotation"`
	DVCompatID   *int   `json:"dv_bl_signal_compatibility_id"`
}

type videoStream struct {
	ffprobe.Stream
	SideDataList   []sideData `json:"side_data_list"`
	ColorTransfer  string     `json:"color_transfer"`
	ColorPrimaries string     `json:"color_primaries"`
}

type probeOutput struct {
	Streams []videoStream   `json:"streams"`
	Format  *ffprobe.Format `json:"format"`
}

// Probe runs ffprobe and parses the first video stream.
func Probe(ctx context.Context, bin, fileURL, headers string) (VideoInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	args := []string{
		"-v", "error",
	}
	args = append(args, remoteInputArgs(headers)...)
	args = append(args,
		"-show_entries", "format:stream",
		"-of", "json",
		fileURL,
	)
	out, serr, err := runFFprobe(ctx, bin, args...)
	if err != nil {
		return VideoInfo{}, fmt.Errorf("ffprobe %s: %w: %s", fileURL, err, serr)
	}
	return ParseProbeJSON(out)
}

// runFFprobe executes the binary, capturing stdout and stderr.
func runFFprobe(ctx context.Context, bin string, args ...string) (stdout, stderr []byte, err error) {
	cmd := Command(ctx, bin, args...)
	var out, serr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &serr
	err = cmd.Run()
	return out.Bytes(), serr.Bytes(), err
}

// ParseProbeJSON parses Probe output, defaulting missing fields.
func ParseProbeJSON(data []byte) (VideoInfo, error) {
	var out probeOutput
	if err := json.Unmarshal(data, &out); err != nil {
		return VideoInfo{}, err
	}
	var s *videoStream
	for i := range out.Streams {
		if out.Streams[i].CodecType == "video" {
			s = &out.Streams[i]
			break
		}
	}
	if s == nil {
		return VideoInfo{}, errors.New("no video streams found")
	}

	var duration time.Duration
	if s.Duration != "" {
		if secs, err := strconv.ParseFloat(s.Duration, 64); err == nil {
			duration = time.Duration(secs * float64(time.Second))
		}
	} else if out.Format != nil {
		duration = out.Format.Duration()
	}

	bitRate, err := strconv.Atoi(s.BitRate)
	if err != nil {
		bitRate = defaultBitRate
	}

	return VideoInfo{
		Width:      s.Width,
		Height:     s.Height,
		Duration:   duration,
		FrameRate:  parseFrameRate(s.AvgFrameRate),
		CodecName:  s.CodecName,
		BitRate:    bitRate,
		Rotation:   probeRotation(*s),
		HDR:        probeHDR(*s),
		BitDepth:   probeBitDepth(s.PixFmt),
		PixFmt:     s.PixFmt,
		NominalFPS: frameRate(s.RFrameRate, 0),
		Audio:      probeAudio(out.Streams),
	}, nil
}

// probeAudio describes the first audio stream; empty when silent.
func probeAudio(streams []videoStream) AudioInfo {
	for i := range streams {
		st := &streams[i]
		if st.CodecType != "audio" || st.CodecName == "" {
			continue
		}
		rate, _ := strconv.Atoi(st.SampleRate)
		br, _ := strconv.Atoi(st.BitRate)
		return AudioInfo{
			CodecName:  st.CodecName,
			Channels:   st.Channels,
			SampleRate: rate,
			BitRate:    br,
		}
	}
	return AudioInfo{}
}

// parseFrameRate parses a "num/den" frame rate, defaulting to 30fps.
func parseFrameRate(frac string) int {
	return int(frameRate(frac, defaultFrameNum))
}

// frameRate uses fallback when ffprobe omits the rate or reports 0/0.
func frameRate(frac string, fallback float64) float64 {
	parts := strings.Split(frac, "/")
	if len(parts) != 2 {
		return fallback
	}
	num, e1 := strconv.Atoi(parts[0])
	den, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || den == 0 {
		return fallback
	}
	return float64(num) / float64(den)
}

// probeRotation reads rotation from display-matrix side data, else tags.
func probeRotation(s videoStream) int {
	for _, sd := range s.SideDataList {
		if sd.SideDataType == "Display Matrix" {
			return sd.Rotation
		}
	}
	return s.Tags.Rotate
}

// probeBitDepth reads sample depth from the pix_fmt name, 8 when unknown.
// Matched on explicit suffixes since Contains "12" would match nv12.
func probeBitDepth(pixFmt string) int {
	for _, depth := range []int{10, 12, 14, 16} {
		d := strconv.Itoa(depth)
		if strings.HasSuffix(pixFmt, d+"le") || strings.HasSuffix(pixFmt, d+"be") {
			return depth
		}
	}
	return 8
}

// probeHDR detects HDR from transfer and color metadata.
func probeHDR(s videoStream) bool {
	switch s.ColorTransfer {
	case "smpte2084", "arib-std-b67":
		return true
	}
	// Dolby Vision, notably profile 5 whose base layer has no SDR or HDR10
	// transfer tags at all. An SDR-compatible base layer stays SDR.
	for _, sd := range s.SideDataList {
		if sd.SideDataType == "DOVI configuration record" {
			return sd.DVCompatID == nil || *sd.DVCompatID != 2 // 2: SDR base layer
		}
	}
	if s.ColorSpace == "bt2020nc" || s.ColorSpace == "bt2020c" || s.ColorPrimaries == "bt2020" {
		return probeBitDepth(s.PixFmt) > 8
	}
	return false
}

// Keyframes runs ffprobe and parses keyframe timestamps in seconds.
func Keyframes(ctx context.Context, bin, fileURL, headers string) ([]float64, error) {
	ctx, cancel := context.WithTimeout(ctx, keyframeTimeout)
	defer cancel()

	args := []string{
		"-v", "error",
	}
	args = append(args, remoteInputArgs(headers)...)
	args = append(args,
		"-select_streams", "v:0",
		"-show_entries", "packet=pts_time,flags",
		"-of", "csv=p=0",
		fileURL,
	)
	out, serr, err := runFFprobe(ctx, bin, args...)
	if err != nil {
		return nil, fmt.Errorf("ffprobe keyframes %s: %w: %s", fileURL, err, serr)
	}
	return ParseKeyframes(out), nil
}

// ParseKeyframes parses Keyframes output, keeping keyframe (K) packets,
// so garbage yields an empty slice and callers fall back to re-encoding.
func ParseKeyframes(data []byte) []float64 {
	var out []float64
	for line := range strings.SplitSeq(string(data), "\n") {
		pts, flags, _ := strings.Cut(strings.TrimSpace(line), ",")
		if !strings.Contains(flags, "K") {
			continue
		}
		if ts, err := strconv.ParseFloat(pts, 64); err == nil {
			out = append(out, ts)
		}
	}
	return out
}
