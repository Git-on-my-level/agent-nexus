package handles

import (
	"crypto/sha256"
	"strings"
)

const inboxPrefix = "ix-"
const inboxAlphabet = "abcdefghjkmnpqrstuvwxyz"

// InboxCandidate selects a spelling for a stable inbox identity. The allocator
// persists the selected candidate and reserves it after the target disappears.
func InboxCandidate(id string, attempt byte) string {
	digest := sha256.Sum256(append([]byte(id), attempt))
	var token [16]byte
	copy(token[:], inboxPrefix)
	for i, pos := range [...]int{3, 4, 5, 6, 7, 8, 10, 11, 12, 13, 14, 15} {
		token[pos] = inboxAlphabet[int(digest[i])%len(inboxAlphabet)]
	}
	token[9] = '-'
	return string(token[:])
}

// ParseInboxHandle recognizes the new namespace without altering legacy IDs.
func ParseInboxHandle(ref string) (string, bool) {
	ref = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ref)), "inbox:")
	if len(ref) != 16 || !strings.HasPrefix(ref, inboxPrefix) || ref[9] != '-' {
		return "", false
	}
	for i := 3; i < len(ref); i++ {
		if i != 9 && !strings.ContainsRune(inboxAlphabet, rune(ref[i])) {
			return "", false
		}
	}
	return ref, true
}
