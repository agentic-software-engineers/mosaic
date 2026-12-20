// Package stacks holds the stacks Mosaic brings along, one folder per stack.
package stacks

import "embed"

// Files holds the folder of every stack with all its files: <name>/Dockerfile, <name>/compose.yaml and what the
// image of the stack is built from.
//
//go:embed all:*/*
var Files embed.FS
