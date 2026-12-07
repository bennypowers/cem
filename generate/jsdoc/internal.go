package jsdoc

import (
	"fmt"
	"regexp"
	"strings"
)

func stripTrailingSplat(str string) string {
	return regexp.MustCompile(` *\*$`).ReplaceAllString(str, "")
}

// tagStartInLineRe matches a run of spaces/tabs preceding a JSDoc tag
// (@name), so it can be replaced with a newline that puts the tag at the
// start of a line (#478). The tag name is greedy over word chars and
// hyphens; prose @mentions (@scope/pkg, @user.example.com) are rejected
// separately by expandSingleLineJsdoc based on the byte after the name.
var tagStartInLineRe = regexp.MustCompile(`[ \t]+(@[\w][\w-]*)`)

// expandSingleLineJsdoc rewrites a single-line JSDoc comment (`/** ... */`
// with no interior newline) into multi-line form:
//   - mid-line tags (`/** Described. @internal */`) are moved to their own
//     line, because the grammar's description token swallows `@tag` text
//     that follows other text on the same line;
//   - a newline is inserted before the closing `*/`, because the grammar's
//     `_end` rule expects a bare `/` and cannot consume the `*` of `*/`
//     when it is not skipped as a leading star on a fresh line. Without
//     this, a comment ending in a tag (`/** @internal */`) fails to parse
//     entirely (#478).
//
// The rewrite preserves byte length of the comment body: each whitespace
// run before a tag becomes `\n` plus one padding byte taken from the
// original run, so a tab-padded run pads with a tab.
// Tag StartByte offsets are captured against this rewritten string and used
// as manifest sort keys (M.Attribute/CssPart/Slot.StartByte), so any shift
// would reorder manifest output -- the rewrite must be effectless outside
// this function.
//
// Multi-line comments already work: the grammar's extras rule skips leading
// `*` characters at the start of a line, absorbing the `*` of the closing
// `*/` before the final `/`.
//
// Upstream tracking: tree-sitter/tree-sitter-jsdoc#34 (bug),
// tree-sitter/tree-sitter-jsdoc#35 (proposed fix). Remove this workaround
// once the grammar ships the fix.
func expandSingleLineJsdoc(jsdoc string) string {
	// len(jsdoc) <= 4: the shortest well-formed comments are /**/ (4) and
	// /***/ (5); /**/ has no body, /***/ expands harmlessly to "/**\n */".
	if strings.Contains(jsdoc, "\n") || len(jsdoc) <= 4 || !strings.HasSuffix(jsdoc, "*/") {
		return jsdoc
	}
	body := jsdoc[:len(jsdoc)-2]
	// Replace each whitespace run before a tag with `\n` plus one padding
	// byte taken from the original run, keeping total byte length
	// unchanged; tag StartByte offsets are manifest sort keys (see doc
	// comment above).
	out := new(strings.Builder)
	last := 0
	for _, m := range tagStartInLineRe.FindAllStringSubmatchIndex(body, -1) {
		wsStart, tagStart, tagEnd := m[0], m[2], m[3]
		// Prose @mentions are not tags: @scope/pkg paths and email-ish
		// @user.domain must stay description text. The tag name pattern
		// already excludes word chars and hyphens after the name (greedy),
		// so only '/' and '.' remain to reject.
		if tagEnd < len(body) && (body[tagEnd] == '/' || body[tagEnd] == '.') {
			continue
		}
		ws := body[wsStart:tagStart]
		out.WriteString(body[last:wsStart])
		out.WriteByte('\n')
		out.WriteString(ws[:len(ws)-1]) // preserve length
		out.WriteString(body[tagStart:tagEnd])
		last = tagEnd
	}
	out.WriteString(body[last:])
	return strings.TrimRight(out.String(), " \t") + "\n */"
}

func normalizeJsdocLines(str string) string {
	re := regexp.MustCompile(`(?m)^[ \t]*\*[ \t]*`)
	new := re.ReplaceAllString(str, "")
	return stripTrailingSplat(new)
}

func findNamedMatches(
	regex *regexp.Regexp,
	str string,
	includeNotMatchedOptional bool,
) map[string]string {
	match := regex.FindStringSubmatchIndex(str)
	if match == nil {
		return nil
	}
	subexpNames := regex.SubexpNames()
	results := make(map[string]string)
	for i, name := range (subexpNames)[1:] {
		startIndex := match[i*2+2]
		endIndex := match[i*2+3]
		if startIndex == -1 || endIndex == -1 {
			if includeNotMatchedOptional {
				results[name] = ""
			}
			continue
		}
		results[name] = str[startIndex:endIndex]
	}
	return results
}

// extractExplicitCaption finds <caption>...</caption> tags in the content
// and returns the caption text and the remaining code.
// If no caption tag is found, returns empty caption and original content.
func extractExplicitCaption(content string) (caption, code string) {
	re := regexp.MustCompile(`(?s)<caption>(.*?)</caption>(.*)`)

	if re.MatchString(content) {
		submatch := re.FindStringSubmatch(content)
		if len(submatch) >= 3 {
			return strings.TrimSpace(submatch[1]), strings.TrimSpace(submatch[2])
		}
	}

	return "", content
}

// extractImplicitCaption detects "text\n```" pattern where text before
// the first fenced code block becomes the caption.
// Returns empty caption if code block is on first line or no code block found.
func extractImplicitCaption(content string) (caption, code string) {
	lines := strings.Split(strings.TrimSpace(content), "\n")

	// Find first fenced code block
	fenceIndex := -1
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenceIndex = i
			break
		}
	}

	if fenceIndex == -1 {
		return "", content // No code block
	}

	if fenceIndex == 0 {
		return "", content // Code block on first line - no caption
	}

	// Everything before fence is caption, preserve newlines
	caption = strings.Join(lines[:fenceIndex], "\n")
	code = strings.Join(lines[fenceIndex:], "\n")

	return strings.TrimSpace(caption), code
}

// formatFigure wraps code in <figure>/<figcaption> HTML elements
func formatFigure(caption, code string) string {
	return fmt.Sprintf("<figure>\n<figcaption>%s</figcaption>\n\n%s\n</figure>", caption, code)
}

// appendExample appends an example to a description string with proper spacing
func appendExample(currentDescription, example string) string {
	if currentDescription != "" {
		return currentDescription + "\n\n" + example
	}
	return example
}

// handleExampleTag processes an @example tag and appends it to the current description
func handleExampleTag(currentDescription, tagName, content string) string {
	info := tagInfo{
		Tag:         tagName,
		Description: content,
	}
	example := info.toExample()
	return appendExample(currentDescription, example)
}
