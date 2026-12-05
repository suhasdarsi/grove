package main

import "grove/core"

// scanTags visits the tags tokenize finds in s (its tokTag tokens with a
// target), in order: core.ScanTags, which the grove command reads tags
// with too. TestScanTagsMatchesTokenize holds it to tokenize.
func scanTags(s string, visit func(string)) { core.ScanTags(s, visit) }
