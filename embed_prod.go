//go:build !dev

package main

import "embed"

//go:embed all:frontend/dist
var distFS embed.FS

const isDev = false
