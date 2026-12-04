//go:build fips

package crypto

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestEnforceFIPSEnabledInFipsBuild verifies that requesting FIPS mode in a
// FIPS build is accepted. This test only runs when built with the "fips"
// build tag.
func TestEnforceFIPSEnabledInFipsBuild(t *testing.T) {
	require.NoError(t, EnforceFIPS(true))
}

// TestFIPSBuildMarker verifies the FIPS build marker is set in a FIPS build.
func TestFIPSBuildMarker(t *testing.T) {
	require.True(t, FIPSBuild)
}
