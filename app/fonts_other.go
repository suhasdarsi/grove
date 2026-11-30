//go:build !darwin

package main

// faceWeight is the weight to ask MyGo for to draw Paper Mono's face of
// weight w: the weight itself, but on macOS (fonts_darwin.go).
func faceWeight(w int) int { return w }
