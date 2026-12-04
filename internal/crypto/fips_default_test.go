//go:build !fips

package crypto

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestEnforceFIPSRequiresBuildTag verifies that requesting FIPS mode in a
// non-FIPS build is rejected. This test only runs in the default (no "fips"
// build tag) build; the FIPS-build variant lives in fips_test.go.
func TestEnforceFIPSRequiresBuildTag(t *testing.T) {
	require.Error(t, EnforceFIPS(true))
}
