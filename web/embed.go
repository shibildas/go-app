package web

import "embed"

// Assets embeds the compiled frontend files directly into the Go binary.
//
//go:embed index.html tokens.css base.css styles.css app.js icon.svg manifest.json
var Assets embed.FS
