package core

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
			err := ffmpeg.ProbeJetsonFrame(attempt, mode.apply(spec))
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
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.jetsonMu.Lock()
	defer s.jetsonMu.Unlock()
	if s.jetsonPath != "" {
		_ = os.Remove(s.jetsonPath)
	}
	// An active HLS run (or a published init) still needs this pipeline.
	if s.coder == nil && s.initPath == "" {
		s.jetsonChoice = jetsonChoice{}
	}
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

// Stop a hardware run that passed the probe but stalls before publishing any
// media. A published init pins the pipeline for the rest of the HLS stream.
// The caller holds s.mutex.
func (s *Stream) watchJetsonStartup(coder *exec.Cmd, spec ffmpeg.Spec) *time.Timer {
	if !spec.JetsonMMAPI || spec.Copy || s.initPath != "" || (spec.SoftwareDecode && spec.SoftwareEncode) {
		return nil
	}
	s.firstOutputAt = time.Time{}
	wait := chunkWait
	var startup *time.Timer
	startup = time.AfterFunc(wait, func() {
		s.mutex.Lock()
		defer s.mutex.Unlock()
		if s.coder != coder || s.initPath != "" || s.exited {
			return
		}
		// The first fragment needs a second playlist entry or a clean exit.
		// Give that confirmation one interval from observed progress.
		if !s.firstOutputAt.IsZero() {
			if left := wait - time.Since(s.firstOutputAt); left > 0 {
				startup.Reset(left)
				return
			}
		}
		log.Printf("%s-%s: no first segment; stopping stalled Jetson path", s.m.id, s.quality)
		coder.Process.Kill()
	})
	return startup
}

func (s *Stream) serveJetsonMP4(w http.ResponseWriter, r *http.Request) error {
	spec, err := s.playbackSpec(0, false)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return err
	}
	args := ffmpeg.MP4Args(spec)

	// SDK components may write diagnostics to stdout. Only fd 3 is media.
	media, writer, err := os.Pipe()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return err
	}
	defer media.Close()
	coder := ffmpeg.Command(r.Context(), s.c.FFmpeg, args...)
	coder.ExtraFiles = []*os.File{writer}
	log.Printf("%s-%s: %s", s.m.id, s.quality, strings.Join(ffmpeg.RedactArgs(coder.Args), " "))
	coder.Stderr = os.Stderr
	err = coder.Start()
	writer.Close()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return err
	}

	committed := false
	buf := make([]byte, 64*1024)
	for {
		n, readErr := media.Read(buf)
		if n > 0 {
			if !committed {
				w.Header().Set("Content-Type", "video/mp4")
				committed = true
			}
			if _, err := w.Write(buf[:n]); err != nil {
				coder.Process.Kill()
				coder.Wait()
				return err
			}
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				err = readErr
				coder.Process.Kill()
			}
			break
		}
	}
	if waitErr := coder.Wait(); err == nil {
		err = waitErr
	}
	if r.Context().Err() != nil {
		return r.Context().Err()
	}
	if err == nil && !committed {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		s.invalidateJetsonChoice()
		log.Printf("%s-%s: progressive transcode failed: %v", s.m.id, s.quality, err)
		if committed {
			// A status code can no longer be sent. Abort the HTTP body so a
			// player can distinguish truncation from the end of a good MP4.
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(http.StatusInternalServerError)
		return err
	}

	return nil
}
