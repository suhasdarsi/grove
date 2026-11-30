package main

// faceWeight is the weight to ask MyGo for to draw Paper Mono's face of
// weight w. On macOS MyGo matches a registered face by Core Text's weight
// trait, but converts the weight asked for on NSFont's system font scale
// (100 is -0.8, 200 -0.6, 300 -0.4), while Core Text rates Paper Mono's
// Thin, ExtraLight and Light -0.6, -0.4 and -0.23: asked as they are, 200
// draws Thin and 300 ExtraLight. These are the weights MyGo turns into
// those faces' traits. From 400 up the two scales agree.
func faceWeight(w int) int {
	switch w {
	case 200:
		return 300 // -0.4
	case 300:
		return 343 // -0.228
	}
	return w
}
