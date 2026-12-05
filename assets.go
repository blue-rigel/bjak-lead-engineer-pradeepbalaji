// Package assets contains the versioned model manifest shipped with this binary.
package assets

import _ "embed"

//go:embed models.lock.json
var ModelsLock string
