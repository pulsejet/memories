package ffmpeg

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Spec describes one transcode job: which input to read, which rendition to
// produce and which encoder backend to use. It is a flat bag of plain values
// (no live server state), so argument building stays pure: the same Spec
// always yields the same argv, reviewable and testable without binaries.
//
// The zero value selects software x264. Set VAAPI or NVENC (never both;
// VAAPI wins) for hardware. JetsonMMAPI overrides both.
//
// Fields tagged `hwprobe:"key"` can decide whether an encode graph works
// on this host; see HWProbeKey.
type Spec struct {
	// Bin is the ffmpeg executable. Informational only (callers prepend it
	// via exec.Command); kept so tests render complete command lines.
	Bin string `hwprobe:"key"`
	// Input is the Nextcloud file URL handed to "-i".
	Input string
	// Headers is the ffmpeg "-headers" block.
	Headers string

	// StartAt seeks before decoding; <= 0 emits no "-ss".
	StartAt float64
	// HLS marks segment output (vs progressive file).
	HLS bool

	// Quality is the rendition label ("480p", …, QualityMax). Anything but
	// QualityMax enables the downscale filter.
	Quality string `hwprobe:"key"`
	// Width is always the larger source dimension, scaled proportionally
	// (callers swap axes for portrait sources).
	Width, Height int `hwprobe:"key"`
	// QF is the quality factor: CRF (x264), global_quality (VA-API), CQ (NVENC).
	QF int
	// FrameRate is the probed source fps, truncated to int. Only sizes the
	// GOP when UseGopSize is set.
	FrameRate int
	// Rotation is the probed source rotation (-90, 90, ±180, 0), applied as
	// an explicit transpose filter when UseTranspose is set.
	Rotation int `hwprobe:"key"`
	// HDR marks sources needing SDR tonemapping.
	HDR bool `hwprobe:"key"`
	// BitDepth is the source sample depth, 8 when unknown.
	BitDepth int `hwprobe:"key"`
	// Audio is the first audio stream; empty when silent.
	Audio AudioInfo
	// ChunkSize is the target segment length in whole seconds. Drives
	// -hls_time and the forced-keyframe interval.
	ChunkSize int

	// JetsonMMAPI uses nvmpi with system-memory frames and the rendition bitrate.
	JetsonMMAPI    bool
	BitRate        int // bits per second
	SoftwareDecode bool
	SoftwareEncode bool

	// VAAPI selects h264_vaapi on VAAPIDevice; VAAPILowPower adds
	// "-low_power 1" for fixed-function encode blocks.
	VAAPI, VAAPILowPower bool `hwprobe:"key"`
	// VAAPIDevice is the VA-API render node; empty selects /dev/dri/renderD128.
	VAAPIDevice string `hwprobe:"key"`
	// VAAPIOpenCL enables GPU HDR tonemapping after a successful interop probe.
	VAAPIOpenCL bool
	// NVENC selects h264_nvenc with CUDA offload. NVENCScale picks the scaler
	// ("cuda" or "npp"); NVENCTemporalAQ enables temporal AQ.
	NVENC, NVENCTemporalAQ bool   `hwprobe:"key"`
	NVENCScale             string `hwprobe:"key"`
	// NVENCCUDA enables GPU HDR tonemapping after a successful pipeline probe.
	NVENCCUDA bool

	// UseTranspose disables ffmpeg autorotation (-noautorotate) and rotates
	// manually instead. Autorotation fails silently on some hardware paths
	// and never applies to HLS segments; see
	// https://trac.ffmpeg.org/ticket/8329.
	UseTranspose bool `hwprobe:"key"`
	// ForceSwTranspose rotates on the CPU (hwdownload → transpose → hwupload)
	// to dodge broken hardware transpose filters. Always on for
	// transpose_cuda, which is not trusted at all.
	ForceSwTranspose bool `hwprobe:"key"`
	// UseGopSize uses a fixed GOP (ChunkSize*FrameRate) instead of forced
	// keyframes, for encoders whose forced keyframes drift (notably NVENC).
	UseGopSize bool
	// Copy stream-copies the video (-c:v copy) instead of re-encoding it,
	// for copy-eligible sources.
	Copy bool
	// CodecName is the source video codec_name; HEVC copies are tagged hvc1,
	// since Safari rejects hev1 in MP4.
	CodecName string `hwprobe:"key"`
}

