package core

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"
)

// Allow simultaneous players without letting a single stream consume unbounded memory.
const maxPlaybackGrantsPerManager = 64

// Grants and issuance epochs are opaque, independent random values.
// The browser's grant is hashed before it enters the registry.
func newPlaybackSecret() string {
	var random [32]byte
	rand.Read(random[:])
	return base64.RawURLEncoding.EncodeToString(random[:])
}

func (r *Registry) PlaybackEpoch() string {
	epoch, _ := r.PlaybackState()
	return epoch
}

func (r *Registry) PlaybackState() (epoch string, databaseRevision string) {
	if !r.lockPlaybackPolicy() {
		return "", ""
	}
	defer r.mu.Unlock()
	// PHP compares the database revision before it uses the paired epoch
	// to request a grant after authorization.
	return r.playbackEpoch, r.observedPlaybackRevision
}

// IssuePlaybackGrant is for the trusted authorization path. The epoch must have
// been obtained before the file-access check. Replacing the manager, including
// for a different revision, invalidates outstanding grants for the old manager.
func (r *Registry) IssuePlaybackGrant(epoch string, m *Manager, fileID int64, etag string, expires time.Time) (string, bool) {
	if !r.lockPlaybackPolicy() {
		return "", false
	}
	defer r.mu.Unlock()
	now := time.Now()
	// The policy or manager may have changed since Nextcloud checked access.
	if epoch == "" || epoch != r.playbackEpoch || m == nil || r.members[m.id] != m ||
		fileID <= 0 || fileID != m.fileid || etag == "" || etag != m.etag || !expires.After(now) {
		return "", false
	}
	// Recover slots for expired grants before enforcing the per-stream limit.
	for key, end := range m.playbackGrants {
		if !end.After(now) {
			delete(m.playbackGrants, key)
		}
	}
	if len(m.playbackGrants) >= maxPlaybackGrantsPerManager {
		return "", false
	}
	if m.playbackGrants == nil {
		m.playbackGrants = make(map[[32]byte]time.Time)
	}
	token := newPlaybackSecret()
	m.playbackGrants[sha256.Sum256([]byte(token))] = expires
	return token, true
}

// PlaybackManager only admits reads on an existing stream. A credential
// presented on the media path cannot create a job or refresh its authorization.
func (r *Registry) PlaybackManager(stream string, fileID int64, token string) (*Manager, bool) {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) {
		return nil, false
	}
	key := sha256.Sum256([]byte(token))
	// Reject unknown or expired credentials without contacting the policy reader.
	r.mu.Lock()
	m := r.members[stream]
	valid := m != nil && m.fileid == fileID && m.playbackGrants[key].After(time.Now())
	r.mu.Unlock()
	if !valid || !r.lockPlaybackPolicy() {
		return nil, false
	}
	defer r.mu.Unlock()

	// The manager or grant may have been retired while reading the policy.
	if r.members[stream] != m || !m.playbackGrants[key].After(time.Now()) {
		return nil, false
	}
	return m, true
}

// RevokePlaybackGrant removes one credential without interrupting other
// viewers. In-flight issuers must restart their authorization check.
func (r *Registry) RevokePlaybackGrant(stream string, fileID int64, token string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.members[stream]
	if m == nil || m.fileid != fileID {
		return
	}
	digest := sha256.Sum256([]byte(token))
	if _, ok := m.playbackGrants[digest]; ok {
		delete(m.playbackGrants, digest)
		r.playbackEpoch = newPlaybackSecret()
	}
}

// InvalidatePlaybackGrants is deliberately instance-wide on a single server:
// a missed indirect dependency (for example a group share) cannot be addressed
// safely by invalidating only grants whose file ID matches the changed object.
func (r *Registry) InvalidatePlaybackGrants() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.clearPlaybackGrants()
}

func (r *Registry) clearPlaybackGrants() {
	r.playbackEpoch = newPlaybackSecret()
	for _, m := range r.members {
		m.playbackGrants = nil
	}
}

// Read policy revisions in order. Waiting on the socket must not lock
// the manager registry, which also serves the ordinary Nextcloud path.
// On success the caller holds r.mu and can check or issue the grant against
// the revision we just read. On failure there is no lock to release.
func (r *Registry) lockPlaybackPolicy() bool {
	if r.cfg == nil || r.cfg.PlaybackPolicySocket == "" {
		r.mu.Lock()
		return true // in-process tests without an external policy reader
	}
	r.playbackPolicyMu.Lock()
	defer r.playbackPolicyMu.Unlock()
	revision, err := committedPlaybackPolicy(r.cfg.PlaybackPolicySocket)
	r.mu.Lock()
	if err != nil {
		// Discard grants and pending issuance epochs so recovering the
		// connection cannot bring either back into use.
		r.clearPlaybackGrants()
		r.observedPlaybackRevision = ""
		r.mu.Unlock()
		return false
	}
	if revision != r.observedPlaybackRevision {
		r.clearPlaybackGrants()
		r.observedPlaybackRevision = revision
	}
	return true
}
