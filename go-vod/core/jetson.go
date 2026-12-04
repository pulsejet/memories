package core

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/pulsejet/memories/go-vod/ffmpeg"
	"golang.org/x/sync/singleflight"
)

// Order matters: keep hardware encoding when only the input decoder fails.
type jetsonMode struct {
	DecodeSW bool
	EncodeSW bool
}

var jetsonModes = [...]jetsonMode{{}, {DecodeSW: true}, {EncodeSW: true}, {DecodeSW: true, EncodeSW: true}}

func (m jetsonMode) apply(s ffmpeg.Spec) ffmpeg.Spec {
	s.SoftwareDecode, s.SoftwareEncode = m.DecodeSW, m.EncodeSW
	return s
}

type jetsonChoice struct {
	Mode  jetsonMode
	Until time.Time
}

var jetsonProbes singleflight.Group

func (s *Stream) playbackSpec(start float64, hls bool) (ffmpeg.Spec, error) {
	spec := s.transcodeSpec(start, hls)
	if !spec.JetsonMMAPI || spec.Copy {
		return spec, nil
	}
	s.jetsonMu.Lock()
	defer s.jetsonMu.Unlock()
	if !s.jetsonChoice.Until.IsZero() {
		return s.jetsonChoice.Mode.apply(spec), nil
	}

	path := s.jetsonCachePath(spec)
	choose := func() (any, error) {
		var found jetsonChoice
		if path != "" && s.jetsonSkip == 0 {
			data, err := os.ReadFile(path)
			if err == nil && json.Unmarshal(data, &found) == nil && time.Now().Before(found.Until) {
				return found, nil
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		var failures []error
		for i := s.jetsonSkip; i < len(jetsonModes); i++ {
			mode := jetsonModes[i]
			// Reserve a share of the remaining budget for every untried path.
			end, _ := ctx.Deadline()
			attempt, stop := context.WithTimeout(ctx, time.Until(end)/time.Duration(len(jetsonModes)-i))
			err := ffmpeg.ProbeFrame(attempt, mode.apply(spec))
			stop()
			if err != nil {
				failures = append(failures, fmt.Errorf("software decode=%t encode=%t: %w", mode.DecodeSW, mode.EncodeSW, err))
				continue
			}
			ttl := 24 * time.Hour
			// Retry a lower-priority path sooner, since contention can be temporary.
			if i != 0 {
				ttl = 10 * time.Minute
			}
			found = jetsonChoice{mode, time.Now().Add(ttl)}
			log.Printf("%s-%s: Jetson frame probe selected software decode=%t encode=%t", s.m.id, s.quality, mode.DecodeSW, mode.EncodeSW)
			if path != "" {
				if err := storeJetsonChoice(path, found); err != nil {
					log.Printf("cache Jetson probe: %v", err)
				}
			}
			return found, nil
		}
		return nil, fmt.Errorf("no working Jetson transcode path: %w", errors.Join(failures...))
	}
	var choice any
	var err error
	if path == "" || s.jetsonSkip != 0 {
		choice, err = choose()
	} else {
		choice, err, _ = jetsonProbes.Do(path, choose)
	}
	if err != nil {
		return spec, err
	}
	s.jetsonPath = path
	s.jetsonChoice = choice.(jetsonChoice)
	return s.jetsonChoice.Mode.apply(spec), nil
}

// Cache across requests and restarts for the same source revision, host,
// FFmpeg executable and video settings. URLs and credentials never enter the key.
func (s *Stream) jetsonCachePath(spec ffmpeg.Spec) string {
	dir := FileCacheDir(s.c.CacheDir(), s.m.fileid)
	if dir == "" || s.m.etag == "" {
		return ""
	}
	spec.Input, spec.Headers, spec.StartAt, spec.HLS, spec.Audio = "", "", 0, false, ffmpeg.AudioInfo{}
	host, _ := os.Hostname()
	info, err := os.Stat(spec.Bin)
	if err != nil {
		return ""
	}
	key, _ := json.Marshal([]any{1, s.m.etag, host, info.Size(), info.ModTime(), spec})
	return filepath.Join(dir, fmt.Sprintf("jetson-%x.json", sha256.Sum256(key)))
}
func storeJetsonChoice(path string, choice jetsonChoice) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.Marshal(choice)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

func (s *Stream) invalidateJetsonChoice() {
	if !s.c.JetsonMMAPI {
		return
	}
	s.jetsonMu.Lock()
	defer s.jetsonMu.Unlock()
	if s.jetsonPath != "" {
		_ = os.Remove(s.jetsonPath)
	}
	s.jetsonChoice = jetsonChoice{}
}

// advanceJetson skips a combination that passed the probe but failed to
// produce media. It is only called before publishing any HLS output.
func (s *Stream) advanceJetson(failed ffmpeg.Spec) bool {
	s.jetsonMu.Lock()
	defer s.jetsonMu.Unlock()
	for i, mode := range jetsonModes {
		if mode.DecodeSW == failed.SoftwareDecode && mode.EncodeSW == failed.SoftwareEncode {
			if s.jetsonPath != "" {
				_ = os.Remove(s.jetsonPath)
			}
			s.jetsonChoice = jetsonChoice{}
			if i+1 < len(jetsonModes) {
				s.jetsonSkip = i + 1
				return true
			}
			s.jetsonSkip = 0
			return false
		}
	}
	return false
}
