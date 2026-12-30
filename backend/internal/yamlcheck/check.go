// Package yamlcheck rejects YAML documents that would make the parser allocate
// an unreasonable amount of memory. It is shared by subscription templates and
// external Clash feeds, which are both untrusted network input.
package yamlcheck

import (
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"

	"goboard/internal/httpx"
)

// MaxDepth is the maximum nesting or inline-start depth accepted before parsing.
// The YAML parser's memory grows roughly quadratically with depth.
const MaxDepth = 32

const yamlNodeWeight = 16

// Check validates content before it is parsed. maxExpanded limits the total AST
// size after expanding aliases; aliases are measured without materializing the
// expanded tree.
func Check(content []byte, maxExpanded int, label string) error {
	depth, line, starts := 0, 0, 0
	for _, t := range lexer.Tokenize(string(content)) {
		if t.Position.Line != line {
			line, starts = t.Position.Line, 0
		}
		switch t.Type {
		case token.SequenceStartType, token.MappingStartType:
			depth++
		case token.SequenceEndType, token.MappingEndType:
			depth--
		case token.SequenceEntryType, token.MappingKeyType, token.AnchorType, token.TagType:
			// These tokens can nest several times on one line.
			starts++
		}
		if depth > MaxDepth || starts > MaxDepth {
			return httpx.Invalidf("%s的嵌套层级过多", label)
		}
	}
	file, err := parser.ParseBytes(content, 0)
	if err != nil {
		message, _, _ := strings.Cut(yaml.FormatError(err, false, false), "\n")
		return httpx.Invalidf("%s格式不正确：%s", label, message)
	}
	size := yamlSize{max: maxExpanded, label: label}
	for _, doc := range file.Docs {
		if _, err := size.of(doc.Body); err != nil {
			return err
		}
	}
	return nil
}

// yamlSize records the expanded size of every anchor.
type yamlSize struct {
	max   int
	label string
	sizes map[string]int
}

// of returns the size after expanding all aliases without actually expanding.
func (s *yamlSize) of(node ast.Node) (int, error) {
	total := yamlNodeWeight
	add := func(nodes ...ast.Node) error {
		for _, n := range nodes {
			size, err := s.of(n)
			if err != nil {
				return err
			}
			if total += size; total > s.max {
				return httpx.Invalidf("%s展开别名后的内容过多", s.label)
			}
		}
		return nil
	}
	var err error
	switch n := node.(type) {
	case nil:
	case *ast.MappingNode:
		for _, v := range n.Values {
			if err := add(v); err != nil {
				return 0, err
			}
		}
	case *ast.MappingValueNode:
		err = add(n.Key, n.Value)
	case *ast.MappingKeyNode:
		err = add(n.Value)
	case *ast.SequenceNode:
		err = add(n.Values...)
	case *ast.TagNode:
		err = add(n.Value)
	case *ast.AnchorNode:
		name := n.Name.String()
		if s.sizes == nil {
			s.sizes = map[string]int{}
		}
		if _, ok := s.sizes[name]; ok {
			return 0, httpx.Invalidf("%s中有重复的锚点：%s", s.label, name)
		}
		if err = add(n.Value); err == nil {
			s.sizes[name] = total
		}
	case *ast.AliasNode:
		name := n.Value.String()
		size, ok := s.sizes[name]
		if !ok {
			return 0, httpx.Invalidf("%s引用了不存在的锚点：%s", s.label, name)
		}
		total += size
	default:
		total += len(n.GetToken().Value)
	}
	return total, err
}
