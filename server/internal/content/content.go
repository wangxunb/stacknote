package content

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// HeadingLevel returns the levels (2, 3 or 4) of every <h2>/<h3>/<h4> in the
// given HTML, in document order. Only these three tags count as headings;
// <h1>/<h5>/<h6> are intentionally excluded because the sanitizer does not
// allow them and the editor never produces them.
//
// The order here is the contract used to bind user-chosen TOC entries to
// headings: heading index N in the UI always means "the (N+1)th heading in
// this order".
func HeadingLevel(htmlContent string) []int {
	context := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(htmlContent), context)
	if err != nil {
		return nil
	}
	levels := make([]int, 0, 16)
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "h2":
				levels = append(levels, 2)
			case "h3":
				levels = append(levels, 3)
			case "h4":
				levels = append(levels, 4)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	for _, node := range nodes {
		walk(node)
	}
	return levels
}

// DefaultTOCLevels guesses a sensible parent/child split for a tutorial that
// has no explicit TOC configuration yet: h2 becomes a parent, h3 a child, and
// h4 is left out. This keeps existing articles readable right after the
// upgrade without forcing the author to re-tune every heading.
func DefaultTOCLevels(htmlContent string) map[int]uint8 {
	levels := HeadingLevel(htmlContent)
	items := make(map[int]uint8, len(levels))
	for index, level := range levels {
		switch level {
		case 2:
			items[index] = 1
		case 3:
			items[index] = 2
		}
	}
	return items
}
