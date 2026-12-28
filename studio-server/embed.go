package studioserver

import "embed"

// EmbeddedFS bundles the minimal runtime scripts and lockfile required to run
// HyperFrames Studio and Photopea MCP bridges when short-flow.exe runs standalone.
//
//go:embed server.mjs package.json package-lock.json photopea.mjs photopea-shim.mjs
var EmbeddedFS embed.FS
