//go:build !darwin

package main

import "log"

func main() {
	log.Fatal("the Mac spike needs macOS 13+ and VideoToolbox")
}
