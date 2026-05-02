package internal

import "bytes"

// Match checks if incoming bytes exactly equal the match string (plain text only).
func Match(incoming []byte, matchStr string) bool {
	return bytes.Equal(incoming, []byte(matchStr))
}
