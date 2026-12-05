// Package web contains the CV chat page served by the HTTP API.
package web

import "embed"

// Assets holds the page and its same-origin styles and script.
//
//go:embed index.html app.js style.css
var Assets embed.FS
