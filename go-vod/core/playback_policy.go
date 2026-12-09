package core

import (
	"bufio"
	"encoding/hex"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"
)

const playbackPolicyTimeout = 200 * time.Millisecond

func committedPlaybackPolicy(path string) (string, error) {
	deadline := time.Now().Add(playbackPolicyTimeout)
	connection, err := (&net.Dialer{Deadline: deadline}).Dial("unix", path)
	if err != nil {
		return "", err
	}
	defer connection.Close()
	if err := connection.SetReadDeadline(deadline); err != nil {
		return "", err
	}

	// The only response is a random process ID and a committed generation.
	line, err := bufio.NewReaderSize(connection, 64).ReadSlice('\n')
	if err != nil {
		return "", err
	}
	reply := strings.TrimSuffix(string(line), "\n")
	instance, generation, found := strings.Cut(reply, ":")
	if !found || len(instance) != 32 {
		return "", errors.New("invalid playback policy response")
	}
	if _, err := hex.DecodeString(instance); err != nil {
		return "", err
	}
	if _, err := strconv.ParseUint(generation, 10, 64); err != nil {
		return "", err
	}
	return reply, nil
}
