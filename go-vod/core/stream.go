package core

import (
	"bufio"
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pulsejet/memories/go-vod/config"
	"github.com/pulsejet/memories/go-vod/ffmpeg"
)

// CODEC_H264 matches ffprobe's codec_name for H.264 streams.
const CODEC_H264 = "h264"

// copySeekEpsilon nudges copy seeks past timestamp rounding, so -ss lands
// on the grid keyframe instead of the one before it.
const copySeekEpsilon = 0.001

// chunkWait caps per-request chunk waits; the transcode continues.
var chunkWait = 10 * time.Second

type Stream struct {
	c       *config.Config
	m       *Manager
	quality string
	order   int
	height  int
	width   int
	bitrate int

	goal int

	// mutex guards supervision state only: chunks map, goal, coder,
	// inactive. Serving a file and waiting for completion never hold it.
	mutex  sync.Mutex
	chunks map[int]*Chunk

	// coder is the current transcode. It stays set after exiting, which
	// keeps the Manager alive until the stream idles out; exited marks that.
	coder  *exec.Cmd
	exited bool
	// closed is set by Stop; a stopped stream never starts another coder.
	closed bool

	// run numbers transcode runs; each writes its own init file.
	run int
	// initPath is the first init a run finished; runs write identical inits.
	initPath string
	// initChunk signals the current run's init, like a segment chunk.
	initChunk *Chunk

	jetsonMu      sync.Mutex
	jetsonChoice  jetsonChoice
	jetsonPath    string
	jetsonSkip    int
	firstOutputAt time.Time // protected by mutex; cleared for each run

	tonemapOnce sync.Once
	vaapiOpenCL bool
	nvencCUDA   bool

	inactive int
	stop     chan bool
}

func (s *Stream) init() {
	s.chunks = make(map[int]*Chunk)
	s.stop = make(chan bool, 1)
}

func (s *Stream) Run() {
	// run every 5s
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()

	for {
		select {
		case <-t.C:
			s.mutex.Lock()
			// Prune chunks
			for id := range s.chunks {
				if id < s.goal-s.c.GoalBufferMax {
					s.pruneChunk(id)
				}
			}

			s.inactive++

			// Nothing done for StreamIdleTime
			if s.inactive >= idleTicks(s.c.StreamIdleTime) && s.coder != nil {
				s.clear()
			}
			s.mutex.Unlock()

		case <-s.stop:
			return
		}
	}
}

func (s *Stream) clear() {
	log.Printf("%s-%s: stopping stream", s.m.id, s.quality)

	for _, chunk := range s.chunks {
		os.Remove(s.getSegmentPath(chunk.id))
	}

	s.chunks = make(map[int]*Chunk)
	s.goal = 0

	// Wake init waiters of the killed run; the init files stay.
	if s.initChunk != nil {
		s.initChunk.signal(false)
	}

	// supervise is the only waiter; it reaps the killed process.
	if s.coder != nil {
		s.coder.Process.Kill()
		s.coder = nil
	}
}

// Stop kills the transcode right away, so it can't outlive the Manager.
func (s *Stream) Stop() {
	s.mutex.Lock()
	s.closed = true
	s.clear()
	s.mutex.Unlock()

	select {
	case s.stop <- true:
	default:
	}
}

func (s *Stream) ServeChunk(w http.ResponseWriter, id int) error {
	s.mutex.Lock()
	s.inactive = 0
	s.checkGoal(id)

	chunk, ok := s.chunks[id]
	if !ok {
		// Restart unless a live transcode is close: a nearby chunk exists
		restart := true
		for i := id - 1; s.coder != nil && !s.exited && i >= id-s.c.LookBehind && i >= 0; i-- {
			if _, ok := s.chunks[i]; ok {
				restart = false
				break
			}
		}
		if restart {
			s.mutex.Unlock()
			s.restartAtChunk(w, id)
			return nil
		}
		chunk = s.createChunk(id)
	}
	s.mutex.Unlock()

	s.waitForChunk(w, chunk)
	return nil
}

