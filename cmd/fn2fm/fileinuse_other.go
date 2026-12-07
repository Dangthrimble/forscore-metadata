//go:build !windows

package main

// isFileInUse is always false away from Windows, where renaming and replacing
// an open file is permitted.
func isFileInUse(error) bool { return false }
