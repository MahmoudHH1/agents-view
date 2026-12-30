package web

import "embed"

// Assets holds the embedded frontend files (including vendored Three.js) for Agents View.
//
//go:embed index.html styles.css favicon.svg manifest.json js/app.js js/studio3d.js vendor/three.module.min.js
var Assets embed.FS
