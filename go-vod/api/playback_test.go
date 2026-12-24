package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pulsejet/memories/go-vod/config"
	"github.com/stretchr/testify/require"
)

func TestPlaybackControlAndMediaRoutes(t *testing.T) {
	const body = `{"client":"01234567","fileid":7,"etag":"revision","profile":"480p.m3u8","config":{"chunkSize":3}}`
	key := strings.Repeat("K", 48)
	probe := filepath.Join(t.TempDir(), "ffprobe")
	require.NoError(t, os.WriteFile(probe, []byte("#!/bin/sh\nprintf '%s' '{\"streams\":[{\"codec_type\":\"video\",\"codec_name\":\"h264\",\"width\":1280,\"height\":720,\"avg_frame_rate\":\"30/1\",\"duration\":\"12\",\"bit_rate\":\"1000000\"}],\"format\":{}}'"), 0755))
	s := testServer(t, func(c *config.Config) { c.PlaybackControlKey = key; c.FFprobe = probe })
	mux := s.routes()
	call := func(method, path, auth, epoch, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if auth != "" {
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		if epoch != "" {
			r.Header.Set("X-Memories-Playback-Epoch", epoch)
		}
		if token != "" {
			r.AddCookie(&http.Cookie{Name: playbackCookie, Value: token})
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	require.Equal(t, 403, call("GET", "/playback-control/epoch", "", "", "").Code)
	epoch := call("GET", "/playback-control/epoch", key, "", "").Body.String()
	require.NotEmpty(t, epoch)
	require.Empty(t, call("POST", "/vod", "", epoch, "").Header().Get("X-Memories-Playback-Grant"))
	w := call("POST", "/vod", key, epoch, "")
	require.Equal(t, 200, w.Code)
	grant := w.Header().Get("X-Memories-Playback-Grant")
	require.NotEmpty(t, grant)
	require.NotContains(t, w.Body.String(), grant)
	require.Equal(t, 403, call("GET", "/playback/01234567/8/max-000000.m4s", "", "", grant).Code)
	require.Equal(t, 403, call("GET", "/playback/01234567/7/max-000000.m4s", "", "", "").Code)
	require.Equal(t, 400, call("GET", "/playback/01234567/7/max.mp4", "", "", grant).Code)
	expired := httptest.NewRequest("POST", "/vod", strings.NewReader(body))
	expired.Header.Set("Authorization", "Bearer "+key)
	expired.Header.Set("X-Memories-Playback-Epoch", epoch)
	expired.Header.Set("X-Memories-Playback-Expires", strconv.FormatInt(time.Now().Add(-time.Second).Unix(), 10))
	expiredResponse := httptest.NewRecorder()
	mux.ServeHTTP(expiredResponse, expired)
	require.Equal(t, http.StatusOK, expiredResponse.Code)
	require.Empty(t, expiredResponse.Header().Get("X-Memories-Playback-Grant"))
	second := call("POST", "/vod", key, epoch, "").Header().Get("X-Memories-Playback-Grant")
	require.NotEmpty(t, second)
	revoke := httptest.NewRequest("POST", "/playback-control/revoke/01234567/7", nil)
	revoke.Header.Set("X-Memories-Playback-Grant", second)
	denied := httptest.NewRecorder()
	mux.ServeHTTP(denied, revoke)
	require.Equal(t, http.StatusForbidden, denied.Code)
	revoke.Header.Set("Authorization", "Bearer "+key)
	removed := httptest.NewRecorder()
	mux.ServeHTTP(removed, revoke)
	require.Equal(t, http.StatusNoContent, removed.Code)
	require.Equal(t, 403, call("GET", "/playback/01234567/7/max-000000.m4s", "", "", second).Code)
	_, stillValid := s.reg.PlaybackManager("01234567", 7, grant)
	require.True(t, stillValid)
	require.Equal(t, 403, call("POST", "/playback-control/invalidate", "bad", "", "").Code)
	require.Equal(t, 204, call("POST", "/playback-control/invalidate", key, "", "").Code)
	require.Equal(t, 403, call("GET", "/playback/01234567/7/max-000000.m4s", "", "", grant).Code)
	require.Empty(t, call("POST", "/vod", key, epoch, "").Header().Get("X-Memories-Playback-Grant"))
}

func TestPlaybackResponseChecksAuthorizationBeforeOutput(t *testing.T) {
	allowed := true
	recorder := httptest.NewRecorder()
	guarded := &playbackResponse{ResponseWriter: recorder, allowed: func() bool { return allowed }}
	guarded.Header().Set("Content-Type", "video/mp4")
	guarded.Header().Set("Content-Length", "10")
	allowed = false
	n, err := guarded.Write([]byte("cached fMP4"))
	require.Error(t, err)
	require.Zero(t, n)
	require.Equal(t, http.StatusForbidden, recorder.Code)
	require.Empty(t, recorder.Body.String())
	require.Empty(t, recorder.Header().Get("Content-Length"))
}
