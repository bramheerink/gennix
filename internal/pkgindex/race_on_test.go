//go:build race

package pkgindex

// timings mean nothing under the race detector (it slows everything down)
const raceDetector = true
