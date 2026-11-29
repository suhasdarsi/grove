package core

import "testing"

func TestSetProperty(t *testing.T) {
	const page = "title:: Old\ntags:: [[a]]\n\n- one\n  owner:: [[Ann]]\n"
	cases := []struct {
		name string
		op   Op
		want string
	}{
		{"replace_page_property", Op{Op: "set_property", At: []int{0}, Offset: 1, Content: "tags:: [[b]], c"},
			"title:: Old\ntags:: [[b]], c\n\n- one\n  owner:: [[Ann]]"},
		{"add_page_property", Op{Op: "set_property", At: []int{0}, Offset: 2, Content: "status:: open"},
			"title:: Old\ntags:: [[a]]\nstatus:: open\n\n- one\n  owner:: [[Ann]]"},
		{"remove_page_property", Op{Op: "set_property", At: []int{0}, Offset: 0},
			"tags:: [[a]]\n\n- one\n  owner:: [[Ann]]"},
		{"replace_block_property", Op{Op: "set_property", At: []int{1}, Offset: 0, Content: "owner:: [[Bo]]"},
			"title:: Old\ntags:: [[a]]\n\n- one\n  owner:: [[Bo]]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := applyText(t, page, []Op{tc.op}); got != tc.want {
				t.Fatalf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
	// The refs follow the new value.
	d := ParseBytes([]byte(page))
	if err := ApplyOps(d, []Op{{Op: "set_property", At: []int{1}, Offset: 0, Content: "owner:: [[Bo]]"}}); err != nil {
		t.Fatal(err)
	}
	if refs := d.Blocks[1].PageRefs; len(refs) != 1 || refs[0] != "Bo" {
		t.Fatalf("refs %v", refs)
	}
	for _, bad := range []Op{
		{Op: "set_property", At: []int{0}, Offset: 0, Content: "no colon here"},
		{Op: "set_property", At: []int{0}, Offset: 5, Content: "a:: b"},
		{Op: "set_property", At: []int{0}, Offset: 2},
		{Op: "set_property", At: []int{9}, Offset: 0, Content: "a:: b"},
	} {
		if err := ApplyOps(ParseBytes([]byte(page)), []Op{bad}); err == nil {
			t.Errorf("%+v: want an error", bad)
		}
	}
}
