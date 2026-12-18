package api

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pulsejet/memories/go-vod/core"
	"github.com/pulsejet/memories/go-vod/ffmpeg"
)

const playbackCookie = "memories_playback"
const playbackLifetime = time.Minute

// Only Nextcloud's private connection can mint or revoke a grant. The
// browser sees the scoped cookie, and the gateway exposes the media route.
func (s *Server) playbackControl(r *http.Request) bool {
	key := s.cfg.PlaybackControlKey
	return len(key) >= 32 && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) == 1
}

func (s *Server) playbackBarrier(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.playbackControl(r) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	// POST retires all grants. GET supplies the snapshot that PHP uses to
	// bind its access decision to eventual grant issuance.
	if r.Method == http.MethodPost {
		s.reg.InvalidatePlaybackGrants()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	epoch, revision := s.reg.PlaybackState()
	if epoch == "" {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if revision != "" {
		w.Header().Set("X-Memories-Playback-Policy", revision)
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte(epoch))
}

func (s *Server) revokePlayback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.playbackControl(r) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("file"), 10, 64)
	token := r.Header.Get("X-Memories-Playback-Grant")
	if err != nil || id < 1 || token == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.reg.RevokePlaybackGrant(r.PathValue("client"), id, token)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePlayback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id, err := strconv.ParseInt(r.PathValue("file"), 10, 64)
	cookie, cookieErr := r.Cookie(playbackCookie)
	if err != nil || id < 1 || cookieErr != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	m, ok := s.reg.PlaybackManager(r.PathValue("client"), id, cookie.Value)
	if !ok {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	leaf := r.PathValue("leaf")
	if strings.Contains(leaf, "/") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// Serve from the manager authorized above. A replacement manager may
	// represent a different revision of the file.
	guarded := &playbackResponse{
		ResponseWriter: w,
		allowed: func() bool {
			current, ok := s.reg.PlaybackManager(r.PathValue("client"), id, cookie.Value)
			return ok && current == m
		},
	}
	serveSegment(guarded, m, leaf)
}

// A segment request can wait for a transcode to produce output. Check again
// before returning bytes so a revocation during that wait takes effect.
type playbackResponse struct {
	http.ResponseWriter
	allowed func() bool
	started bool
	denied  bool
}

func (w *playbackResponse) WriteHeader(status int) {
	if w.started {
		return
	}
	w.started = true
	if status >= 200 && status < 300 && !w.allowed() {
		w.denied = true
		w.Header().Del("Content-Length")
		w.Header().Del("Content-Type")
		status = http.StatusForbidden
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *playbackResponse) Write(data []byte) (int, error) {
	if !w.started {
		w.WriteHeader(http.StatusOK)
	}
	if w.denied {
		return 0, http.ErrAbortHandler
	}
	return w.ResponseWriter.Write(data)
}

func serveSegment(w http.ResponseWriter, m *core.Manager, leaf string) {
	// The Nextcloud proxy and delegated route use the same fragment handlers.
	if strings.HasSuffix(leaf, "-init.m4s") {
		quality, ok := ffmpeg.ParseInitName(leaf)
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !m.ServeInit(w, quality) {
			w.WriteHeader(http.StatusNotFound)
		}
		return
	}
	quality, id, err := ffmpeg.ParseSegmentName(leaf)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !m.ServeChunk(w, quality, id) {
		w.WriteHeader(http.StatusNotFound)
	}
}

// Retain Nextcloud's own authentication deadline when it is sooner than
// the playback lease. Send the same deadline back for the cookie expiry.
func (s *Server) maybeIssuePlayback(w http.ResponseWriter, r *http.Request, req VodRequest, manager *core.Manager) {
	if epoch := r.Header.Get("X-Memories-Playback-Epoch"); epoch != "" && s.playbackControl(r) {
		expires := time.Now().Add(playbackLifetime)
		if bound := r.Header.Get("X-Memories-Playback-Expires"); bound != "" {
			deadline, err := strconv.ParseInt(bound, 10, 64)
			if err != nil || deadline <= 0 {
				return
			}
			if end := time.Unix(deadline, 0); end.Before(expires) {
				expires = end
			}
		}
		if token, ok := s.reg.IssuePlaybackGrant(epoch, manager, req.FileID, req.Etag, expires); ok {
			w.Header().Set("X-Memories-Playback-Grant", token)
			w.Header().Set("X-Memories-Playback-Expires", strconv.FormatInt(expires.Unix(), 10))
			w.Header().Set("Cache-Control", "private, no-store")
		}
	}
}
