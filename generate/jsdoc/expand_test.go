package jsdoc

import (
	"slices"
	"strings"
	"testing"

	M "bennypowers.dev/cem/manifest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Inline assertions, not file goldens: every test here compares two
// in-memory parse results (single-line rewrite vs multi-line baseline) or
// a pure string→string transform. The table rows pair input with expected
// output; a file golden would only re-serialize what the row already states.

// TestExpandSingleLineJsdoc verifies the rewrite for #478 and, critically,
// that it preserves byte offsets of every tag relative to the original
// single-line comment. Sort keys downstream (M.Attribute/CssPart/Slot
// .StartByte, used by manifest/context.go and generate/classDeclarations.go
// comparators) are computed against the rewritten string; if offsets shift,
// manifest ordering changes and the workaround leaks outside its function.
func TestExpandSingleLineJsdoc(t *testing.T) {
	cases := []struct {
		name           string
		input          string
		want           string
		wantTagOffsets []int
	}{
		{
			name:           "tag only",
			input:          `/** @internal */`,
			want:           "/**\n@internal\n */",
			wantTagOffsets: []int{4},
		},
		{
			name:           "tag after description",
			input:          `/** Described. @internal */`,
			want:           "/** Described.\n@internal\n */",
			wantTagOffsets: []int{15},
		},
		{
			name:           "double space before tag preserves offset",
			input:          `/** a  @csspart alpha */`,
			want:           "/** a\n @csspart alpha\n */",
			wantTagOffsets: []int{7}, // ' ' collapsed to '\n', extra space kept as padding
		},
		{
			name:           "triple space before tag preserves offset",
			input:          `/** a   @csspart alpha */`,
			want:           "/** a\n  @csspart alpha\n */",
			wantTagOffsets: []int{8},
		},
		{
			name:           "tab before tag preserves offset",
			input:          "/** a\t@csspart alpha */",
			want:           "/** a\n@csspart alpha\n */",
			wantTagOffsets: []int{6},
		},
		{
			name:           "multiple tags all preserve offsets",
			input:          `/** a  @csspart one  @summary two */`,
			want:           "/** a\n @csspart one\n @summary two\n */",
			wantTagOffsets: []int{7, 21},
		},
		{
			name:  "multi-line comments untouched",
			input: "/**\n * @internal\n */",
			want:  "/**\n * @internal\n */",
		},
		{
			name:  "not a comment untouched",
			input: `/** @internal */ trailing`,
			want:  `/** @internal */ trailing`,
		},
		{
			name:  "empty comment untouched",
			input: `/**/`,
			want:  `/**/`,
		},
		{
			name:  "prose @scope/pkg path is not a tag",
			input: `/** Fixes @foo/bar issue */`,
			want:  "/** Fixes @foo/bar issue\n */",
		},
		{
			name:  "prose @user.domain mention is not a tag",
			input: `/** see alice@example.com for help */`,
			want:  "/** see alice@example.com for help\n */",
		},
		{
			// A real tag followed by a period trips the prose heuristic and
			// stays inline. The grammar parses that form as-is (see
			// parse_test.go), so not rewriting it is harmless; the offset is
			// still stable because the body is untouched.
			name:           "tag followed by period stays inline",
			input:          `/** @internal. Deprecated. */`,
			want:           "/** @internal. Deprecated.\n */",
			wantTagOffsets: []int{4},
		},
		{
			name:  "real tag after prose @mention still rewrites",
			input: `/** Fixes @foo/bar issue @internal */`,
			want:  "/** Fixes @foo/bar issue\n@internal\n */",
			// allTagOffsets reports every @word token; both the prose mention
			// and the real tag keep their original offsets.
			wantTagOffsets: []int{10, 25},
		},
		{
			name:  "@example body with @theme/dark stays intact",
			input: `/** @example const f = makeWidget(@theme/dark) */`,
			want:  "/**\n@example const f = makeWidget(@theme/dark)\n */",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got := expandSingleLineJsdoc(tt.input)
			assert.Equal(t, tt.want, got)
			if tt.wantTagOffsets == nil {
				return
			}
			offsets := allTagOffsets(got)
			assert.Equal(t, tt.wantTagOffsets, offsets,
				"tag offsets must match the original single-line comment so StartByte-derived sort keys stay stable")
		})
	}
}

// allTagOffsets returns the byte offset of each "@word" tag token in s.
func allTagOffsets(s string) []int {
	var offsets []int
	for i := 0; i < len(s); i++ {
		if s[i] == '@' && i+1 < len(s) && isTagWordByte(s[i+1]) {
			offsets = append(offsets, i)
		}
	}
	return offsets
}

func isTagWordByte(b byte) bool {
	return b == '_' ||
		('a' <= b && b <= 'z') ||
		('A' <= b && b <= 'Z') ||
		('0' <= b && b <= '9')
}