// ServeInit serves the init segment, starting a run when none can write it.
// Runs write identical inits, so a waiter follows restarts instead of failing.
func (s *Stream) ServeInit(w http.ResponseWriter) {
	deadline := time.After(chunkWait)
	for {
		s.mutex.Lock()
		s.inactive = 0
		if s.initPath == "" && (s.coder == nil || s.exited) {
			if s.closed {
				s.mutex.Unlock()
				w.WriteHeader(http.StatusConflict)
				return
			}
			// Register chunk 0 like restartAtChunk, so its request
			// waits on this run instead of restarting it.
			s.clear()
			s.createChunk(0)
			s.goal = s.c.GoalBufferMax
			s.transcode(0)
		}
		path, init := s.initPath, s.initChunk
		s.mutex.Unlock()

		if path != "" {
			s.serveFile(w, path)
			return
		}

		select {
		case <-init.doneCh:
		case <-deadline:
			w.WriteHeader(http.StatusRequestTimeout)
			return
		}

		// Our run died without writing an init and nothing replaced it.
		s.mutex.Lock()
		failed := s.initPath == "" && s.initChunk == init
		s.mutex.Unlock()
		if failed {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	}
}

func (s *Stream) ServeFullVideo(w http.ResponseWriter, r *http.Request) error {
	if (s.quality == QUALITY_MAX || s.quality == QUALITY_DIRECT) &&
		IsCodecPlayable(s.m.probe.CodecName, s.m.playableCodecs) {
		// Already on disk, serve temp file directly.
		if s.m.usesTemp {
			log.Printf("%s-%s: serving temp file directly", s.m.id, s.quality)
			w.Header().Set("Content-Type", "video/mp4")
			http.ServeFile(w, r, s.m.ffmpegInput())
			return nil
		}

		// Full quality in a playable codec - signal PHP to download directly.
		log.Printf("%s-%s: playable, signalling direct stream", s.m.id, s.quality)
		w.Header().Set(StreamOriginalHeader, "1")
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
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

func (s *Stream) createChunk(id int) *Chunk {
	if c, ok := s.chunks[id]; ok {
		return c
	} else {
		s.chunks[id] = NewChunk(id)
		return s.chunks[id]
	}
}

func (s *Stream) pruneChunk(id int) {
	delete(s.chunks, id)

	// Remove file
	filename := s.getSegmentPath(id)
	os.Remove(filename)
}

func (s *Stream) returnChunk(w http.ResponseWriter, id int) {
	s.serveFile(w, s.getSegmentPath(id))
}

func (s *Stream) serveFile(w http.ResponseWriter, filename string) {
	f, err := os.Open(filename)
	if err != nil {
		log.Println(err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "video/mp4")
	io.Copy(w, f)
}

func (s *Stream) waitForChunk(w http.ResponseWriter, chunk *Chunk) {
	s.mutex.Lock()
	done := chunk.done
	doneCh := chunk.doneCh
	coder := s.coder
	s.mutex.Unlock()

	if done {
		s.returnChunk(w, chunk.id)
		return
	}

	select {
	case <-doneCh:
	case <-time.After(chunkWait):
	}

	// Re-fetch: a restart may have replaced the chunk object meanwhile.
	// A completed replacement is served instead of failing the request.
	s.mutex.Lock()
	current, ok := s.chunks[chunk.id]
	finished := ok && current.done
	restarted := coder != s.coder && s.coder != nil
	s.mutex.Unlock()

	if finished {
		s.returnChunk(w, chunk.id)
		return
	}

	// Check if coder was replaced, not merely exited or cleared
	if restarted {
		w.WriteHeader(http.StatusConflict)
		return
	}

	// Return timeout error
	w.WriteHeader(http.StatusRequestTimeout)
}

func (s *Stream) restartAtChunk(w http.ResponseWriter, id int) {
	s.mutex.Lock()

	// A request raced Manager teardown; the retry reaches a new Manager.
	if s.closed {
		s.mutex.Unlock()
		w.WriteHeader(http.StatusConflict)
		return
	}

	// Stop current transcoder
	s.clear()

	chunk := s.createChunk(id) // create first chunk

	// Start the transcoder
	s.goal = id + s.c.GoalBufferMax
	s.transcode(id)
	s.mutex.Unlock()

	s.waitForChunk(w, chunk) // this is also a request
}

func (s *Stream) spec(startAt float64, isHls bool) ffmpeg.Spec {
	// Stream copy needs the keyframe grid for HLS segmentation. Without it
	// direct falls back to re-encoding (like max); progressive MP4 copies
	// fine without keyframes, so it always copies.
	_, grid := s.m.CopySegments()
	return ffmpeg.Spec{
		Bin:     s.c.FFmpeg,
		Input:   s.m.ffmpegInput(),
		Headers: s.m.inputHeaders(),
		StartAt: startAt,
		HLS:     isHls,

		Quality:   s.quality,
		Width:     s.width,
		Height:    s.height,
		QF:        s.m.tc.QF,
		FrameRate: s.m.probe.FrameRate,
		Rotation:  s.m.probe.Rotation,
		HDR:       s.m.probe.HDR,
		BitDepth:  s.m.probe.BitDepth,
		Audio:     s.m.probe.Audio,
		ChunkSize: s.m.tc.ChunkSize,
		Copy:      s.quality == QUALITY_DIRECT && (!isHls || grid),
		CodecName: s.m.probe.CodecName,
		BitRate:   s.bitrate,

		JetsonMMAPI: s.c.JetsonMMAPI,

		VAAPI:           s.m.tc.VAAPI,
		VAAPILowPower:   s.m.tc.VAAPILowPower,
		VAAPIDevice:     s.m.tc.VAAPIDevice,
		NVENC:           s.m.tc.NVENC,
		NVENCTemporalAQ: s.m.tc.NVENCTemporalAQ,
		NVENCScale:      s.m.tc.NVENCScale,

		UseTranspose:     s.m.tc.UseTranspose,
		ForceSwTranspose: s.m.tc.ForceSwTranspose,
		UseGopSize:       s.m.tc.UseGopSize,
	}
}

func (s *Stream) transcode(startId int) {
	var startNumber int
	var startAt float64

	if segs, ok := s.m.CopySegments(); ok && s.quality == QUALITY_DIRECT {
		if startId >= len(segs) {
			startId = len(segs) - 1
		}
		startNumber = max(startId-1, 0)
		startAt = 0
		if startNumber > 0 {
			startAt = segs[startNumber].Start + copySeekEpsilon
		}
	} else if startId > 0 {
		// Start one frame before.
		// This ensures that the keyframes are aligned.
		startNumber = startId - 1
		startAt = float64(startNumber * s.m.tc.ChunkSize)
	}

	s.run++
	initPath := ffmpeg.InitPath(s.m.tempDir, s.quality, s.run)
	s.initChunk = NewChunk(-1)

	spec, err := s.playbackSpec(startAt, true)
	if err != nil {
		log.Printf("%s-%s: %v", s.m.id, s.quality, err)
		s.failChunks()
		return
	}
	args := ffmpeg.SegmentArgs(spec, startNumber, s.getSegmentPath(-1), initPath)
	coder := ffmpeg.Command(context.Background(), s.c.FFmpeg, args...)

	// Log command, quoting the args as needed
	log.Printf("%s-%s: %s", s.m.id, s.quality, ffmpeg.QuoteForLog(ffmpeg.RedactArgs(coder.Args)))

	cmdStdOut, cmdStdErr, err := startCoder(coder)
	if err != nil {
		log.Printf("%s-%s: ffmpeg failed to start: %v", s.m.id, s.quality, err)
		s.failChunks()
		return
	}
	s.coder = coder
	s.firstOutputAt = time.Time{}
	s.exited = false

	// A successful frame probe can still be followed by a stalled encoder.
	// Only switch before publishing the first init; subsequent HLS runs must
	// produce media compatible with the init the player already received.
	var startup *time.Timer
	if spec.JetsonMMAPI && !spec.Copy && s.initPath == "" && !(spec.SoftwareDecode && spec.SoftwareEncode) {
		startup = time.AfterFunc(chunkWait, func() {
			s.mutex.Lock()
			defer s.mutex.Unlock()
			if s.coder == coder && s.initPath == "" && !s.exited {
				// Holding the first fragment needs a second playlist entry or EOF.
				// Give that confirmation one interval from observed progress.
				if !s.firstOutputAt.IsZero() {
					if left := chunkWait - time.Since(s.firstOutputAt); left > 0 {
						startup.Reset(left)
						return
					}
				}
				log.Printf("%s-%s: no first segment; stopping stalled Jetson path", s.m.id, s.quality)
				coder.Process.Kill()
			}
		})
	}
	go s.supervise(coder, initPath, cmdStdOut, cmdStdErr, startId, spec, startup)
}

// startCoder starts the command with stdout and stderr piped.
func startCoder(cmd *exec.Cmd) (stdout, stderr io.ReadCloser, err error) {
	if stdout, err = cmd.StdoutPipe(); err != nil {
		return nil, nil, err
	}
	if stderr, err = cmd.StderrPipe(); err != nil {
		return nil, nil, err
	}
	return stdout, stderr, cmd.Start()
}

// failChunks wakes and drops unfinished chunks, so waiters fail fast and
// retries restart the transcode instead of waiting on a dead one.
// Caller must hold s.mutex.
func (s *Stream) failChunks() {
	if s.initChunk != nil {
		s.initChunk.signal(false)
	}
	for id, chunk := range s.chunks {
		if !chunk.done {
			chunk.signal(false)
			delete(s.chunks, id)
		}
	}
}

func (s *Stream) checkGoal(id int) {
	goal := id + s.c.GoalBufferMin
	if goal > s.goal {
		s.goal = id + s.c.GoalBufferMax

		// resume encoding
		if s.coder != nil && !s.exited {
			log.Printf("%s-%s: resuming transcoding", s.m.id, s.quality)
			s.coder.Process.Signal(syscall.SIGCONT)
		}
	}
}

func (s *Stream) getSegmentPath(id int) string {
	if id == -1 {
		return ffmpeg.SegmentPattern(s.m.tempDir, s.quality)
	}
	return ffmpeg.SegmentPath(s.m.tempDir, s.quality, id)
}

// Separate goroutine
func (s *Stream) monitorTranscodeOutput(coder *exec.Cmd, initPath string, cmdStdOut io.ReadCloser, holdTail bool) (pending int, published bool) {
	defer cmdStdOut.Close()
	stdoutReader := bufio.NewReader(cmdStdOut)
	seen := make(map[int]bool)
	pending = -1

	for {
		s.mutex.Lock()
		current := s.coder
		s.mutex.Unlock()
		if current != coder {
			break
		}

		line, err := stdoutReader.ReadBytes('\n')
		if err == io.EOF {
			if len(line) == 0 {
				break
			}
		} else if err != nil {
			log.Println(err)
			break
		} else {
			line = line[:(len(line) - 1)]
		}

		l := string(line)

		// Skip repeats: the muxer reprints the whole playlist per segment.
		if segQuality, id, ok := ffmpeg.ParseSegmentLine(l); ok && segQuality == s.quality {
			if seen[id] {
				continue
			}
			seen[id] = true

			// Debug
			log.Printf("%s-%s: recv %s", s.m.id, s.quality, l)

			s.mutex.Lock()
			// The coder has changed; do nothing
			if s.coder == coder {
				// FFmpeg may flush and list a shortened final fragment even when
				// decoding failed. A following segment confirms the previous one;
				// process success confirms the tail at EOF.
				if holdTail {
					// Track the unconfirmed file so a seek can clean it up.
					s.createChunk(id)
					id, pending = pending, id
				}
				if id < 0 {
					s.firstOutputAt = time.Now()
					s.mutex.Unlock()
					continue
				}
				s.publishSegment(id, initPath, !published)
				published = true

				// Check goal satisfied
				if id >= s.goal {
					log.Printf("%s-%s: goal satisfied: %d", s.m.id, s.quality, s.goal)
					s.coder.Process.Signal(syscall.SIGSTOP)
				}
			}
			s.mutex.Unlock()
		}
	}
	return pending, published
}

// Caller holds s.mutex and has checked that the run is still current.
func (s *Stream) publishSegment(id int, initPath string, first bool) {
	if first {
		if s.initPath == "" {
			s.initPath = initPath
		} else {
			os.Remove(initPath)
		}
		s.initChunk.signal(true)
	}
	s.createChunk(id).signal(true)
}

func (s *Stream) monitorStderr(cmdStdErr io.ReadCloser) {
	stderrReader := bufio.NewReader(cmdStdErr)

	for {
		line, err := stderrReader.ReadBytes('\n')
		if err == io.EOF {
			if len(line) == 0 {
				break
			}
		} else if err != nil {
			log.Println(err)
			break
		} else {
			line = line[:(len(line) - 1)]
		}
		log.Println("ffmpeg-error:", string(line))
	}
}

// supervise reads the coder's output to EOF before reaping it, since Wait
// closes the pipes and would drop the final segment lines.
func (s *Stream) supervise(coder *exec.Cmd, initPath string, stdout, stderr io.ReadCloser, startID int, spec ffmpeg.Spec, startup *time.Timer) {
	stderrDone := make(chan struct{})
	go func() {
		s.monitorStderr(stderr)
		close(stderrDone)
	}()
	pending, published := s.monitorTranscodeOutput(coder, initPath, stdout, spec.JetsonMMAPI && !spec.Copy)
	<-stderrDone
	err := coder.Wait()
	if startup != nil {
		startup.Stop()
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	// Our own kills clear or replace s.coder first; nothing to do then.
	if s.coder != coder {
		if s.initPath != initPath {
			_ = os.Remove(initPath)
		}
		return
	}
	if err == nil && pending >= 0 {
		s.publishSegment(pending, initPath, !published)
	}
	if err != nil {
		if s.initPath != initPath {
			_ = os.Remove(initPath)
		}
		if pending >= 0 {
			os.Remove(s.getSegmentPath(pending))
		}
		log.Printf("%s-%s: ffmpeg exited: %v", s.m.id, s.quality, err)
	}

	if spec.JetsonMMAPI && !spec.Copy && s.initPath == "" && s.advanceJetson(spec) {
		// The previous child has been reaped; wake init waiters to follow
		// the replacement, and keep the pending chunk channels across runs.
		s.initChunk.signal(false)
		s.coder = nil
		s.transcode(startID)
		return
	}

	// Chunks still pending will never be produced, even on a clean exit
	// (e.g. past EOF). Wake them, and let the next request restart.
	s.exited = true
	s.failChunks()
}
