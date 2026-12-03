package gofastcore

import "strconv"

// Separate returns d and every document embedded in it, at any depth, each
// as a document of its own without its Children, in the order the
// renderers write them (a parent before its children, depth first): what
// a pipeline indexes as separate documents, each traced to where it stands.
// Each child's Source.Origin gives its Path among the children ("3",
// "3.1", as the renderers label them), its parent's name, and the part and
// place its extractor gave, where it gave one. d and its children are not
// changed: each document returned is a shallow copy. Children nested more
// than 64 deep are not returned, as the renderers do not write them.
func (d *Document) Separate() []*Document {
	var out []*Document
	var walk func(doc *Document, path string, depth int)
	walk = func(doc *Document, path string, depth int) {
		c := *doc
		c.Children = nil
		out = append(out, &c)
		if depth >= maxRenderDepth {
			return
		}
		for i, child := range doc.Children {
			if child == nil {
				continue
			}
			p := path + strconv.Itoa(i+1)
			cc := *child
			o := ChildPlace{}
			if child.Source.Origin != nil {
				o = *child.Source.Origin
			}
			o.Path, o.Parent = p, doc.Source.Name
			cc.Source.Origin = &o
			walk(&cc, p+".", depth+1)
		}
	}
	walk(d, "", 0)
	return out
}
