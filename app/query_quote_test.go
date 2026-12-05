package main

import (
	"testing"
)

// Known limit 9: a live query's value may be quoted, to hold a pipe.
func TestAQuotedQueryValueHoldsAPipe(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Note.md":  "- Supertag fields\n  supertag-template:: true\n\t- Topic:\n",
		"pages/Notes.md": "- one #Note\n\t- Topic: A | B\n- two #Note\n\t- Topic: A\n",
		"pages/Q.md":     "- #Note | Topic = \"A | B\" | sort Topic desc\n",
	})
	h.tt.Frame()
	q, ok := parseSupertagQuery(`#Note | Topic = "A | B" | sort Topic desc`)
	if !ok || !q.valid || q.value != "A | B" || q.sort != "Topic" || !q.desc {
		t.Fatalf("%+v", q)
	}
	res := h.a.querySupertags(q)
	if len(res) != 1 || firstLine(res[0].b.Content) != "one #Note" {
		t.Fatalf("results %d", len(res))
	}
	// Sorting from a heading keeps the quoted condition whole.
	if got := queryLine(`#Note | Topic = "A | B" | sort Topic desc`, tableView{Group: "Topic"}); got != `#Note | Topic = "A | B" | group Topic` {
		t.Fatalf("%q", got)
	}
	// A quote left open, or text after the closing one, is the query's error.
	for _, bad := range []string{`#Note | Topic = "A | B`, `#Note | Topic = "A" B`} {
		if q, _ := parseSupertagQuery(bad); q.valid {
			t.Fatalf("%s read as %+v", bad, q)
		}
	}
	// Unquoted, as before: a quote inside a value is text.
	for in, want := range map[string]string{`#Note | Topic = A`: "A", `#Note | Topic = 5" screen | sort Topic`: `5" screen`} {
		if q, _ := parseSupertagQuery(in); !q.valid || q.value != want {
			t.Fatalf("%s: %+v", in, q)
		}
	}
}

// C17: a quote opens a quoted value only as the value's first character;
// an "=" inside the value does not make the quote after it one.
func TestAQuoteInsideAValueIsText(t *testing.T) {
	for in, want := range map[string]string{
		`#Note | Topic = x="y`:                `x="y`,
		`#Note | Topic = a=b "c | sort Topic`: `a=b "c`,
		`#Note | Topic =  "A | B"`:            "A | B",
	} {
		if q, _ := parseSupertagQuery(in); !q.valid || q.value != want {
			t.Fatalf("%s: %+v", in, q)
		}
	}
}
