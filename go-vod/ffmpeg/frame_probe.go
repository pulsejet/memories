package ffmpeg

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"time"
)

var decodedFormat = regexp.MustCompile(`(?m)^\[graph [^\n]* input from stream [^\n]*\] [^\n]*\bpixfmt:([^ \n]+)`)

// ProbeFrame exercises the candidate decoder, filters and encoder on the source.
// Some hardware paths yield eight-bit frames even for higher-depth input. A
// successful exit alone does not establish that HDR detail survived decoding.
func ProbeFrame(ctx context.Context, s Spec) error {
	s.Audio = AudioInfo{}
	args := BuildArgs(s)
	checkDepth := s.JetsonMMAPI && !s.SoftwareDecode && s.BitDepth > 8
	if checkDepth {
		// The graph input sees decoded frames before FFmpeg can insert
		// automatic format conversions ahead of user-supplied filters.
		args[slices.Index(args, "-loglevel")+1] = "verbose"
	}
	args = append(args, "-nostdin", "-abort_on", "empty_output", "-frames:v", "1", "-an", "-f", "null", "-")
	cmd := Command(ctx, s.Bin, args...)
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if !s.JetsonMMAPI {
			return fmt.Errorf("%w: %s", err, out)
		}
		return err
	}
	if checkDepth {
		matches := decodedFormat.FindAllStringSubmatch(string(out), -1)
		if len(matches) == 0 {
			return fmt.Errorf("decoder did not report the decoded pixel format")
		}
		for _, m := range matches {
			if probeBitDepth(m[1]) < s.BitDepth {
				return fmt.Errorf("decoder produced %s for %d-bit input", m[1], s.BitDepth)
			}
		}
	}
	return nil
}