// sortCssParts mirrors the manifest comparator in
// generate/classDeclarations.go (SortStableFunc over CssParts by StartByte).
func sortCssParts(parts []M.CssPart) {
	slices.SortStableFunc(parts, func(a, b M.CssPart) int {
		return int(a.StartByte - b.StartByte)
	})
}

func cssPartNames(parts []M.CssPart) []string {
	names := make([]string, 0, len(parts))
	for _, p := range parts {
		names = append(names, p.Name)
	}
	return names
}

// TestParseForClassSingleLineMatchesMultiLine asserts the #478 rewrite is
// effectless outside expandSingleLineJsdoc: parsing a single-line comment
// and its multi-line equivalent must yield identical CssPart content and
// identical StartByte sort order. Each table row is a fixture pair.
func TestParseForClassSingleLineMatchesMultiLine(t *testing.T) {
	tests := []struct {
		name       string
		singleLine string
		multiLine  string
		// wantOffsets are the byte offsets of the tags within the ORIGINAL
		// singleLine string, in sorted order. The rewritten parse must
		// report these exact offsets -- locations per the original doc.
		wantOffsets []uint
	}{
		{
			name:        "tag only",
			singleLine:  `/** @csspart alpha */`,
			multiLine:   "/**\n * @csspart alpha\n */",
			wantOffsets: []uint{4},
		},
		{
			name:        "tag after description",
			singleLine:  `/** Described. @csspart alpha */`,
			multiLine:   "/**\n * Described.\n * @csspart alpha\n */",
			wantOffsets: []uint{15},
		},
		{
			name:        "double space before tag",
			singleLine:  `/** Desc.  @csspart alpha */`,
			multiLine:   "/**\n * Desc.\n * @csspart alpha\n */",
			wantOffsets: []uint{11},
		},
		{
			name:        "tab before tag",
			singleLine:  "/** Desc.\t@csspart alpha */",
			multiLine:   "/**\n * Desc.\n * @csspart alpha\n */",
			wantOffsets: []uint{10},
		},
		{
			name:        "multiple tags",
			singleLine:  `/** Desc. @csspart alpha @csspart beta */`,
			multiLine:   "/**\n * Desc.\n * @csspart alpha\n * @csspart beta\n */",
			wantOffsets: []uint{10, 25},
		},
		{
			name:        "multiple tags with multi-space runs",
			singleLine:  `/** Desc.  @csspart alpha   @csspart beta */`,
			multiLine:   "/**\n * Desc.\n * @csspart alpha\n * @csspart beta\n */",
			wantOffsets: []uint{11, 28},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			qm := newTestQueryManager(t)

			singleInfo, err := parseForClass(tt.singleLine, qm)
			require.NoError(t, err)
			multiInfo, err := parseForClass(tt.multiLine, qm)
			require.NoError(t, err)

			single := append([]M.CssPart(nil), singleInfo.CssParts...)
			multi := append([]M.CssPart(nil), multiInfo.CssParts...)
			sortCssParts(single)
			sortCssParts(multi)

			// Same manifest-visible ordering and content across forms.
			assert.Equal(t, cssPartNames(multi), cssPartNames(single))
			for i := range single {
				assert.Equal(t, multi[i].Name, single[i].Name)
				assert.Equal(t, multi[i].Description, single[i].Description)
				assert.Equal(t, multi[i].Summary, single[i].Summary)
			}
			// Sort keys must match the ORIGINAL single-line string so
			// manifest ordering is derived from the original document.
			gotOffsets := make([]uint, 0, len(single))
			for _, p := range single {
				gotOffsets = append(gotOffsets, p.StartByte)
			}
			assert.Equal(t, tt.wantOffsets, gotOffsets)
			// And each offset really points at its tag in the original.
			for i := range single {
				at := tt.singleLine[tt.wantOffsets[i]:]
				assert.True(t, strings.HasPrefix(at, "@"),
					"offset %d in original %q does not point at a tag", tt.wantOffsets[i], tt.singleLine)
			}
		})
	}
}

