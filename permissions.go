//go:build !windows

package main

import "os"

func privateMode(path string, mode os.FileMode) error { return os.Chmod(path, mode) }
