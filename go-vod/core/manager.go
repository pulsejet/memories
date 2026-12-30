package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pulsejet/memories/go-vod/config"
	"github.com/pulsejet/memories/go-vod/ffmpeg"
	"golang.org/x/sync/singleflight"
)

const (
	QUALITY_MAX    = "max"
	QUALITY_DIRECT = "direct"
)

// ErrCopyPending means the keyframe probe is still running; answer 409
// so the client fails over and retries later once the grid is warm.
var ErrCopyPending = errors.New("keyframe probe pending")

// isValidStreamRe matches 8-128 hex chars, safe for use in a temp dir name.
var isValidStreamRe = regexp.MustCompile(`^[0-9a-fA-F]{8,128}$`)

// IsValidStreamID reports whether id is safe for use in a temp dir name.
func IsValidStreamID(id string) bool {
	return isValidStreamRe.MatchString(id)
}

type Manager struct {
	// c is the shared server config.
	c *config.Config
	// tc is the per-request transcode config.
	tc config.TCfg

	// url is the Nextcloud file endpoint streamed with Range requests.
	// With usesTemp it is fetched once to input before probing.
	url string
	// input is the actual ffmpeg/ffprobe input
	input string
	// usesTemp marks inputs served from a temp file download.
	usesTemp bool
	// serviceToken is the short-lived provisioned token sent back upstream.
	// Kept stable for an hour so PHP can reuse open files, then replaced
	// by the next request's token.
	tokenMu      sync.RWMutex
	serviceToken string
	tokenAt      time.Time
	// fileid keys the on-disk cache; etag validates it.
	fileid int64
	etag   string
	// tempDir is the per-file segment scratch dir.
	tempDir string
	// id is the registry key and log prefix.
	id string
	// generation is the registry epoch; stale generations are dropped.
	generation uint64
	// Protected by Registry.mu; grants disappear with this manager.
	playbackGrants map[[32]byte]time.Time
	// idle reports expiry to the registry.
	idle chan IdleEvent
	// inactive counts ticks since any transcode (-1 once destroyed).
	inactive atomic.Int32

	// probe holds the source properties, immutable after creation.
	probe *ProbeVideoData

	// playableCodecs lists browser-playable codecs; immutable after creation.
	playableCodecs []string

	// closeBridgeFile releases the file in bridge workers on Destroy.
	closeBridgeFile func()

	// copyEligible is set from the base probe (playable fMP4 codec)
	// and is immutable after creation. It only says keyframes are worth trying.
	copyEligible bool

	// copyMu guards srcSegments and copyProbed with brief critical
	// sections only. It is never held across the minutes-long ffprobe,
	// or every transcode start would wedge behind direct.m3u8.
	copyMu sync.Mutex
	// srcSegments is the copy grid for direct; empty until EnsureCopySegments.
	srcSegments []ffmpeg.Segment
	// copyProbed marks a finished keyframe attempt, so failures fail fast
	// instead of re-running a minutes-long ffprobe on every request.
	copyProbed bool
	// copySF dedupes concurrent keyframe probes so they share one ffprobe.
	copySF singleflight.Group

	// streams are the renditions by quality ("480p", "direct" / "max").
	streams map[string]*Stream
}

type ProbeVideoData struct {
	Width     int
	Height    int
	Duration  time.Duration
	FrameRate int
	CodecName string
	BitRate   int
	Rotation  int
	HDR       bool
	BitDepth  int
	Audio     ffmpeg.AudioInfo
}

type Rendition struct {
	Quality string
	Width   int
	Height  int
	Bitrate int
	Order   int
}

// NewManagerArgs bundles NewManager construction args.
type NewManagerArgs struct {
	ManagerParams
	C          *config.Config
	Generation uint64
	Idle       chan IdleEvent
}

