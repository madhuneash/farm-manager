//go:build !windows

package main

import (
	"fmt"
	"os"
)

func tellUser(text string) { fmt.Fprintln(os.Stderr, text) }
