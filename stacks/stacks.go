// Package stacks holds the stacks Mosaic brings along, one folder per stack.
package stacks

import "embed"

// Files holds the description of every stack: <name>/stack.json.
//
//go:embed */stack.json
var Files embed.FS
