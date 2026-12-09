package parser

import "strings"

const (
	overviewTitle       = "Overview"
	overviewLevel       = 1
	maxHeadingLevel     = 6
	maxFenceIndent      = 3
	minFenceLength      = 3
	breadcrumbSeparator = " > "
	tokenDivisor        = 4
)

// EstimateTokens reports the parser's token heuristic for content: one token
// per tokenDivisor (4) bytes. It is the single source of the token estimate
// so storage, reports, and MCP responses stay consistent; empty content
// estimates to zero.
func EstimateTokens(content string) int {
	return len(content) / tokenDivisor
}

// heading is one entry of the nesting stack maintained while scanning.
type heading struct {
	level int
	title string
}

// codeFence describes an open fenced block. It stays open until a line with
// the same marker character and a run at least as long appears.
type codeFence struct {
	char     byte
	length   int
	openLine int
}

// sectionBuilder accumulates the lines of the section currently being scanned.
type sectionBuilder struct {
	headingLevel int
	depth        int
	title        string
	breadcrumb   string
	lines        []string
}

func (b *sectionBuilder) append(line string) {
	b.lines = append(b.lines, line)
}

// finalize renders the accumulated lines into a section. Content is trimmed
// of newlines only: stripping other whitespace would destroy meaningful
// boundaries such as the indentation of an indented code block.
func (b *sectionBuilder) finalize(sortOrder *int) ParsedSection {
	content := strings.Trim(strings.Join(b.lines, "\n"), "\n")
	section := ParsedSection{
		Title:         b.title,
		Breadcrumb:    b.breadcrumb,
		HeadingLevel:  b.headingLevel,
		Depth:         b.depth,
		Content:       content,
		TokenEstimate: EstimateTokens(content),
		SortOrder:     *sortOrder,
	}
	*sortOrder++
	return section
}

// scanResult carries the sections in document order plus the state that
// validation needs: a fenced block still open at end of input.
type scanResult struct {
	sections []ParsedSection
	unclosed *codeFence
}

// scanBody walks the document body line by line. Fenced blocks are consumed
// verbatim, ATX headings outside fences split sections, and every other line
// accumulates into the current section. Prose before the first heading
// becomes the Overview section. lineOffset maps body lines back to document
// line numbers for validation messages.
func scanBody(body string, lineOffset int) scanResult {
	var result scanResult
	var stack []heading
	var current *sectionBuilder
	var open *codeFence
	sortOrder := 0

	for i, line := range splitLines(body) {
		lineNumber := lineOffset + i

		if open != nil {
			if closesFence(line, open) {
				open = nil
			}
			current.append(line)
			continue
		}
		if char, length, ok := parseFenceOpen(line); ok {
			current = startOverviewIfNeeded(current, line)
			current.append(line)
			open = &codeFence{char: char, length: length, openLine: lineNumber}
			continue
		}
		if level, title, ok := parseHeading(line); ok {
			if current != nil {
				result.sections = append(result.sections, current.finalize(&sortOrder))
			}
			stack = pushHeading(stack, level, title)
			// The stack already normalizes skipped levels, so its length is
			// the actual nesting depth of the new heading.
			current = &sectionBuilder{
				headingLevel: level,
				depth:        len(stack),
				title:        title,
				breadcrumb:   buildBreadcrumb(stack),
			}
			continue
		}
		current = startOverviewIfNeeded(current, line)
		if current != nil {
			current.append(line)
		}
	}

	if current != nil {
		result.sections = append(result.sections, current.finalize(&sortOrder))
	}
	result.unclosed = open
	return result
}

// startOverviewIfNeeded lazily opens the Overview section at the first
// non-blank line before any heading; leading blank lines are skipped.
func startOverviewIfNeeded(current *sectionBuilder, line string) *sectionBuilder {
	if current != nil {
		return current
	}
	if isBlank(line) {
		return nil
	}
	return newOverview()
}

func newOverview() *sectionBuilder {
	// Leading prose sits at the tree root: level 1, depth 1.
	return &sectionBuilder{
		headingLevel: overviewLevel,
		depth:        1,
		title:        overviewTitle,
		breadcrumb:   overviewTitle,
	}
}

// pushHeading pops entries with level >= the incoming heading so that a new
// heading always nests under the nearest preceding shallower heading.
func pushHeading(stack []heading, level int, title string) []heading {
	for len(stack) > 0 && stack[len(stack)-1].level >= level {
		stack = stack[:len(stack)-1]
	}
	return append(stack, heading{level: level, title: title})
}

func buildBreadcrumb(stack []heading) string {
	titles := make([]string, len(stack))
	for i, h := range stack {
		titles[i] = h.title
	}
	return strings.Join(titles, breadcrumbSeparator)
}

// parseHeading recognizes ATX headings `#`–`######`. A hash run must be
// followed by whitespace, so constructs like "#hashtag" stay plain content.
func parseHeading(line string) (int, string, bool) {
	indent := leadingSpaceCount(line)
	if indent > maxFenceIndent {
		return 0, "", false
	}
	rest := line[indent:]

	level := 0
	for level < len(rest) && rest[level] == '#' {
		level++
	}
	if level == 0 || level > maxHeadingLevel {
		return 0, "", false
	}
	if level < len(rest) && rest[level] != ' ' && rest[level] != '\t' {
		return 0, "", false
	}
	title := strings.Trim(rest[level:], " \t")
	return level, stripClosingSequence(title), true
}

// stripClosingSequence removes an optional trailing " ###" closer while
// keeping hashes that belong to the title text, as in "C#".
func stripClosingSequence(title string) string {
	if title == "" {
		return ""
	}
	end := len(title)
	for end > 0 && title[end-1] == '#' {
		end--
	}
	if end == len(title) {
		return title
	}
	if end == 0 {
		return ""
	}
	if spacer := title[end-1]; spacer != ' ' && spacer != '\t' {
		return title
	}
	return strings.TrimRight(title[:end-1], " \t")
}

// parseFenceOpen recognizes opening fence lines: at most three leading
// spaces, a run of at least three backticks or tildes, and an optional info
// string. Backtick info strings may not contain a backtick.
func parseFenceOpen(line string) (byte, int, bool) {
	indent := leadingSpaceCount(line)
	if indent > maxFenceIndent {
		return 0, 0, false
	}
	rest := line[indent:]
	if len(rest) < minFenceLength {
		return 0, 0, false
	}

	char := rest[0]
	if char != '`' && char != '~' {
		return 0, 0, false
	}
	length := 0
	for length < len(rest) && rest[length] == char {
		length++
	}
	if length < minFenceLength {
		return 0, 0, false
	}
	if char == '`' && strings.Contains(rest[length:], "`") {
		return 0, 0, false
	}
	return char, length, true
}

// closesFence reports whether line terminates the open fenced block: same
// marker character, a run at least as long as the opening one, and nothing
// but spaces or tabs after it.
func closesFence(line string, fence *codeFence) bool {
	indent := leadingSpaceCount(line)
	if indent > maxFenceIndent {
		return false
	}
	rest := line[indent:]

	length := 0
	for length < len(rest) && rest[length] == fence.char {
		length++
	}
	if length < fence.length {
		return false
	}
	return strings.TrimLeft(rest[length:], " \t") == ""
}

func leadingSpaceCount(line string) int {
	count := 0
	for count < len(line) && line[count] == ' ' {
		count++
	}
	return count
}

func isBlank(line string) bool {
	return strings.TrimSpace(line) == ""
}

// splitLines splits into lines without terminators, tolerating CRLF input
// and a single trailing newline.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines
}
