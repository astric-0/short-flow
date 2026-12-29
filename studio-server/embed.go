package studioserver

import "embed"

// EmbeddedFS bundles the minimal Photopea MCP runtime scripts needed when short-flow.exe runs standalone.
//
//go:embed package.json photopea.mjs photopea-shim.mjs
var EmbeddedFS embed.FS
