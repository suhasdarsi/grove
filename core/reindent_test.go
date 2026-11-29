package core

import "testing"

// A block moved to another depth without being edited is re-indented by its
// file's own unit, its text (continuation lines, extra inner spaces,
// properties) left as it was, and the file keeps its trailing newline or
// lack of one.
func TestMovedUneditedBlockIsReindentedNotRewritten(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		ops  []Op
		want string
	}{
		{"tabs_indent_with_newline",
			"- a\n- b  **two  spaces**\n  ```\n      code   kept\n  ```\n  key:: v\n",
			[]Op{{Op: "indent", At: []int{1}}},
			"- a\n\t- b  **two  spaces**\n\t  ```\n\t      code   kept\n\t  ```\n\t  key:: v\n"},
		{"two_spaces_indent_no_newline",
			"- a\n  - a1\n- b\n  second  line\n  id:: 6513e7c4-0000-4000-8000-000000000001",
			[]Op{{Op: "indent", At: []int{1}}},
			"- a\n  - a1\n  - b\n    second  line\n    id:: 6513e7c4-0000-4000-8000-000000000001"},
		{"tabs_outdent_subtree",
			"- p\n\t- x\n\t  more\n\t\t- x1\n",
			[]Op{{Op: "outdent", At: []int{0, 0}}},
			"- p\n- x\n  more\n\t- x1\n"},
		{"two_spaces_move_down_keeps_depth_text",
			"- p\n  - x\n    tail\n  - y",
			[]Op{{Op: "move_down", At: []int{0, 0}}},
			"- p\n  - y\n  - x\n    tail"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := ParseBytes([]byte(tc.doc))
			if err := ApplyOps(d, tc.ops); err != nil {
				t.Fatal(err)
			}
			if got := string(Serialize(d)); got != tc.want {
				t.Errorf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}