// HWProbeKey keeps only the `hwprobe:"key"` fields, so hardware
// probes (e.g. GPU tonemap) can share results across files and requests.
func HWProbeKey(s Spec) Spec {
	v := reflect.ValueOf(&s).Elem()
	for i := range v.NumField() {
		if v.Type().Field(i).Tag.Get("hwprobe") != "key" {
			v.Field(i).SetZero()
		}
	}
	return s
}

// Encoder resolves the video encoder: stream copy, then Jetson MMAPI,
// then VAAPI, then NVENC, then software x264. The only other stream-copy
// fast path (original h264 served as-is for progressive download) bypasses
// argument building entirely.
func Encoder(s Spec) string {
	switch {
	case s.Copy:
		return EncoderCopy
	case s.JetsonMMAPI:
		if s.SoftwareEncode {
			return EncoderX264
		}
		return EncoderJetson
	case s.VAAPI:
		return EncoderVAAPI
	case s.NVENC:
		return EncoderNVENC
	default:
		return EncoderX264
	}
}

// BuildArgs renders the shared ffmpeg prefix for one rendition: input,
// timestamp handling, filter graph, mapping and encoder quality. It returns
// one argv element per slice entry — flags are appended individually, never
// split out of blank-separated blobs, so paths with spaces can't reshape the
// command line.
//
// In order: quiet logging, hidden banner, input seek (-ss, only when StartAt > 0),
// hardware decode offload on a named "memories" device (explicit
// -init_hw_device/-filter_hw_device, required since ffmpeg 8), -noautorotate
// with -display_rotation 0 when transposing manually, persistent http
// connections with bounded reconnects, service auth
// headers for the http input, input with -copyts (post-seek timing
// still refers to source timestamps), the -vf graph as a staged pipeline:
// normalize into the encode domain (8-bit convert, plus hardware upload
// on HW backends),
// aspect-preserving downscale (hardware scaler per backend, software
// preserving depth ahead of CPU tonemap; scale_cuda needs passthrough=0),
// HDR tonemap when needed (GPU interop or CPU zscale/hable, always after
// the downscale so it runs on fewer pixels), then transpose for rotated
// sources (software transpose drops to CPU and re-uploads after),
// fixed mapping (first video re-encoded, optional first audio), and
// constant-quality rate control per encoder (crf / global_quality / cq).
// Jetson MMAPI uses the rendition bitrate for hardware encoding.
// Mono or stereo AAC audio is copied; anything else is normalized to stereo
// 48kHz AAC: passthrough channel counts (notably multichannel) yield
// segments that Chrome's MSE audio SourceBuffer rejects with
// bufferAppendingError.
// With Copy set, the offload, filter graph and rate control collapse to
// "-c:v copy".
func BuildArgs(s Spec) []string {
	args := []string{"-hide_banner", "-loglevel", "warning"}

	if s.StartAt > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.6f", s.StartAt))
	}

	cv := Encoder(s)

	var hwaccel string
	if s.JetsonMMAPI && !s.SoftwareDecode && !s.Copy {
		// A terminal device error after valid frames must fail the process.
		args = append(args, "-max_error_rate", "0", "-c:v", s.CodecName+"_nvmpi")
		// nvmpi defaults to eight-bit output. Request its documented
		// high-bit-depth HEVC/VP9 layout for both the probe and actual transcode.
		if (s.CodecName == "hevc" || s.CodecName == "vp9") && (s.BitDepth == 10 || s.BitDepth == 12) {
			args = append(args, "-output_format", downloadPin(s.BitDepth))
		}
	}
	switch cv {
	case EncoderVAAPI:
		hwaccel = "vaapi"
		dev := s.VAAPIDevice
		if dev == "" {
			dev = "/dev/dri/renderD128"
		}
		args = append(args,
			"-hwaccel", "vaapi",
			"-hwaccel_device", dev,
			"-init_hw_device", "vaapi=memories:"+dev,
		)
		if s.HDR && s.VAAPIOpenCL {
			args = append(args,
				"-init_hw_device", "opencl=memories_opencl@memories",
				"-filter_hw_device", "memories_opencl",
			)
		} else {
			args = append(args, "-filter_hw_device", "memories")
		}
	case EncoderNVENC:
		hwaccel = "cuda"
		args = append(args,
			"-hwaccel", "cuda",
			"-init_hw_device", "cuda=memories",
			"-filter_hw_device", "memories",
		)
	}

	// CPU tonemapping wants system frames.
	cpuTonemap := s.HDR && cv != EncoderCopy &&
		!(cv == EncoderVAAPI && s.VAAPIOpenCL) &&
		!(cv == EncoderNVENC && s.NVENCCUDA)

	// Keep decoded frames on the device, except for CPU tonemapping.
	if hwaccel != "" && !cpuTonemap {
		args = append(args, "-hwaccel_output_format", hwaccel)
	}

	if s.UseTranspose && cv != EncoderCopy {
		args = append(args, "-noautorotate", "-display_rotation", "0")
	}

	args = append(args, remoteInputArgs(s.Headers)...)

	args = append(args,
		"-i", s.Input,
		"-copyts",
	)

	if cv != EncoderCopy {
		b := NewFilterBuilder(s, cv)
		if cpuTonemap {
			b.isInHw = false
		}

		switch {
		case s.HDR && cv == EncoderVAAPI && s.VAAPIOpenCL:
			// Skip the 8-bit SDR prefix: it would destroy HDR detail.
			// Scale first in 10-bit so the GPU tonemap sees fewer pixels.
			b.scaleEncode("p010")
			b.tonemapOpenCL()
			b.bitDepth = 8
		case s.HDR && cv == EncoderNVENC && s.NVENCCUDA:
			b.scaleEncode("p010le")
			b.tonemapCUDA()
			b.bitDepth = 8
		case cpuTonemap:
			// CPU tonemap between decode and encode, on system frames.
			// https://github.com/pulsejet/memories/issues/1726
			b.scaleCpu()
			b.tonemapCpu()
			b.append("format=nv12")
			b.bitDepth = 8
		default:
			// SDR: normalize into the encode domain, then scale there.
			b.normalize()
			b.scaleEncode("nv12")
		}

		// Software transpose on the CPU, with download and re-upload
		// around rotation. Hardware transpose stays in domain and is
		// appended after the upload below.
		transpose, swTranspose := b.transposePlan()
		if len(transpose) > 0 && swTranspose {
			b.hwdownload()
			b.append(transpose...)
			transpose = nil
		}

		// Done with all CPU filters.
		b.hwupload()

		// Apply remaining hardware filters, if any.
		b.append(transpose...)

		args = append(args, "-vf", b.render())
	}

	args = append(args, "-map", "0:v:0", "-c:v", cv)

	switch cv {
	case EncoderCopy:
		if s.CodecName == "hevc" {
			args = append(args, "-tag:v", "hvc1")
		}
	case EncoderJetson:
		args = append(args, "-b:v", strconv.Itoa(max(128_000, s.BitRate)))
	case EncoderVAAPI:
		args = append(args, "-global_quality", fmt.Sprintf("%d", s.QF))
		if s.VAAPILowPower {
			args = append(args, "-low_power", "1")
		}
	case EncoderNVENC:
		args = append(args,
			"-preset", "p6",
			"-tune", "ll",
			"-rc", "vbr",
			"-rc-lookahead", "30",
			"-cq", fmt.Sprintf("%d", s.QF),
			"-forced-idr", "1",
		)
		if s.NVENCTemporalAQ {
			args = append(args, "-temporal-aq", "1")
		}
	case EncoderX264:
		args = append(args,
			"-preset", "faster",
			"-crf", fmt.Sprintf("%d", s.QF),
		)
	}

	if s.Audio.CodecName != "" {
		args = append(args, "-map", "0:a:0?")
		if s.Audio.CodecName == "aac" && s.Audio.Channels >= 1 && s.Audio.Channels <= 2 {
			args = append(args, "-c:a", "copy")
		} else {
			args = append(args,
				"-c:a", "aac",
				"-ac", "2",
				"-ar", "48000",
				"-b:a", "128k",
			)
		}
	}

	return args
}