func NewManager(a NewManagerArgs) (*Manager, error) {
	m := &Manager{
		c:               a.C,
		tc:              a.TConfig,
		url:             a.URL,
		input:           a.URL,
		usesTemp:        a.UsesTemp,
		serviceToken:    a.ServiceToken,
		tokenAt:         time.Now(),
		id:              a.StreamID,
		fileid:          a.FileID,
		etag:            a.Etag,
		generation:      a.Generation,
		idle:            a.Idle,
		playableCodecs:  a.PlayableCodecs,
		closeBridgeFile: a.CloseBridgeFile,
	}
	m.streams = make(map[string]*Stream)

	// Unique per Manager: a replaced Manager's Destroy must not delete
	// the temp dir of the Manager replacing it.
	m.tempDir = filepath.Join(m.c.TempDir, fmt.Sprintf("%s-%d", m.id, m.generation))
	os.RemoveAll(m.tempDir)
	os.MkdirAll(m.tempDir, 0755)

	// Temp-file inputs need full file downloaded.
	if m.usesTemp {
		if err := m.downloadTemp(); err != nil {
			os.RemoveAll(m.tempDir)
			return nil, err
		}
	}

	if err := m.ffprobe(); err != nil {
		os.RemoveAll(m.tempDir)
		return nil, err
	}

	// Possible streams
	m.streams["480p"] = &Stream{c: m.c, m: m, quality: "480p", height: 480, width: 854, bitrate: 400}
	m.streams["720p"] = &Stream{c: m.c, m: m, quality: "720p", height: 720, width: 1280, bitrate: 700}
	m.streams["1080p"] = &Stream{c: m.c, m: m, quality: "1080p", height: 1080, width: 1920, bitrate: 1000}
	m.streams["1440p"] = &Stream{c: m.c, m: m, quality: "1440p", height: 1440, width: 2560, bitrate: 1400}
	m.streams["2160p"] = &Stream{c: m.c, m: m, quality: "2160p", height: 2160, width: 3840, bitrate: 3000}

	// height is our primary dimension for scaling
	// using the probed size, we adjust the width of the stream
	// the smaller dimemension of the output should match the height here
	smDim, lgDim := m.probe.Height, m.probe.Width
	if m.probe.Height > m.probe.Width {
		smDim, lgDim = lgDim, smDim
	}

	// Get the reference bitrate. This is half the current bitrate
	// if the video is H.264, otherwise use the current bitrate.
	refBitrate := int(float64(m.probe.BitRate) / 2.0)
	if m.probe.CodecName != CODEC_H264 {
		refBitrate *= 2
	}

	// If bitrate could not be read, use 10Mbps
	if refBitrate == 0 {
		refBitrate = 10000000
	}

	// Get the multiplier for the reference bitrate.
	// For this get the nearest stream size to the original.
	origPixels := float64(m.probe.Height * m.probe.Width)
	nearestPixels := float64(0)
	nearestStream := ""
	for key, stream := range m.streams {
		streamPixels := float64(stream.height * stream.width)
		if nearestPixels == 0 || math.Abs(origPixels-streamPixels) < math.Abs(origPixels-nearestPixels) {
			nearestPixels = streamPixels
			nearestStream = key
		}
	}

	// Get the bitrate multiplier. This is the ratio of the reference
	// bitrate to the nearest stream bitrate, so we can scale all streams.
	bitrateMultiplier := 1.0
	if nearestStream != "" {
		bitrateMultiplier = float64(refBitrate) / float64(m.streams[nearestStream].bitrate)
	}

	// Only keep streams that are smaller than the video
	for k, stream := range m.streams {
		stream.order = 0

		// scale bitrate using the multiplier
		stream.bitrate = int(math.Ceil(float64(stream.bitrate) * bitrateMultiplier))

		// now store the width of the stream as the larger dimension
		stream.width = int(math.Ceil(float64(lgDim) * float64(stream.height) / float64(smDim)))

		// remove invalid streams
		// Odd dimensions are fine: the scaler rounds to even (force_divisible_by).
		if (stream.height > smDim || stream.width > lgDim) || // no upscaling; we're not AI
			(float64(stream.bitrate) > float64(m.probe.BitRate)*0.8) { // no more than 80% of original bitrate

			// remove stream
			delete(m.streams, k)
			continue
		}
	}

	// Original: stream copy as direct when eligible. Keyframes are not
	// extracted here; direct.m3u8 triggers EnsureCopySegments on demand,
	// so index.m3u8 and 480p etc stay fast.
	if m.IsCopyEligible() {
		m.streams[QUALITY_DIRECT] = &Stream{
			c: m.c, m: m,
			quality: QUALITY_DIRECT,
			height:  m.probe.Height,
			width:   m.probe.Width,
			bitrate: m.probe.BitRate,
			order:   1,
		}
	} else {
		m.streams[QUALITY_MAX] = &Stream{
			c: m.c, m: m,
			quality: QUALITY_MAX,
			height:  m.probe.Height,
			width:   m.probe.Width,
			bitrate: refBitrate,
			order:   1,
		}
	}

	// Start all streams
	for _, stream := range m.streams {
		stream.init()
		go stream.Run()
	}

	log.Printf("%s: new manager for file %d", m.id, m.fileid)

	// Check for inactivity
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			<-t.C

			if m.inactive.Load() == -1 {
				t.Stop()
				return
			}

			m.inactive.Add(1)

			// Check if any stream is active
			for _, stream := range m.streams {
				stream.mutex.Lock()
				active := stream.coder != nil
				stream.mutex.Unlock()
				if active {
					m.inactive.Store(0)
					break
				}
			}

			// Nothing done for ManagerIdleTime
			if m.inactive.Load() >= int32(idleTicks(m.c.ManagerIdleTime)) {
				t.Stop()
				m.Destroy()
				m.idle <- IdleEvent{ID: m.id, Generation: m.generation}
				return
			}
		}
	}()

	return m, nil
}

