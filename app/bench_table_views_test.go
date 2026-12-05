package main

import (
	"fmt"
	"testing"
)

// benchTableViews is the table's frame sorted by a date, descending, and
// grouped by a choice.
func benchTableViews(b *testing.B, n int, dir string) {
	b.Run(fmt.Sprintf("table-sorted-grouped/%d", n), func(b *testing.B) {
		a, tt := suiteApp(b, dir)
		a.prefs.TagViews = map[string]tableView{"post": {Sort: "Published", Desc: true, Group: "Status"}}
		benchTableOpen(b, a, tt)
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			tt.Move(600, float32(200+i%2*40))
			tt.Frame()
		}
	})
}
