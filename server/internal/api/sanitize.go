package api

import (
	"bytes"
	"errors"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const maxContentBytes = 2 << 20

const (
	maxContentDepth = 80
	maxContentNodes = 50000
)

var (
	errContentTooLarge = errors.New("content is too large")
	errContentTooDeep  = errors.New("content nesting is too deep")
	errTooManyNodes    = errors.New("content has too many nodes")
	imagePathPattern   = regexp.MustCompile(`^/media/images/[0-9]{4}/[0-9]{2}/[a-f0-9]{32}-[0-9]+\.(jpg|png)$`)
	anchorPattern      = regexp.MustCompile(`^#[A-Za-z0-9_-]{1,80}$`)
)

var allowedTags = map[string]struct{}{
	"p": {}, "div": {}, "br": {}, "hr": {},
	"h2": {}, "h3": {}, "h4": {},
	"strong": {}, "b": {}, "em": {}, "i": {}, "u": {}, "s": {}, "mark": {}, "span": {},
	"ul": {}, "ol": {}, "li": {},
	"blockquote": {}, "pre": {}, "code": {},
	"a": {}, "img": {}, "figure": {}, "figcaption": {},
	"table": {}, "thead": {}, "tbody": {}, "tr": {}, "th": {}, "td": {},
}

var droppedTags = map[string]struct{}{
	"script": {}, "style": {}, "iframe": {}, "object": {}, "embed": {}, "form": {},
	"input": {}, "textarea": {}, "button": {}, "select": {}, "option": {},
	"svg": {}, "math": {}, "template": {}, "noscript": {}, "link": {}, "meta": {},
	"video": {}, "audio": {}, "source": {}, "track": {}, "canvas": {},
}

var allowedClasses = map[string]struct{}{
	"text-sm": {}, "text-md": {}, "text-lg": {}, "text-xl": {},
	"font-medium": {}, "font-semibold": {}, "font-bold": {},
	"text-left": {}, "text-center": {}, "text-right": {},
	"article-note": {}, "verification-box": {}, "callout-warn": {}, "image-caption": {},
}

type sanitizer struct {
	nodes     int
	truncated bool
}

func SanitizeContent(input string) (string, error) {
	if len(input) > maxContentBytes {
		return "", errContentTooLarge
	}
	context := &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := xhtml.ParseFragment(strings.NewReader(input), context)
	if err != nil {
		return "", err
	}
	s := &sanitizer{}
	out := make([]*xhtml.Node, 0, len(nodes))
	for _, node := range nodes {
		cleaned := s.cleanNode(node, 0)
		out = append(out, cleaned...)
	}
	if s.truncated {
		return "", errContentTooDeep
	}
	var buf bytes.Buffer
	for _, node := range out {
		if err := xhtml.Render(&buf, node); err != nil {
			return "", err
		}
	}
	return buf.String(), nil
}

func (s *sanitizer) cleanNode(node *xhtml.Node, depth int) []*xhtml.Node {
	if node == nil {
		return nil
	}
	// 超出嵌套或节点上限时必须报错，而不是静默丢内容：
	// 静默丢弃会让管理员在毫无提示的情况下保存出一篇缺段的教程。
	if depth > maxContentDepth {
		s.truncated = true
		return nil
	}
	s.nodes++
	if s.nodes > maxContentNodes {
		s.truncated = true
		return nil
	}
	switch node.Type {
	case xhtml.TextNode:
		return []*xhtml.Node{{Type: xhtml.TextNode, Data: node.Data}}
	case xhtml.CommentNode, xhtml.DoctypeNode:
		return nil
	case xhtml.ElementNode:
		name := strings.ToLower(node.Data)
		if _, drop := droppedTags[name]; drop {
			return nil
		}
		if name == "font" {
			node.Data = "span"
			node.DataAtom = atom.Span
			name = "span"
			if cls := fontSizeClass(attrValue(node, "size")); cls != "" {
				node.Attr = []xhtml.Attribute{{Key: "class", Val: cls}}
			} else {
				node.Attr = nil
			}
		}
		if name == "img" {
			if !s.validImage(node) {
				return nil
			}
		}
		if _, allowed := allowedTags[name]; !allowed {
			children := make([]*xhtml.Node, 0)
			for child := node.FirstChild; child != nil; {
				next := child.NextSibling
				cleaned := s.cleanNode(child, depth+1)
				for _, replacement := range cleaned {
					detachNode(replacement)
					children = append(children, replacement)
				}
				child = next
			}
			return children
		}
		s.cleanAttributes(node, name)
		for child := node.FirstChild; child != nil; {
			next := child.NextSibling
			cleaned := s.cleanNode(child, depth+1)
			node.RemoveChild(child)
			for _, replacement := range cleaned {
				detachNode(replacement)
				node.InsertBefore(replacement, next)
			}
			child = next
		}
		return []*xhtml.Node{node}
	default:
		return nil
	}
}

func detachNode(node *xhtml.Node) {
	if node != nil && node.Parent != nil {
		node.Parent.RemoveChild(node)
	}
}

func (s *sanitizer) cleanAttributes(node *xhtml.Node, tag string) {
	attrs := make([]xhtml.Attribute, 0, 4)
	for _, attr := range node.Attr {
		key := strings.ToLower(attr.Key)
		value := strings.TrimSpace(attr.Val)
		switch {
		case key == "class" && (tag == "span" || tag == "p" || tag == "div" || strings.HasPrefix(tag, "h")):
			classes := safeClasses(value)
			if classes != "" {
				attrs = append(attrs, xhtml.Attribute{Key: "class", Val: classes})
			}
		case key == "href" && tag == "a":
			if href := safeHref(value); href != "" {
				attrs = append(attrs, xhtml.Attribute{Key: "href", Val: href})
			}
		case key == "src" && tag == "img":
			if s.validImage(node) {
				attrs = append(attrs, xhtml.Attribute{Key: "src", Val: value})
			}
		case key == "title" && (tag == "a" || tag == "img" || tag == "abbr"):
			if len([]rune(value)) <= 160 {
				attrs = append(attrs, xhtml.Attribute{Key: "title", Val: value})
			}
		case key == "alt" && tag == "img":
			runes := []rune(value)
			if len(runes) > 200 {
				runes = runes[:200]
			}
			attrs = append(attrs, xhtml.Attribute{Key: "alt", Val: string(runes)})
		case (key == "width" || key == "height") && tag == "img":
			if number, err := strconv.Atoi(value); err == nil && number > 0 && number <= 4000 {
				attrs = append(attrs, xhtml.Attribute{Key: key, Val: strconv.Itoa(number)})
			}
		}
	}
	if tag == "a" {
		if href := getAttr(attrs, "href"); href != "" {
			if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
				attrs = append(attrs, xhtml.Attribute{Key: "target", Val: "_blank"})
			}
			attrs = append(attrs, xhtml.Attribute{Key: "rel", Val: "noopener noreferrer nofollow"})
		}
	}
	if tag == "img" {
		attrs = append(attrs,
			xhtml.Attribute{Key: "loading", Val: "lazy"},
			xhtml.Attribute{Key: "decoding", Val: "async"},
		)
	}
	node.Attr = attrs
}

