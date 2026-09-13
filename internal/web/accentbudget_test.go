package web

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// THE ACCENT'S BUDGET (TOR-238), held by the stylesheet rather than by a
// comment.
//
// --accent has meant "this is live or this is where you are - nothing
// decorative wears it" since TOR-113, and for eleven releases nothing counted.
// When TOR-233 finally did, the page carried nine kinds of accent object and a
// heading with no state held 62% of the accent painted. docs/front-end.md had
// set the standard - "four accent objects in one view" - and applied it only
// to a patch that never shipped. A rule nobody counts is a rule that erodes
// one reasonable-looking exception at a time, which is exactly what happened,
// so this is the count.
//
// WHAT IT READS: every rule in the served stylesheets, outside :root, whose
// declarations name the accent at full strength or dimmed - var(--accent),
// var(--accent-dim), or one of the two glows that are the accent's own rgba
// (--glow, --stroke-glow).
//
// WHAT IT DOES NOT COUNT, each for a stated reason rather than for
// convenience:
//
//   - HOVER, FOCUS, ACTIVE AND DRAG. The pointer and the ring ARE where you
//     are, which is the accent's own second meaning, and there is never more
//     than one of either on screen. intake.css has said "Focus is where the
//     accent belongs" since before this budget existed. A selector is exempt
//     only when EVERY comma-separated part of it is such a state, so a resting
//     selector cannot hide in a list beside a :hover one.
//   - OTHER VIEWS. The lightbox and the compare dialog are overlays drawn over
//     the page, each its own view with its own count; the drop overlay exists
//     only while a file is dragged over the window. The budget is per view.
//   - --rule-lit, the row separator in the accent's hue at .22 alpha
//     (TOR-231). A separate token with its own recorded reason, and not the
//     accent: nothing in the census that set this budget counted a 1px
//     translucent rule as an accent object, and counting it here would be a
//     different standard from the one the number came from.
//
// A FIFTH WEARER FAILS THIS, and the fix is a decision rather than an entry in
// the list below: tokens.css's --accent comment says what adding one costs,
// which is demoting one of the four.
func TestTheAccentKeepsToItsBudgetOfFour(t *testing.T) {
	// The four objects, and the selectors that draw each. An object may take
	// more than one selector (a running and a replaying badge are one object
	// saying one thing); the budget is on objects.
	budget := map[string][]string{
		"the open run row (where you are)":             {`.run-row[data-expanded="true"]`},
		"the detail's rail (where you are, continued)": {`.run-detail-cell`},
		"the event stream's status (live)":             {`.status[data-state="live"]`},
		"a running run's badge (live)":                 {`.run-badge[data-state="running"]`, `.run-badge[data-state="replaying"]`},
	}
	if len(budget) > 4 {
		t.Fatalf("the budget itself lists %d objects; docs/front-end.md's standard is four", len(budget))
	}
	objectOf := map[string]string{}
	for object, selectors := range budget {
		for _, sel := range selectors {
			objectOf[sel] = object
		}
	}

	wears := regexp.MustCompile(`var\(--(accent|accent-dim|glow|stroke-glow)\)`)
	transient := regexp.MustCompile(`:(hover|focus|focus-visible|focus-within|active)\b|\.dragging\b`)
	otherView := []string{".lightbox", ".compare", ".drop-overlay"}

	var unbudgeted []string
	seen := map[string]bool{}
	for _, rule := range nestedRules(stylesheet(t)) {
		if !wears.MatchString(rule.body) {
			continue
		}
		parts := strings.Split(rule.selector, ",")
		resting := parts[:0:0]
		for _, part := range parts {
			part = strings.Join(strings.Fields(part), " ")
			if transient.MatchString(part) {
				continue
			}
			isOther := false
			for _, prefix := range otherView {
				if strings.HasPrefix(part, prefix) {
					isOther = true
				}
			}
			if isOther {
				continue
			}
			resting = append(resting, part)
		}
		for _, part := range resting {
			if object, ok := objectOf[part]; ok {
				seen[object] = true
				continue
			}
			unbudgeted = append(unbudgeted, part+"  { "+strings.Join(wears.FindAllString(rule.body, -1), ", ")+" }")
		}
	}

	if len(unbudgeted) > 0 {
		sort.Strings(unbudgeted)
		t.Errorf("%d resting rule(s) wear the accent outside its budget of four "+
			"(tokens.css, --accent's comment; docs/front-end.md, TOR-238). The accent "+
			"means \"this is live or this is where you are\" - either demote this, or "+
			"demote one of the four and say why:\n  %s",
			len(unbudgeted), strings.Join(unbudgeted, "\n  "))
	}

	// The other direction, so the list cannot rot into a description of a page
	// that no longer exists: every budgeted object must still be drawn.
	var missing []string
	for object := range budget {
		if !seen[object] {
			missing = append(missing, object)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Errorf("budgeted accent object(s) no longer wear the accent in any rule - "+
			"update the budget rather than leave it describing a page that is gone:\n  %s",
			strings.Join(missing, "\n  "))
	}
}

// nestedRules splits comment-stripped CSS into style rules by brace depth, and
// is not splitRules (columns_test.go) on purpose. That one is flat by design,
// which is right for what it guards but wrong for a budget: this stylesheet
// does carry @media blocks (width queries, which TOR-126 permits - it forbids
// only a theme query), and a flat split files a rule written inside one under
// the at-rule's own name, where a guard that skips at-rules would never see it.
// A fifth accent wearer tucked inside a breakpoint is still a fifth wearer.
//
// So the at-rule itself and the :root token rule are skipped, and every style
// rule at any depth inside them is kept.
func nestedRules(css string) []styleRule {
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	type open struct {
		selector  string
		bodyStart int
	}
	var stack []open
	var out []styleRule
	textStart := 0
	for i := 0; i < len(css); i++ {
		switch css[i] {
		case '{':
			stack = append(stack, open{selector: strings.TrimSpace(css[textStart:i]), bodyStart: i + 1})
			textStart = i + 1
		case '}':
			textStart = i + 1
			if len(stack) == 0 {
				continue
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if strings.HasPrefix(top.selector, "@") || strings.HasPrefix(top.selector, ":root") {
				continue
			}
			out = append(out, styleRule{selector: top.selector, body: css[top.bodyStart:i]})
		}
	}
	return out
}
