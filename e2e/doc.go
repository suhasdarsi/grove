// Package e2e drives the built Grove.app in a real window, over MyGo's
// automation socket, on a graph in a temporary folder, and checks the
// files it writes. Run it with one command, from the repository:
//
//	go test -tags e2e ./e2e -v
//
// It builds the app (go tool mygo build -debug, with the e2e tag that
// links the automation plugin), opens its own window with HOME and the
// graph in temporary folders, and closes only the processes it started.
// GROVE_APP names an already built Grove.app to skip the build. The run
// uses the system clipboard, and puts back the text it held.
package e2e
