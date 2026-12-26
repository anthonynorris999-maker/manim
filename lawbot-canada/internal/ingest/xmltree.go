package ingest

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// node is one element or one run of text. A text node has an empty name.
type node struct {
	name string
	text string
	attr []xattr
	kids []*node
}

type xattr struct{ k, v string }

// get returns an attribute, or "". The lims: attributes keep their prefix,
// because lims:id and id mean different things.
func (n *node) get(k string) string {
	for _, a := range n.attr {
		if a.k == k {
			return a.v
		}
	}
	return ""
}

func (n *node) has(k string) bool {
	for _, a := range n.attr {
		if a.k == k {
			return true
		}
	}
	return false
}

// child returns the first child element with that name.
func (n *node) child(name string) *node {
	if n == nil {
		return nil
	}
	for _, k := range n.kids {
		if k.name == name {
			return k
		}
	}
	return nil
}

// all returns every child element with that name.
func (n *node) all(name string) []*node {
	if n == nil {
		return nil
	}
	var out []*node
	for _, k := range n.kids {
		if k.name == name {
			out = append(out, k)
		}
	}
	return out
}

// at follows a path of child names.
func (n *node) at(names ...string) *node {
	for _, s := range names {
		if n = n.child(s); n == nil {
			return nil
		}
	}
	return n
}

// walk visits n and everything below it, in document order. Returning false
// skips the children.
func (n *node) walk(fn func(*node) bool) {
	if n == nil || !fn(n) {
		return
	}
	for _, k := range n.kids {
		k.walk(fn)
	}
}

// first returns the first descendant with that name.
func (n *node) first(name string) *node {
	var hit *node
	n.walk(func(k *node) bool {
		if hit != nil {
			return false
		}
		if k != n && k.name == name {
			hit = k
			return false
		}
		return true
	})
	return hit
}

// Attributes the importer uses below the root. Everything else is dropped
// while reading, which keeps the biggest Act small in memory.
var keepAttr = map[string]bool{
	"id": true, "link": true, "reference-type": true, "type": true, "style": true, "level": true,
	"in-force": true, "format-ref": true, "format": true, "justification": true, "list-item": true, "xml:lang": true,
	"idref": true, "leader": true, "position": true, "cols": true, "colname": true, "colnum": true,
	"namest": true, "nameend": true, "morerows": true, "rowheader": true, "topdouble": true,
	"revised-statute": true, "stage": true, "status": true, "rid": true, "Label": true,
	"FlicsAlpha": true, "Language": true, "language": true,
}

// parseXML reads a whole file into a tree. Comments, processing instructions
// and the document type (whose DTD is never fetched) are skipped.
func parseXML(data []byte) (*node, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var (
		slab  []node
		names = map[string]string{}
		stack = make([]*node, 0, 64)
		root  *node
	)
	alloc := func() *node {
		if len(slab) == 0 {
			slab = make([]node, 512)
		}
		n := &slab[0]
		slab = slab[1:]
		return n
	}
	intern := func(s string) string {
		if v, ok := names[s]; ok {
			return v
		}
		s = strings.Clone(s)
		names[s] = s
		return s
	}
	for {
		tok, err := d.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := alloc()
			n.name = intern(t.Name.Local)
			for _, a := range t.Attr {
				k := a.Name.Local
				if a.Name.Space != "" {
					k = a.Name.Space + ":" + k
				}
				if len(stack) > 0 && !keepAttr[k] {
					continue
				}
				n.attr = append(n.attr, xattr{intern(k), intern(a.Value)})
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, errors.New("more than one root element")
				}
				root = n
			} else {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 || stack[len(stack)-1].name != t.Name.Local {
				return nil, fmt.Errorf("mismatched </%s>", t.Name.Local)
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) == 0 || len(t) == 0 {
				continue
			}
			p := stack[len(stack)-1]
			// Indentation between two elements carries no meaning once text is
			// collapsed, but one space can separate two words, so keep one.
			s := string(t)
			if strings.Trim(s, " \t\r\n") == "" {
				s = " "
			}
			n := alloc()
			n.text = s
			p.kids = append(p.kids, n)
		}
	}
	if len(stack) != 0 {
		return nil, fmt.Errorf("<%s> is never closed", stack[len(stack)-1].name)
	}
	if root == nil {
		return nil, errors.New("no root element")
	}
	return root, nil
}