// TestMultipleSingleLineJsdocCommentsSortEquivalence parses a sequence of
// single-line comments the way the real pipeline does (each member's doc
// comment extracted independently via jsdoc.ExtractFromNode), merges the
// jsdoc-only CssParts as generate/jsdoc/apply.go does, applies the
// manifest's StartByte sort, and compares against the same flow fed with
// multi-line equivalents. This is the cross-comment ordering guarantee:
// the rewrite must not reorder parts that came from different members.
func TestMultipleSingleLineJsdocCommentsSortEquivalence(t *testing.T) {
	tests := []struct {
		name string
		// cssPartName is the part's name as it must appear in the manifest;
		// stated explicitly so a new wantOffset row can't silently derive a
		// wrong name by parsing singleLine.
		cssPartName string
		singleLine  string
		multiLine   string
		wantOffset  uint
	}{
		{
			name:       "single-space run",
			singleLine: `/** Alpha */`,
			multiLine:  "/**\n * Alpha\n */",
		},
		{
			name:        "double-space run",
			cssPartName: "beta-part",
			singleLine:  `/** Beta  @csspart beta-part */`,
			multiLine:   "/**\n * Beta\n * @csspart beta-part\n */",
			wantOffset:  10,
		},
		{
			name:        "triple-space run",
			cssPartName: "gamma-part",
			singleLine:  `/** Gamma   @csspart gamma-part */`,
			multiLine:   "/**\n * Gamma\n * @csspart gamma-part\n */",
			wantOffset:  12,
		},
		{
			name:        "tab run",
			cssPartName: "delta-part",
			singleLine:  "/** Delta\t@csspart delta-part */",
			multiLine:   "/**\n * Delta\n * @csspart delta-part\n */",
			wantOffset:  10,
		},
		{
			name:        "description plus tag",
			cssPartName: "epsilon-part",
			singleLine:  `/** Epsilon. @csspart epsilon-part */`,
			multiLine:   "/**\n * Epsilon.\n * @csspart epsilon-part\n */",
			wantOffset:  13,
		},
	}

	qm := newTestQueryManager(t)

	collect := func(useSingleLine bool) []M.CssPart {
		var parts []M.CssPart
		for _, c := range tests {
			text := c.multiLine
			if useSingleLine {
				text = c.singleLine
			}
			info, err := parseForClass(text, qm)
			require.NoError(t, err)
			parts = append(parts, info.CssParts...)
		}
		return parts
	}

	single := collect(true)
	multi := collect(false)
	require.NotEmpty(t, single, "fixture comments must produce CssParts")
	sortCssParts(single)
	sortCssParts(multi)

	// Same parts extracted in both forms (content equivalence). Order
	// across DIFFERENT comment forms is not comparable: comment-local
	// StartByte offsets legitimately differ between two distinct source
	// texts. The invariant is that each part's offset equals its position
	// in the ORIGINAL comment it was parsed from.
	assert.ElementsMatch(t, cssPartNames(multi), cssPartNames(single))

	byName := make(map[string]uint, len(tests))
	for _, c := range tests {
		if c.wantOffset > 0 {
			require.NotEmpty(t, c.cssPartName, "row with wantOffset must state cssPartName")
			byName[c.cssPartName] = c.wantOffset
		}
	}
	for _, p := range single {
		want, ok := byName[p.Name]
		if !ok {
			continue
		}
		assert.Equal(t, want, p.StartByte,
			"StartByte for %q must be its offset in the original comment", p.Name)
	}

	// Sorted order of single-line parts must equal the order produced by
	// sorting the original offsets directly -- no reordering by the rewrite.
	// Build expected in fixture order, not map order: beta-part and
	// delta-part tie at StartByte 10, and stable sort resolves ties by
	// input order, so map iteration would make the comparison flaky.
	gotOrder := cssPartNames(single)
	expected := make([]M.CssPart, 0, len(byName))
	for _, c := range tests {
		if c.wantOffset > 0 {
			expected = append(expected, M.CssPart{FullyQualified: M.FullyQualified{Name: c.cssPartName}, StartByte: c.wantOffset})
		}
	}
	sortCssParts(expected)
	assert.Equal(t, cssPartNames(expected), gotOrder,
		"sorted order must match sorting the original-comment offsets")
}

// TestExpandSingleLineJsdocByteLength documents the offset-preservation
// invariant directly: for tag-bearing comments the rewritten form must be
// the same byte length as the input except for the closing " */" tail, so
// every tag StartByte is bit-identical to the original comment's.
func TestExpandSingleLineJsdocByteLength(t *testing.T) {
	inputs := []string{
		`/** @internal */`,
		`/** Described. @internal */`,
		`/** a  @csspart alpha */`,
		`/** a   @csspart alpha */`,
		"/** a\t@csspart alpha */",
		`/** a  @csspart one  @summary two */`,
	}
	for _, input := range inputs {
		got := expandSingleLineJsdoc(input)
		// Find where the rewritten form first diverges from the input;
		// everything before the first inserted newline must be a prefix
		// of the input (offsets of early tags unchanged).
		newline := strings.IndexByte(got, '\n')
		require.Greater(t, newline, 0)
		assert.True(t, strings.HasPrefix(input, got[:newline]),
			"rewrite changed bytes before the first tag newline: %q -> %q", input, got)
		// Net byte change is exactly +1: the body keeps its length (each
		// whitespace run becomes `\n` + padding), and the closing ` */` tail
		// (3 bytes) becomes `\n */` (4 bytes).
		assert.Len(t, got, len(input)+1,
			"byte length must change only at the closing tail: %q -> %q", input, got)
		// And every tag offset in the output must exist in the input.
		for _, off := range allTagOffsets(got) {
			assert.Less(t, off, len(input))
			assert.Equal(t, input[off:off+2], got[off:off+2],
				"tag at offset %d differs between %q and %q", off, input, got)
		}
	}
}
