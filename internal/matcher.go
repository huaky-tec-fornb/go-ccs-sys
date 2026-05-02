package internal

import "bytes"

// Match checks if incoming bytes exactly equal the decoded match string.
func Match(incoming []byte, matchStr string) bool {
	want, err := DecodeString(matchStr)
	if err != nil {
		return false
	}
	return bytes.Equal(incoming, want)
}
