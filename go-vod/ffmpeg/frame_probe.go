package ffmpeg

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

var decodedFormat = regexp.MustCompile(`\bfmt:([^ ]+)`)

// ProbeFrame exercises the candidate decoder, filters and encoder on the source.
// Some hardware paths yield eight-bit frames even for higher-depth input. A
// successful exit alone does not establish that HDR detail survived decoding.
func ProbeFrame(ctx context.Context, s Spec) error {
	s.Audio = AudioInfo{}
	args := BuildArgs(s)
	checkDepth := s.JetsonMMAPI && !s.SoftwareDecode && s.BitDepth > 8
	if checkDepth {
		args[slices.Index(args, "-loglevel")+1] = "info"
		i := slices.Index(args, "-vf")
		args[i+1] = "showinfo=checksum=0," + args[i+1]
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
		for _, line := range strings.Split(string(out), "\n") {
			if !strings.Contains(line, "Parsed_showinfo_") {
				continue
			}
			if m := decodedFormat.FindStringSubmatch(line); m != nil && probeBitDepth(m[1]) >= s.BitDepth {
				return nil
			}
		}
		return fmt.Errorf("decoder did not preserve %d-bit input", s.BitDepth)
	}
	return nil
}
