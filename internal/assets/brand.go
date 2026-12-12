// Package assets shares the original Clear Mint marks with both MyGo clients.
package assets

import _ "embed"

//go:embed cud-soft-icon.svg
var Mark []byte

//go:embed cud-soft-title-light.svg
var Wordmark []byte

// Local subsets of Inter and Dashboard Sans. MyGo expects
// OpenType data on desktop. See the two OFL notices in fonts/.
//
//go:embed fonts/latin.ttf
var Latin []byte

//go:embed fonts/regular.otf
var Regular []byte

//go:embed fonts/bold.otf
var Bold []byte
