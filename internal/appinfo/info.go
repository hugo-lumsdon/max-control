// Package appinfo embeds release metadata and licence notices in every binary.
package appinfo

import _ "embed"

// Version is set by the release build script with -ldflags.
var Version = "dev"

//go:embed licenses.txt
var Licenses string