// Destroys streams. DOES NOT emit on the close channel.
func (m *Manager) Destroy() {
	log.Printf("%s: destroying manager", m.id)
	m.inactive.Store(-1)

	for _, stream := range m.streams {
		stream.Stop()
	}

	// Delete temp dir
	os.RemoveAll(m.tempDir)

	if m.closeBridgeFile != nil {
		m.closeBridgeFile()
	}
}

func (m *Manager) Renditions() []Rendition {
	out := make([]Rendition, 0, len(m.streams))
	for _, s := range m.streams {
		out = append(out, Rendition{
			Quality: s.quality,
			Width:   s.width,
			Height:  s.height,
			Bitrate: s.bitrate,
			Order:   s.order,
		})
	}
	return out
}

// idleTicks converts an idle time in seconds to 5s ticks, at least one, so
// a short idle time can't tear down on the first tick.
func idleTicks(seconds int) int {
	return max(1, seconds/5)
}

// ChunkSize is the segment length the streams were created with.
func (m *Manager) ChunkSize() int {
	return m.tc.ChunkSize
}

func (m *Manager) Duration() time.Duration {
	return m.probe.Duration
}

func (m *Manager) getServiceToken() string {
	m.tokenMu.RLock()
	defer m.tokenMu.RUnlock()
	return m.serviceToken
}

// refreshServiceToken replaces the token once it is an hour old, well
// within the 12 hours PHP tokens are valid.
func (m *Manager) refreshServiceToken(serviceToken string) {
	m.tokenMu.Lock()
	defer m.tokenMu.Unlock()
	if serviceToken != "" && time.Since(m.tokenAt) >= time.Hour {
		m.serviceToken = serviceToken
		m.tokenAt = time.Now()
	}
}

func (m *Manager) IsCopyEligible() bool {
	return m.copyEligible
}

func (m *Manager) CopySegments() ([]ffmpeg.Segment, bool) {
	m.copyMu.Lock()
	defer m.copyMu.Unlock()
	if len(m.srcSegments) == 0 {
		return nil, false
	}
	return m.srcSegments, true
}

// CopyProbed reports whether a keyframe attempt has finished.
func (m *Manager) CopyProbed() bool {
	m.copyMu.Lock()
	defer m.copyMu.Unlock()
	return m.copyProbed
}

