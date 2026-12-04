//go:build fips

// Package crypto: FIPS build marker.
//
// This file is only compiled when the binary is built with the "fips" build
// tag (e.g. `go build -tags fips`). It sets FIPSBuild to true so that the
// runtime enforcement in EnforceFIPS accepts FIPS mode.
package crypto

// FIPSBuild reports whether the binary was compiled with the "fips" build tag.
const FIPSBuild = true
