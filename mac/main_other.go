//go:build !darwin

package main

import "log"

func main() {
	log.Fatal("the Sia Mac client needs macOS 13+")
}
