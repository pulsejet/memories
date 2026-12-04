package core

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pulsejet/memories/go-vod/config"
	"github.com/stretchr/testify/require"
)

func TestJetsonPlaybackChoices(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "ffmpeg")
	// Read the actual input/output codec options passed to FFmpeg. Only the
	// requested combination works, independently of the number of attempts.
	require.NoError(t, os.WriteFile(bin, []byte(`#!/bin/sh
decoder=sw
encoder=sw
input=1
while [ "$#" -gt 0 ]; do
  case "$1" in
    -i) input=0;;
    -c:v) shift; case "$1" in *_nvmpi) if [ "$input" = 1 ]; then decoder=hw; else encoder=hw; fi;; esac;;
  esac
  shift
done
mode="$decoder/$encoder"
echo "$mode" >> "$COUNT"
test "$mode" = "$WORKS"
`), 0755))
	count := filepath.Join(dir, "calls")
	t.Setenv("COUNT", count)
	t.Setenv("CACHE_DIR", dir)
	newStream := func(etag string) *Stream {
		c := &config.Config{FFmpeg: bin, JetsonMMAPI: true}
		m := &Manager{c: c, url: "http://localhost/input", fileid: 42, etag: etag, probe: &ProbeVideoData{CodecName: "hevc", BitDepth: 8}}
		return &Stream{c: c, m: m, quality: "480p", width: 854, height: 480}
	}
	modes := []string{"hw/hw", "sw/hw", "hw/sw", "sw/sw"}
	for i, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("WORKS", mode)
			require.NoError(t, os.WriteFile(count, nil, 0600))
			var wg sync.WaitGroup
			for range 4 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					_, err := newStream(mode).playbackSpec(0, true)
					if err != nil {
						t.Error(err)
					}
				}()
			}
			wg.Wait()
			s := newStream(mode)
			spec, err := s.playbackSpec(2, false)
			require.NoError(t, err)
			require.Equal(t, i == 1 || i == 3, spec.SoftwareDecode)
			require.Equal(t, i >= 2, spec.SoftwareEncode)
			read := func() []string {
				b, err := os.ReadFile(count)
				require.NoError(t, err)
				return strings.Fields(string(b))
			}
			require.Equal(t, modes[:i+1], read())
			// Expired disk choices are re-tested by the next playback session.
			entry := s.jetsonChoice
			entry.Until = time.Now().Add(-time.Second)
			require.NoError(t, storeJetsonChoice(s.jetsonPath, entry))
			_, err = newStream(mode).playbackSpec(0, true)
			require.NoError(t, err)
			require.Len(t, read(), 2*(i+1))
		})
	}
	t.Setenv("WORKS", "none")
	s := newStream("new-source")
	_, err := s.playbackSpec(0, true)
	require.Error(t, err)
	t.Setenv("WORKS", "hw/hw")
	_, err = s.playbackSpec(0, true)
	require.NoError(t, err)
	s.invalidateJetsonChoice()
	_, err = os.Stat(s.jetsonPath)
	require.ErrorIs(t, err, os.ErrNotExist)
}

// A probe and process startup may succeed before the first HLS frame stalls.
// Keep pending requests alive while switching the real run to the next mode.
func TestJetsonStalledFirstRun(t *testing.T) {
	s, dir := testStream(t)
	bin := filepath.Join(dir, "ffmpeg")
	calls := filepath.Join(dir, "production")
	t.Setenv("CALLS", calls)
	require.NoError(t, os.WriteFile(bin, []byte(`#!/bin/sh
case " $* " in
  *" -f null "*) exit 0;;
esac
echo call >> "$CALLS"
case " $* " in
  *" -c:v hevc_nvmpi "*) exec sleep 100;;
esac
echo 480p-000000.m4s
`), 0755))
	s.c.FFmpeg, s.c.JetsonMMAPI = bin, true
	s.c.GoalBufferMax = 4
	s.m.c = s.c
	s.m.probe = &ProbeVideoData{CodecName: "hevc", BitDepth: 8}
	old := chunkWait
	chunkWait = 100 * time.Millisecond
	defer func() { chunkWait = old }()
	s.mutex.Lock()
	chunk := s.createChunk(0)
	s.goal = 4
	s.transcode(0)
	s.mutex.Unlock()
	select {
	case <-chunk.doneCh:
	case <-time.After(5 * time.Second):
		t.Fatal("first segment stalled")
	}
	s.mutex.Lock()
	require.True(t, chunk.done)
	require.NotEmpty(t, s.initPath)
	s.mutex.Unlock()
	data, err := os.ReadFile(calls)
	require.NoError(t, err)
	require.Equal(t, "call\ncall\n", string(data))
}

func TestJetsonFirstFragmentConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name, confirm string
		wantRuns      int
	}{
		{"second fragment makes progress", "sleep .3; echo 480p-000001.m4s", 1},
		{"stalls with one unconfirmed fragment", "exec sleep 30", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, dir := testStream(t)
			bin, _ := stubFFmpeg(t, `case " $* " in
*" -f null "*) exit 0;;
esac
echo production >> "$PRODUCTION_RUNS"
case " $* " in
*" -c:v hevc_nvmpi "*) sleep .3; echo 480p-000000.m4s; `+tc.confirm+`;;
*) echo 480p-000000.m4s;;
esac`)
			production := filepath.Join(dir, "productions")
			t.Setenv("PRODUCTION_RUNS", production)
			s.c.FFmpeg, s.c.JetsonMMAPI = bin, true
			s.c.GoalBufferMax = 4
			s.m.c = s.c
			s.m.probe = &ProbeVideoData{CodecName: "hevc", BitDepth: 8}
			old := chunkWait
			chunkWait = 500 * time.Millisecond
			defer func() { chunkWait = old }()
			s.mutex.Lock()
			chunk := s.createChunk(0)
			s.goal = 4
			s.transcode(0)
			s.mutex.Unlock()
			select {
			case <-chunk.doneCh:
			case <-time.After(5 * time.Second):
				t.Fatal("fragment never confirmed")
			}
			require.Eventually(t, func() bool { s.mutex.Lock(); defer s.mutex.Unlock(); return s.exited }, time.Second, 10*time.Millisecond)
			data, err := os.ReadFile(production)
			require.NoError(t, err)
			require.Equal(t, tc.wantRuns, strings.Count(string(data), "production"))
		})
	}
}
