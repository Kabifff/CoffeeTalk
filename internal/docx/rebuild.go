// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package docx

import "fmt"

func ptr(w *wrap) string { return fmt.Sprintf("%p", w) }

// runOf is a run that looks like r, with something else in it.
func runOf(r *node, kids ...*node) *node {
	if props := r.kid("w:rPr"); props != nil {
		kids = append([]*node{props}, kids...)
	}
	return r.holding(kids...)
}

// rebuild writes a paragraph's runs again, with the passages that have new words in place of the old.
func (c *paragraph) rebuild(lang Language) {
	b := &builder{root: &node{}}
	next := 0
	for _, s := range c.passages {
		for ; next < s.from; next++ {
			b.add(c.items[next])
		}
		if s.out == nil {
			continue // its items are added as they were
		}
		for _, it := range s.front {
			b.add(it)
		}
		b.text(s.groups[0], s.pad[0], lang)
		for _, p := range s.out {
			if g := s.groups[p.n]; g.atom {
				b.add(g.items[0])
			} else {
				b.text(g, p.text, lang)
			}
		}
		b.text(s.groups[0], s.pad[1], lang)
		for _, it := range s.back {
			b.add(it)
		}
		next = s.to
	}
	for ; next < len(c.items); next++ {
		b.add(c.items[next])
	}
	b.leave(0)
	c.node.kids = b.root.kids
	c.direction(lang)
}

// direction makes the paragraph run the way its new language is written.
func (c *paragraph) direction(lang Language) {
	props := c.p.kid("w:pPr")
	if props == nil {
		if !lang.RTL {
			return
		}
		props = element(c.p, "pPr")
		c.p.kids = append([]*node{props}, c.p.kids...)
	}
	props.kids = without(props.kids, "w:bidi")
	if lang.RTL {
		props.kids = insert(props.kids, element(props, "bidi"), beforeBidi)
		expand(props)
	}
}

// builder puts items back in a paragraph, inside the links and such they were in.
type builder struct {
	root *node
	in   []*wrap // what's open now
	node []*node // where things go inside each
	run  *node   // the run that the last item came from
	made *node   // and what it became
}

func (b *builder) top() *node {
	if len(b.node) == 0 {
		return b.root
	}
	return b.node[len(b.node)-1]
}

// leave closes what's open, down to depth.
func (b *builder) leave(depth int) {
	for len(b.in) > depth {
		w := b.in[len(b.in)-1]
		b.in, b.node = b.in[:len(b.in)-1], b.node[:len(b.node)-1]
		b.run = nil
		for _, it := range w.post {
			b.put(it)
		}
		b.run = nil
	}
}

func (b *builder) enter(wraps []*wrap) {
	same := 0
	for same < len(wraps) && same < len(b.in) && wraps[same] == b.in[same] {
		same++
	}
	b.leave(same)
	for _, w := range wraps[same:] {
		b.run = nil
		to := b.top()
		if w.node != nil {
			n := w.node.holding()
			to.kids = append(to.kids, n)
			to = n
		}
		for _, it := range w.pre {
			b.put(it)
		}
		b.in, b.node, b.run = append(b.in, w), append(b.node, to), nil
	}
}

func (b *builder) add(it item) {
	b.enter(it.wraps)
	b.put(it)
}

func (b *builder) put(it item) {
	to := b.top()
	if it.run == nil {
		to.kids = append(to.kids, it.nodes...)
		b.run = nil
		return
	}
	if b.run != it.run {
		b.run, b.made = it.run, runOf(it.run)
		to.kids = append(to.kids, b.made)
	}
	b.made.kids = append(b.made.kids, it.nodes...)
}

// text writes words that look like a group of the old ones.
func (b *builder) text(g group, text string, lang Language) {
	if text == "" {
		return
	}
	like := g.items[0]
	b.enter(like.wraps)
	b.run = nil
	p := like.run.prefix()
	t := &node{name: "w:t", open: []byte("<" + p + `t xml:space="preserve">`), close: []byte("</" + p + "t>")}
	t.kids = []*node{{open: []byte(escape(text)), text: text}}
	kids := []*node{t}
	if props := propsFor(like.run, lang); props != nil {
		kids = []*node{props, t}
	}
	to := b.top()
	to.kids = append(to.kids, like.run.holding(kids...))
}

// propsFor is how a run looks, without the language it was in.
func propsFor(r *node, lang Language) *node {
	old := r.kid("w:rPr")
	if old == nil && !lang.RTL {
		return nil
	}
	if old == nil {
		old = element(r, "rPr")
	}
	props := old.holding(without(old.kids, "w:lang", "w:rtl", "w:noProof")...)
	if lang.RTL {
		// Right-to-left words have their own bold, italic and size.
		for _, x := range []struct {
			from, to string
			before   map[string]bool
		}{{"b", "bCs", beforeBCs}, {"i", "iCs", beforeICs}, {"sz", "szCs", beforeSzCs}} {
			if have := props.kid("w:" + x.from); have != nil {
				props.kids = without(props.kids, "w:"+x.to)
				var attrs []string
				if v := have.attr("val"); v != "" {
					attrs = []string{"val", escape(v)}
				}
				props.kids = insert(props.kids, element(r, x.to, attrs...), x.before)
			}
		}
		props.kids = insert(props.kids, element(r, "rtl"), beforeRTL)
	}
	if len(props.kids) == 0 {
		return nil
	}
	expand(props)
	return props
}