func (s *sanitizer) validImage(node *xhtml.Node) bool {
	src := strings.TrimSpace(attrValue(node, "src"))
	if src == "/panel-guide.svg" {
		return true
	}
	return imagePathPattern.MatchString(src)
}

func safeHref(value string) string {
	if anchorPattern.MatchString(value) {
		return value
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return ""
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		// parsed.User 才是 userinfo（http://evil@good.com 里的 evil）；
		// 之前检查 parsed.Host 里的 "@" 永远为假，防护等于没写。
		if parsed.Host == "" || parsed.User != nil {
			return ""
		}
		return parsed.String()
	case "mailto":
		if parsed.Opaque == "" || strings.ContainsAny(parsed.Opaque, "\r\n") {
			return ""
		}
		return "mailto:" + parsed.Opaque
	default:
		return ""
	}
}

func safeClasses(value string) string {
	parts := strings.Fields(value)
	safe := make([]string, 0, len(parts))
	for _, part := range parts {
		if _, ok := allowedClasses[part]; ok {
			safe = append(safe, part)
		}
	}
	return strings.Join(safe, " ")
}

func fontSizeClass(size string) string {
	switch size {
	case "1", "2":
		return "text-sm"
	case "4":
		return "text-md"
	case "5":
		return "text-lg"
	case "6", "7":
		return "text-xl"
	default:
		return ""
	}
}

func attrValue(node *xhtml.Node, key string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, key) {
			return attr.Val
		}
	}
	return ""
}

func getAttr(attrs []xhtml.Attribute, key string) string {
	for _, attr := range attrs {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func visibleText(input string) string {
	context := &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := xhtml.ParseFragment(strings.NewReader(input), context)
	if err != nil {
		return ""
	}
	var builder strings.Builder
	var walk func(*xhtml.Node)
	walk = func(node *xhtml.Node) {
		if node.Type == xhtml.TextNode {
			builder.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	for _, node := range nodes {
		walk(node)
	}
	return strings.Join(strings.Fields(html.UnescapeString(builder.String())), "")
}
