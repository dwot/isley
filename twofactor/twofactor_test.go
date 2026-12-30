package twofactor

import (
	"encoding/base32"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// RFC 6238, appendix B (SHA-1), last six digits.
func TestMatchStep_RFC6238(t *testing.T) {
	t.Parallel()
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	for unix, code := range map[int64]string{
		59: "287082", 1111111109: "081804", 1234567890: "005924", 20000000000: "353130",
	} {
		now := time.Unix(unix, 0)
		step, ok := matchStep(secret, code, now)
		assert.True(t, ok, "code at %d", unix)
		assert.Equal(t, unix/30, step)

		_, ok = matchStep(secret, code, now.Add(30*time.Second))
		assert.True(t, ok, "one step late is accepted")
		_, ok = matchStep(secret, code, now.Add(60*time.Second))
		assert.False(t, ok, "two steps late is not")
	}
}

func TestIsAppCode(t *testing.T) {
	t.Parallel()
	for code, want := range map[string]bool{
		"123456": true, " 123 456 ": true, "12345": false, "1234567": false,
		"12345a": false, "abcd-efgh-ijkl-mnop": false, "": false,
	} {
		assert.Equal(t, want, IsAppCode(code), "%q", code)
	}
}
