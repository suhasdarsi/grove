package core

import (
	"strings"
	"testing"
)

const opTree = "- a\n- b\n\t- b1\n\t- b2\n- c\n"

func applyText(t *testing.T, doc string, ops []Op) string {
	t.Helper()
	d := ParseBytes([]byte(doc))
	if err := ApplyOps(d, ops); err != nil {
		t.Fatalf("apply: %v", err)
	}
	return strings.TrimRight(string(Serialize(d)), "\n")
}

func TestOpCases(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		ops  []Op
		want string
	}{
		{"indent_becomes_last_child", opTree, []Op{{Op: "indent", At: []int{2}}},
			"- a\n- b\n\t- b1\n\t- b2\n\t- c"},
		{"indent_first_block_is_noop", opTree, []Op{{Op: "indent", At: []int{0}}},
			strings.TrimRight(opTree, "\n")},
		{"indent_carries_children", opTree, []Op{{Op: "indent", At: []int{1}}},
			"- a\n\t- b\n\t\t- b1\n\t\t- b2\n- c"},
		{"indent_expands_collapsed_parent", "- a\n  collapsed:: true\n\t- a1\n- b\n",
			[]Op{{Op: "indent", At: []int{1}}}, "- a\n\t- a1\n\t- b"},
		{"outdent_takes_following_siblings", opTree, []Op{{Op: "outdent", At: []int{1, 0}}},
			"- a\n- b\n- b1\n\t- b2\n- c"},
		{"outdent_last_child", opTree, []Op{{Op: "outdent", At: []int{1, 1}}},
			"- a\n- b\n\t- b1\n- b2\n- c"},
		{"outdent_keeps_own_children_first", "- p\n\t- x\n\t\t- x1\n\t- y\n",
			[]Op{{Op: "outdent", At: []int{0, 0}}}, "- p\n- x\n\t- x1\n\t- y"},
		{"outdent_top_level_is_noop", opTree, []Op{{Op: "outdent", At: []int{1}}},
			strings.TrimRight(opTree, "\n")},
		{"move_up", opTree, []Op{{Op: "move_up", At: []int{1}}},
			"- b\n\t- b1\n\t- b2\n- a\n- c"},
		{"move_down", opTree, []Op{{Op: "move_down", At: []int{1}}},
			"- a\n- c\n- b\n\t- b1\n\t- b2"},
		{"move_down_child", opTree, []Op{{Op: "move_down", At: []int{1, 0}}},
			"- a\n- b\n\t- b2\n\t- b1\n- c"},
		{"split_middle", "- ab\n- c\n", []Op{{Op: "split", At: []int{0}, Offset: 1}},
			"- a\n- b\n- c"},
		{"split_counts_characters_not_bytes", "- é\U0001F331z\n",
			[]Op{{Op: "split", At: []int{0}, Offset: 2}}, "- é\U0001F331\n- z"},
		{"split_at_end_with_open_children_makes_first_child", opTree,
			[]Op{{Op: "split", At: []int{1}, Offset: 1}, {Op: "set_content", At: []int{1, 0}, Content: "new"}},
			"- a\n- b\n\t- new\n\t- b1\n\t- b2\n- c"},
		{"split_at_end_of_collapsed_makes_sibling", "- a\n  collapsed:: true\n\t- a1\n- c\n",
			[]Op{{Op: "split", At: []int{0}, Offset: 1}, {Op: "set_content", At: []int{1}, Content: "new"}},
			"- a\n  collapsed:: true\n\t- a1\n- new\n- c"},
		{"split_at_start_inserts_above", "- a\n\t- a1\n- c\n",
			[]Op{{Op: "split", At: []int{0}, Offset: 0}, {Op: "set_content", At: []int{0}, Content: "new"}},
			"- new\n- a\n\t- a1\n- c"},
		{"split_at_end_of_leaf", "- a\n- c\n",
			[]Op{{Op: "split", At: []int{0}, Offset: 1}, {Op: "set_content", At: []int{1}, Content: "new"}},
			"- a\n- new\n- c"},
		{"merge_prev_sibling", "- a\n- b\n- c\n", []Op{{Op: "merge_prev", At: []int{1}}}, "- ab\n- c"},
		{"merge_prev_keeps_children", "- a\n- b\n\t- b1\n", []Op{{Op: "merge_prev", At: []int{1}}}, "- ab\n\t- b1"},
		{"merge_prev_into_parent", "- a\n\t- a1\n\t- a2\n", []Op{{Op: "merge_prev", At: []int{0, 0}}}, "- aa1\n\t- a2"},
		{"merge_prev_into_last_visible_descendant", "- a\n\t- a1\n- b\n", []Op{{Op: "merge_prev", At: []int{1}}},
			"- a\n\t- a1b"},
		{"merge_prev_first_block_is_noop", "- a\n- b\n", []Op{{Op: "merge_prev", At: []int{0}}}, "- a\n- b"},
		{"delete_removes_subtree", opTree, []Op{{Op: "delete", At: []int{1}}}, "- a\n- c"},
		{"collapse", opTree, []Op{{Op: "toggle_collapse", At: []int{1}}},
			"- a\n- b\n  collapsed:: true\n\t- b1\n\t- b2\n- c"},
		{"collapse_twice_restores", opTree,
			[]Op{{Op: "toggle_collapse", At: []int{1}}, {Op: "toggle_collapse", At: []int{1}}},
			strings.TrimRight(opTree, "\n")},
		{"collapse_leaf_is_noop", opTree, []Op{{Op: "toggle_collapse", At: []int{0}}},
			strings.TrimRight(opTree, "\n")},
		{"cycle_todo_1", "- task\n", []Op{{Op: "cycle_todo", At: []int{0}}}, "- TODO task"},
		{"cycle_todo_2", "- task\n", repeatOp("cycle_todo", []int{0}, 2), "- DOING task"},
		{"cycle_todo_3", "- task\n", repeatOp("cycle_todo", []int{0}, 3), "- DONE task"},
		{"cycle_todo_4", "- task\n", repeatOp("cycle_todo", []int{0}, 4), "- task"},
		{"ops_apply_in_sequence", opTree,
			[]Op{{Op: "indent", At: []int{2}}, {Op: "move_up", At: []int{1, 2}}, {Op: "outdent", At: []int{1, 1}}},
			"- a\n- b\n\t- b1\n- c\n\t- b2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := applyText(t, c.doc, c.ops)
			if got != c.want {
				t.Fatalf("ops %+v\nwant: %q\ngot:  %q", c.ops, c.want, got)
			}
		})
	}
}

func repeatOp(op string, at []int, n int) []Op {
	ops := make([]Op, n)
	for i := range ops {
		ops[i] = Op{Op: op, At: at}
	}
	return ops
}
