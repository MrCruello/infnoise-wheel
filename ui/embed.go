// Package ui embeds the web pages in the program.
package ui

import "embed"

// Files holds both pages and their assets.
//
//go:embed public.html admin.html static
var Files embed.FS
