package store

import "testing"

func TestRebindLexerAware(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "plain_placeholders",
			in:   "SELECT * FROM t WHERE a = ? AND b = ?",
			want: "SELECT * FROM t WHERE a = $1 AND b = $2",
		},
		{
			name: "skips_single_quoted_and_escaped_quotes",
			in:   "SELECT 'what?''s up?' FROM t WHERE note = ? AND x = '?'",
			want: "SELECT 'what?''s up?' FROM t WHERE note = $1 AND x = '?'",
		},
		{
			name: "skips_double_quoted_identifier",
			in:   `SELECT "col?" FROM t WHERE "a""?" = ?`,
			want: `SELECT "col?" FROM t WHERE "a""?" = $1`,
		},
		{
			name: "skips_line_and_nested_block_comments",
			in:   "SELECT ? -- ignore?\n /* outer ? /* inner ? */ still comment ? */ FROM t WHERE id = ?",
			want: "SELECT $1 -- ignore?\n /* outer ? /* inner ? */ still comment ? */ FROM t WHERE id = $2",
		},
		{
			name: "skips_dollar_quoted_literal",
			in:   "SELECT $$hello ?$$, $tag$world ?$tag$ FROM t WHERE a = ?",
			want: "SELECT $$hello ?$$, $tag$world ?$tag$ FROM t WHERE a = $1",
		},
		{
			name: "preserves_escaped_jsonb_question_operator",
			in:   "SELECT * FROM logs WHERE detail ?? ? AND id = ?",
			want: "SELECT * FROM logs WHERE detail ? $1 AND id = $2",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rebind(tc.in); got != tc.want {
				t.Fatalf("rebind(%q)\n got: %q\nwant: %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestEscapeLikePattern(t *testing.T) {
	got := escapeLikePattern(`100%_a\b`)
	want := `100\%\_a\\b`
	if got != want {
		t.Fatalf("escapeLikePattern: got %q, want %q", got, want)
	}
}
