//go:build !fips

// Package crypto: non-FIPS build marker.
//
// This file is compiled when the binary is built without the "fips" build tag.
// It sets FIPSBuild to false so that the runtime enforcement in EnforceFIPS
// rejects FIPS mode (FIPS mode requires a FIPS build).
package crypto

// FIPSBuild reports whether the binary was compiled with the "fips" build tag.
const FIPSBuild = false
