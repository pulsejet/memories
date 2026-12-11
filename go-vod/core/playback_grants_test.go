package core

import (
	"fmt"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pulsejet/memories/go-vod/config"
)

func TestPlaybackGrantLifecycle(t *testing.T) {
	r := NewRegistry(nil, nil)
	m := &Manager{id: "stream", fileid: 7, etag: "rev1", generation: 1}
	r.members[m.id] = m
	epoch := r.PlaybackEpoch()
	issue := func() string {
		t.Helper()
		token, ok := r.IssuePlaybackGrant(epoch, m, 7, "rev1", time.Now().Add(time.Minute))
		if !ok || token == "" {
			t.Fatal("failed to issue valid grant")
		}
		return token
	}
	token := issue()
	if hit, ok := r.PlaybackManager("stream", 7, token); !ok || hit != m {
		t.Fatal("lost correct stream")
	}
	for _, c := range []struct {
		stream string
		file   int64
		token  string
	}{
		{"other", 7, token}, {"stream", 8, token}, {"stream", 7, newPlaybackSecret()}, {"stream", 7, "stream"},
	} {
		if _, ok := r.PlaybackManager(c.stream, c.file, c.token); ok {
			t.Fatal("accepted outside grant scope")
		}
	}
	if _, ok := r.IssuePlaybackGrant(epoch, m, 7, "rev2", time.Now().Add(time.Minute)); ok {
		t.Fatal("issued for wrong revision")
	}
	second := issue()
	r.RevokePlaybackGrant(m.id, 7, second)
	if _, ok := r.PlaybackManager(m.id, 7, second); ok {
		t.Fatal("revoked grant still active")
	}
	if _, ok := r.PlaybackManager(m.id, 7, token); !ok {
		t.Fatal("targeted revocation interrupted another grant")
	}
	if _, ok := r.IssuePlaybackGrant(epoch, m, 7, "rev1", time.Now().Add(time.Minute)); ok {
		t.Fatal("stale renewal survived targeted revocation")
	}
	r.InvalidatePlaybackGrants()
	if _, ok := r.PlaybackManager("stream", 7, token); ok {
		t.Fatal("accepted revoked credential")
	}
	if _, ok := r.IssuePlaybackGrant(epoch, m, 7, "rev1", time.Now().Add(time.Minute)); ok {
		t.Fatal("revived an authorization begun before revocation")
	}
	epoch = r.PlaybackEpoch()
	token = issue()
	r.members[m.id] = &Manager{id: m.id, fileid: 7, etag: "rev2", generation: 2}
	if _, ok := r.PlaybackManager("stream", 7, token); ok {
		t.Fatal("grant survived manager replacement")
	}
	if _, ok := r.IssuePlaybackGrant(epoch, m, 7, "rev1", time.Now().Add(time.Minute)); ok {
		t.Fatal("issued on retired manager")
	}
}

func TestPlaybackGrantExpiryAndCapacity(t *testing.T) {
	r := NewRegistry(nil, nil)
	m := &Manager{id: "stream", fileid: 5, etag: "etag"}
	r.members[m.id] = m
	epoch := r.PlaybackEpoch()
	for range maxPlaybackGrantsPerManager {
		if _, ok := r.IssuePlaybackGrant(epoch, m, 5, "etag", time.Now().Add(time.Minute)); !ok {
			t.Fatal("unexpected early eviction")
		}
	}
	if _, ok := r.IssuePlaybackGrant(epoch, m, 5, "etag", time.Now().Add(time.Minute)); ok {
		t.Fatal("exceeded capacity")
	}
	for k := range m.playbackGrants {
		m.playbackGrants[k] = time.Now().Add(-time.Second)
	}
	token, ok := r.IssuePlaybackGrant(epoch, m, 5, "etag", time.Now().Add(time.Minute))
	if !ok || len(m.playbackGrants) != 1 {
		t.Fatal("expired slots not reclaimed")
	}
	for k := range m.playbackGrants {
		m.playbackGrants[k] = time.Now().Add(-time.Second)
	}
	if _, ok := r.PlaybackManager("stream", 5, token); ok {
		t.Fatal("accepted expired credential")
	}
}

func TestPlaybackGrantTracksCommittedPolicy(t *testing.T) {
	path := fmt.Sprintf("@memories-policy-%d", os.Getpid())
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var revision atomic.Uint64
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			fmt.Fprintf(connection, "%s:%d\n", strings.Repeat("ab", 16), revision.Load())
			connection.Close()
		}
	}()

	r := NewRegistry(&config.Config{PlaybackPolicySocket: path}, nil)
	m := &Manager{id: "stream", fileid: 7, etag: "revision"}
	r.members[m.id] = m
	issue := func(epoch string) (string, bool) {
		return r.IssuePlaybackGrant(epoch, m, 7, m.etag, time.Now().Add(time.Minute))
	}
	epoch := r.PlaybackEpoch()
	token, ok := issue(epoch)
	if !ok {
		t.Fatal("authority did not grant playback")
	}
	revision.Add(1)
	if _, ok := r.PlaybackManager(m.id, 7, token); ok {
		t.Fatal("committed ACL change did not invalidate grant")
	}
	if _, ok := issue(epoch); ok {
		t.Fatal("issuance used permissions from before commit")
	}
	token, ok = issue(r.PlaybackEpoch())
	if !ok {
		t.Fatal("fresh authorization failed")
	}
	listener.Close()
	if _, ok := r.PlaybackManager(m.id, 7, token); ok {
		t.Fatal("served without the policy authority")
	}
	if r.PlaybackEpoch() != "" {
		t.Fatal("issued without the policy authority")
	}
}

// A slow database must not block manager retirement, which is also used by
// requests that never ask for a playback grant.
func TestPlaybackPolicyWaitDoesNotLockManagers(t *testing.T) {
	path := fmt.Sprintf("@memories-policy-lock-%d", os.Getpid())
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	r := NewRegistry(&config.Config{PlaybackPolicySocket: path}, nil)
	r.members["stream"] = &Manager{id: "stream", generation: 1}
	read := make(chan struct{})
	go func() {
		defer close(read)
		r.PlaybackState()
	}()

	connection, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()

	removed := make(chan struct{})
	go func() {
		defer close(removed)
		r.Remove("stream", 1)
	}()
	select {
	case <-removed:
		// Close without a response to exercise the unavailable-reader path.
		connection.Close()
	case <-read:
		t.Fatal("manager removal waited on policy I/O")
	case <-time.After(time.Second):
		t.Fatal("manager removal and policy read stalled")
	}
	<-read
}
