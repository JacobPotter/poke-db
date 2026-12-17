package accounts

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := hashPassword("pikachu-123")
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$"), hash)

	ok, err := passwordMatches(hash, "pikachu-123")
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = passwordMatches(hash, "pikachu-124")
	require.NoError(t, err)
	require.False(t, ok)

	other, err := hashPassword("pikachu-123")
	require.NoError(t, err)
	require.NotEqual(t, hash, other, "every hash has its own salt")
}

func TestPasswordMatchesRejectsMalformedHashes(t *testing.T) {
	for _, hash := range []string{"", "plain", "$argon2i$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", "$argon2id$v=19$m=x$c2FsdA$aGFzaA"} {
		_, err := passwordMatches(hash, "pikachu-123")
		require.ErrorIs(t, err, errMalformedHash, hash)
	}
}

func TestCheckPassword(t *testing.T) {
	require.ErrorIs(t, checkPassword("short"), ErrWeakPassword)
	require.ErrorIs(t, checkPassword("        "), ErrWeakPassword)
	require.ErrorIs(t, checkPassword(strings.Repeat("a", MaxPasswordLength+1)), ErrWeakPassword)
	require.NoError(t, checkPassword("pikachu-123"))
	require.NoError(t, checkPassword("ピカチュウピカチュウ"), "length counts characters, not bytes")
}