// copyHLSTime is shorter than any GOP, so the muxer cuts at every keyframe.
// Longer times count from the first packet, so a seek restart would cut at
// different keyframes than the playlist lists.
const copyHLSTime = "0.001"

// SegmentArgs extends BuildArgs with the HLS muxer tail that chops one
// rendition into fMP4 segments plus an init segment:
//
//   - "-start_number" numbers the first segment. Callers pass the chunk id
//     decremented by one (starting a frame early keeps keyframes aligned), so
//     on-disk segment N is always "<quality>-NNNNNN.m4s".
//   - "-avoid_negative_ts disabled" preserves post-seek timestamps instead of
//     shifting them to zero, matching the "-copyts" input side.
//   - "movflags=+frag_discont" keeps tfdt absolute. Otherwise movenc rebases
//     every run to zero and moves the offset into the init's edit list, so a
//     seek restart's segments would not fit the init the player cached. With
//     it, every run writes a byte-identical init.
//   - No edit list: hls.js ignores it while MSE applies it, so B-frame delay
//     put them 1-2 frames apart and a one-frame tail segment never counted as
//     buffered, stalling playback. Negative cts offsets replace it.
//   - No timecode track: movenc cannot derive its rate inside the HLS muxer
//     and logs an error for every timecoded source (e.g. GoPro).
//   - The init path must be absolute: with the playlist on stdout, a relative
//     one resolves against the working directory.
//   - Segments cut on keyframes only; fMP4 passthrough needs each segment to
//     open on one. Keyframes are forced every ChunkSize seconds (fixed GOP
//     when UseGopSize is set). With -copyts, t is the source time, so the
//     grid survives seek restarts. Stream copy cannot create keyframes;
//     copyHLSTime makes the muxer cut at every source keyframe instead,
//     matching CopySegments.
//   - The playlist goes to stdout ("-"), where the segment watcher reads
//     finished segment names from it.
func SegmentArgs(s Spec, startID int, pattern, init string) []string {
	hlsTime := fmt.Sprintf("%d", s.ChunkSize)
	if s.Copy {
		hlsTime = copyHLSTime
	}

	args := BuildArgs(s)
	args = append(args,
		"-start_number", fmt.Sprintf("%d", startID),
		"-avoid_negative_ts", "disabled",
		"-f", "hls",
		"-hls_time", hlsTime,
		"-hls_segment_type", "fmp4",
		"-hls_fmp4_init_filename", init,
		"-hls_segment_options", "movflags=+frag_discont+negative_cts_offsets:use_editlist=0:write_tmcd=off",
		"-hls_segment_filename", pattern,
	)

	if !s.Copy {
		// HLS may otherwise duplicate VFR frames to match the probed r_frame_rate.
		args = append(args, "-fps_mode", "passthrough")

		// No B-frames: their delay shifts video two frames after the audio cut,
		// so the buffer ends short of the segment boundary and hls.js refetches
		// the same segment on every level switch.
		args = append(args, "-bf", "0")

		if s.UseGopSize && s.FrameRate > 0 {
			gop := fmt.Sprintf("%d", s.ChunkSize*s.FrameRate)
			args = append(args, "-g", gop, "-keyint_min", gop)
		} else {
			args = append(args, "-force_key_frames", fmt.Sprintf("expr:gte(t,n_forced*%d)", s.ChunkSize))
		}
	}

	return append(args, "-")
}

