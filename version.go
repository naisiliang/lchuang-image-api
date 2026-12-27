// Package release exposes the single version source shared with installers.
package release

import (
	_ "embed"
	"strings"
)

//go:embed skill/lchuang-image-api/VERSION
var rawVersion string

var Version = strings.TrimSpace(rawVersion)
