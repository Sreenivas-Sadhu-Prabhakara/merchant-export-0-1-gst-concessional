package concession

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// EntryVersion tags the canonical form an entry is hashed in. A later version
// that adds a field must hash new entries under a new tag and keep hashing old
// ones under the tag they carry, or every old chain would read as broken.
const EntryVersion = "msme654-entry-v1"

// HashEntry is the SHA-256 of the version tag and the entry's JSON with the
// hash field empty. The previous entry's hash is inside that JSON, which is
// what chains each entry to the one before it.
func HashEntry(e Entry) string {
	e.Hash = ""
	raw, err := json.Marshal(e)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(append([]byte(e.V+"\n"), raw...))
	return hex.EncodeToString(sum[:])
}

// VerifyResult is the outcome of re-walking the chain.
type VerifyResult struct {
	OK       bool   `json:"ok"`
	Entries  int    `json:"entries"`
	BrokenAt int    `json:"brokenAt,omitempty"` // the first entry number that does not check out
	Problem  string `json:"problem,omitempty"`
	Head     string `json:"head,omitempty"` // the last entry's hash: write it down to prove later that nothing after it was rewritten
}

// Verify re-walks the log from the first entry and names the first one whose
// number, version, link to the previous entry or own hash does not check out.
func Verify(entries []Entry) VerifyResult {
	prev := ""
	for i, e := range entries {
		why := ""
		switch {
		case e.Seq != i+1:
			why = fmt.Sprintf("it is numbered %d where %d was expected (an entry was removed or inserted)", e.Seq, i+1)
		case e.V != EntryVersion:
			why = fmt.Sprintf("unknown entry version %q", e.V)
		case e.Prev != prev:
			why = "its link to the previous entry does not match (an earlier entry was changed, removed or inserted)"
		case HashEntry(e) != e.Hash:
			why = "its contents do not match its hash (the entry was changed after it was recorded)"
		}
		if why != "" {
			return VerifyResult{OK: false, Entries: len(entries), BrokenAt: i + 1, Problem: why}
		}
		prev = e.Hash
	}
	return VerifyResult{OK: true, Entries: len(entries), Head: prev}
}