// MP4Args extends BuildArgs for progressive ("full video") downloads on
// stdout: empty moov up front plus keyframe fragments, so playback starts
// before the transcode finishes instead of waiting on a trailing moov atom.
func MP4Args(s Spec) []string {
	args := BuildArgs(s)
	output := "pipe:1"
	if s.JetsonMMAPI {
		// The SDK can write diagnostics to stdout.
		output = "pipe:3"
	}
	return append(args,
		"-movflags", "frag_keyframe+empty_moov+faststart",
		"-f", "mp4", output,
	)
}

// Segment is one stream-copy HLS segment: absolute start and duration.
type Segment struct {
	Start, Duration float64
}

// CopySegments makes one segment per keyframe, mirroring the muxer's
// copyHLSTime splitting. The first keyframe opens segment 0 wherever it lands,
// since the muxer never cuts there. Nil when no grid can be derived.
func CopySegments(keyframes []float64, duration time.Duration) []Segment {
	total := duration.Seconds()
	if len(keyframes) == 0 || total <= 0 {
		return nil
	}

	keys := slices.Sorted(slices.Values(keyframes))
	bounds := []float64{0}
	for _, k := range slices.Compact(keys)[1:] {
		if k > 0 && k < total {
			bounds = append(bounds, k)
		}
	}

	segs := make([]Segment, 0, len(bounds))
	for i, b := range bounds {
		end := total
		if i+1 < len(bounds) {
			end = bounds[i+1]
		}
		if end-b <= 0 {
			continue
		}
		segs = append(segs, Segment{Start: b, Duration: end - b})
	}
	if len(segs) == 0 {
		return nil
	}
	return segs
}

