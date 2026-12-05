package main

import (
	"fmt"
	"testing"
)

// benchTableViews is the table's frame sorted by a date, descending, and
// grouped by a choice; grouped by a slug, a group for every result; and
// as cards, plain and sorted and grouped.
func benchTableViews(b *testing.B, n int, dir string) {
	for _, c := range []struct {
		name string
		v    tableView
	}{
		{"table-sorted-grouped", tableView{Sort: "Published", Desc: true, Group: "Status"}},
		{"table-grouped-distinct", tableView{Group: "Slug"}},
		{"cards", tableView{Cards: true}},
		{"cards-sorted-grouped", tableView{Sort: "Published", Desc: true, Group: "Status", Cards: true}},
	} {
		b.Run(fmt.Sprintf("%s/%d", c.name, n), func(b *testing.B) {
			a, tt := suiteApp(b, dir)
			a.prefs.TagViews = map[string]tableView{tagViewKey(a.dir, "post"): c.v}
			benchTableOpen(b, a, tt)
			if _, groups := a.arrange("post", a.g.taggedBlocks("post"), a.tagView("post")); len(groups) < 2 && c.v.Group != "" {
				b.Fatalf("not grouped: %d groups", len(groups))
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				tt.Move(600, float32(200+i%2*40))
				tt.Frame()
			}
		})
	}
}
