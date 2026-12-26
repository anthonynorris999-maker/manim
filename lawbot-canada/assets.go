package main

import (
	"embed"
	"io/fs"
)

// The interface and the researched content travel inside the program. A folder
// with the same name beside the program takes their place.
//
//go:embed all:web all:content
var builtIn embed.FS

func builtInDir(name string) fs.FS {
	sub, err := fs.Sub(builtIn, name)
	if err != nil {
		panic(err) // the name is a constant
	}
	return sub
}