// SegmentPattern is the "-hls_segment_filename" template for one rendition:
// "<dir>/<quality>-%06d.m4s", expanded by the HLS muxer into zero-padded
// segment numbers honoring "-start_number".
func SegmentPattern(dir, quality string) string {
	return filepath.Join(dir, quality+"-%06d.m4s")
}

// SegmentPath resolves one concrete segment file; the inverse of
// ParseSegmentName for well-formed names.
func SegmentPath(dir, quality string, id int) string {
	return filepath.Join(dir, fmt.Sprintf("%s-%06d.m4s", quality, id))
}

// InitName is the init segment's public name for one rendition.
func InitName(quality string) string {
	return quality + "-init.m4s"
}

// InitPath is the on-disk init segment of one transcode run. Runs write
// separate files, so a restart never truncates an init being served.
func InitPath(dir, quality string, run int) string {
	return filepath.Join(dir, fmt.Sprintf("%s-init-%d.m4s", quality, run))
}

// ParseInitName extracts the rendition from an InitName.
func ParseInitName(name string) (quality string, ok bool) {
	quality, ok = strings.CutSuffix(name, "-init.m4s")
	return quality, ok && qualityRe.MatchString(quality)
}

// segmentNameRe is the single definition of a segment file name: rendition
// label, dash, decimal number, ".m4s". Labels never contain dashes, so the
// first dash always separates label from number.
var segmentNameRe = regexp.MustCompile(`^([A-Za-z0-9]+)-(\d+)\.m4s$`)

// qualityRe is a bare rendition label, as in segment names; it keeps
// ParseInitName from accepting paths or dashed names.
var qualityRe = regexp.MustCompile(`^[A-Za-z0-9]+$`)

// ParseSegmentName splits a segment name into label and number. It matches on
// the base name only, so temp directories containing dashes can't throw off
// the parse; anything else is an error.
func ParseSegmentName(name string) (quality string, id int, err error) {
	m := segmentNameRe.FindStringSubmatch(filepath.Base(name))
	if m == nil {
		return "", 0, fmt.Errorf("invalid segment name %q", name)
	}
	n, err := strconv.Atoi(m[2])
	if err != nil {
		return "", 0, fmt.Errorf("invalid segment name %q", name)
	}
	return m[1], n, nil
}

// ParseSegmentLine extracts a finished segment from one ffmpeg stdout line.
// The HLS muxer prints the growing playlist there, so a segment name only
// surfaces once its segment is finalized — that ordering is what makes the
// line a completion signal. Other log lines yield ok=false.
func ParseSegmentLine(line string) (quality string, id int, ok bool) {
	quality, id, err := ParseSegmentName(strings.TrimSpace(line))
	if err != nil {
		return "", 0, false
	}
	return quality, id, true
}

// RedactArgs replaces the -headers value with a placeholder, unless
// GO_VOD_DEBUG is set. Every logged ffmpeg command must go through it so
// the Nextcloud service token never lands in logs by default.
func RedactArgs(args []string) []string {
	if os.Getenv("GO_VOD_DEBUG") != "" {
		return args
	}
	out := slices.Clone(args)
	for i, a := range out {
		if a == "-headers" && i+1 < len(out) {
			out[i+1] = "<redacted>"
		}
	}
	return out
}

// QuoteForLog renders argv for log lines, quoting elements with
// shell-significant characters. Log output only, never feed it back to exec.
func QuoteForLog(args []string) string {
	const invalidChars = " =:\"\\\n\t"
	quoted := make([]string, len(args))
	for i, arg := range args {
		if strings.ContainsAny(arg, invalidChars) {
			quoted[i] = fmt.Sprintf("\"%s\"", arg)
		} else {
			quoted[i] = arg
		}
	}
	return strings.Join(quoted, " ")
}