// TryCacheCopySegments returns the grid from memory or disk cache
// without running ffprobe.
func (m *Manager) TryCacheCopySegments() ([]ffmpeg.Segment, bool) {
	if !m.copyEligible {
		return nil, false
	}
	if segs, ok := m.CopySegments(); ok {
		return segs, true
	}
	keys, ok := LoadCachedKeyframes(m.c.CacheDir(), m.fileid, m.etag)
	if !ok {
		return nil, false
	}
	segs := ffmpeg.CopySegments(keys, m.probe.Duration)
	if len(segs) == 0 {
		return nil, false
	}
	m.copyMu.Lock()
	defer m.copyMu.Unlock()
	if len(m.srcSegments) == 0 {
		m.srcSegments = segs
	} else {
		segs = m.srcSegments
	}
	return segs, true
}

// StartCopyProbeAsync warms the grid in the background; shared across
// retries by singleflight and outlives any single request.
func (m *Manager) StartCopyProbeAsync() {
	go m.EnsureCopySegments()
}

// EnsureCopySegments blocks for keyframe extraction on first direct use.
// Concurrent callers share one probe; CopySegments only takes copyMu
// briefly, so other renditions keep serving while direct probes.
func (m *Manager) EnsureCopySegments() ([]ffmpeg.Segment, bool) {
	if !m.copyEligible {
		return nil, false
	}
	if segs, ok := m.CopySegments(); ok {
		return segs, true
	}
	v, err, _ := m.copySF.Do("keyframes", func() (any, error) {
		if segs, ok := m.CopySegments(); ok {
			return segs, nil
		}
		m.copyMu.Lock()
		probed := m.copyProbed
		m.copyMu.Unlock()
		if probed {
			return nil, fmt.Errorf("keyframe probe already failed for file %d", m.fileid)
		}

		// Long ffprobe with no locks held.
		segs, perr := m.probeCopy()

		m.copyMu.Lock()
		defer m.copyMu.Unlock()
		m.copyProbed = true
		if perr != nil {
			log.Printf("%s: copy disabled for direct: %v", m.id, perr)
			return nil, perr
		}
		m.srcSegments = segs
		return segs, nil
	})
	if err != nil {
		return nil, false
	}
	segs, _ := v.([]ffmpeg.Segment)
	if len(segs) == 0 {
		return nil, false
	}
	return segs, true
}

func (m *Manager) FrameRate() int {
	return m.probe.FrameRate
}

func (m *Manager) HasStream(quality string) bool {
	_, ok := m.streams[quality]
	return ok
}

func (m *Manager) ServeChunk(w http.ResponseWriter, quality string, id int) bool {
	stream, ok := m.streams[quality]
	if !ok {
		return false
	}
	if quality == QUALITY_DIRECT {
		// Trigger the probe; on empty grid the stream re-encodes.
		m.EnsureCopySegments()
	}
	stream.ServeChunk(w, id)
	return true
}

func (m *Manager) ServeInit(w http.ResponseWriter, quality string) bool {
	stream, ok := m.streams[quality]
	if !ok {
		return false
	}
	if quality == QUALITY_DIRECT {
		// Copy and re-encode inits differ; settle the grid first.
		m.EnsureCopySegments()
	}
	stream.ServeInit(w)
	return true
}

func (m *Manager) ServeFullVideo(w http.ResponseWriter, r *http.Request, quality string) {
	if stream, ok := m.streams[quality]; ok {
		stream.ServeFullVideo(w, r)
		return
	}

	// Fall back to the original: direct copy when eligible, else max.
	if stream, ok := m.streams[QUALITY_DIRECT]; ok {
		stream.ServeFullVideo(w, r)
	} else if stream, ok := m.streams[QUALITY_MAX]; ok {
		stream.ServeFullVideo(w, r)
	} else {
		panic("no original stream")
	}
}

func (m *Manager) ffprobe() error {
	if probe, ok := LoadCachedProbe(m.c.CacheDir(), m.fileid, m.etag); ok {
		log.Printf("%s: probe cache hit", m.id)
		m.probe = probe
	} else {
		log.Printf("%s: probe cache miss", m.id)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		info, err := ffmpeg.Probe(ctx, m.c.FFprobe, m.ffmpegInput(), m.inputHeaders())
		if err != nil {
			return err
		}

		m.probe = &ProbeVideoData{
			Width:     info.Width,
			Height:    info.Height,
			Duration:  info.Duration,
			FrameRate: info.FrameRate,
			CodecName: info.CodecName,
			BitRate:   info.BitRate,
			Rotation:  info.Rotation,
			HDR:       info.HDR,
			BitDepth:  info.BitDepth,
			Audio:     info.Audio,
		}

		StoreCachedProbe(m.c.CacheDir(), m.fileid, m.etag, m.probe)
	}

	// Copy eligibility is cheap (codec only); keyframes come later
	// via EnsureCopySegments on direct.m3u8, so creation stays fast.
	// fMP4 keeps the display matrix, so rotated sources copy too.
	m.copyEligible = IsCodecPlayable(m.probe.CodecName, m.playableCodecs) && IsCodecFMP4(m.probe.CodecName)

	return nil
}

// probeCopy extracts keyframes and derives the copy grid.
// Lock-free; EnsureCopySegments publishes the result under copyMu.
func (m *Manager) probeCopy() ([]ffmpeg.Segment, error) {
	cachePath := KeyframeCachePath(m.c.CacheDir(), m.fileid)
	if keys, ok := LoadCachedKeyframes(m.c.CacheDir(), m.fileid, m.etag); ok {
		log.Printf("%s: keyframe cache hit %s", m.id, cachePath)
		segs := ffmpeg.CopySegments(keys, m.probe.Duration)
		if len(segs) == 0 {
			return nil, fmt.Errorf("no keyframe grid for file %d", m.fileid)
		}
		return segs, nil
	}
	log.Printf("%s: keyframe cache miss %s", m.id, cachePath)

	keys, err := ffmpeg.Keyframes(context.Background(), m.c.FFprobe, m.ffmpegInput(), m.inputHeaders())
	if err != nil {
		return nil, err
	}
	if err := StoreCachedKeyframes(m.c.CacheDir(), m.fileid, m.etag, keys); err != nil {
		log.Printf("%s: keyframe cache store failed: %v", m.id, err)
	}
	segs := ffmpeg.CopySegments(keys, m.probe.Duration)
	if len(segs) == 0 {
		return nil, fmt.Errorf("no keyframe grid for file %d", m.fileid)
	}
	return segs, nil
}

// downloadTemp fetches the input URL once into the manager temp dir.
func (m *Manager) downloadTemp() error {
	req, err := http.NewRequest("GET", m.url, nil)
	if err != nil {
		return err
	}
	if token := m.getServiceToken(); token != "" {
		req.Header.Set(ServiceTokenHeader, token)
	}

	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: m.c.Transport(),
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download temp %s: status %d", m.url, res.StatusCode)
	}
	if res.ContentLength > MaxTempDownloadSize {
		return fmt.Errorf("download temp %s: too large %d", m.url, res.ContentLength)
	}

	tmp := filepath.Join(m.tempDir, "input.mp4")
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer f.Close()

	n, err := io.Copy(f, io.LimitReader(res.Body, MaxTempDownloadSize+1))
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if n > MaxTempDownloadSize {
		os.Remove(tmp)
		return fmt.Errorf("download temp %s: exceeds %d bytes", m.url, MaxTempDownloadSize)
	}
	if st, err := f.Stat(); err != nil || st.Size() == 0 {
		os.Remove(tmp)
		if err == nil {
			err = fmt.Errorf("download temp %s: empty body", m.url)
		}
		return err
	}

	m.input = tmp
	return nil
}

// inputHeaders renders auth headers for remote inputs only.
func (m *Manager) inputHeaders() string {
	if m.usesTemp {
		return ""
	}
	return HeadersBlock(m.getServiceToken())
}

// ffmpegInput is the actual ffprobe/ffmpeg input: temp file when usesTemp
func (m *Manager) ffmpegInput() string {
	if m.input != "" {
		return m.input
	}
	return m.url
}
