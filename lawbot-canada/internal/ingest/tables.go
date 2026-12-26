package ingest

import (
	"strconv"
	"strings"
)

// CALS tables. Column spans come from namest/nameend, row spans from morerows.
// Only <thead> rows and cells marked rowheader are headings: topdouble is just a
// double rule, and many plain rows carry it.

type cell struct {
	n        *node
	col      int // first column, from 0
	gap      int // empty columns before it
	colspan  int
	rowspan  int
	head     bool
	lastCell bool
}

type tableRow struct {
	cells []cell
	head  bool
}

func (r *renderer) tableGroup(k *node) {
	split := r.split // tables inside this table are never cut
	r.split = nil
	under := func(c *node) bool { return c.name == "Caption" && c.get("position") == "under" }
	var after []*node
	for i, c := range k.kids {
		if under(c) {
			after = append(after, c)
			continue
		}
		if c.name == "table" {
			r.table(c, split)
			r.flow(after)
			after = nil
			continue
		}
		if ink(k.kids[i : i+1]) {
			r.flow(k.kids[i : i+1])
		}
	}
	r.flow(after)
}

// table writes a table. split, when not nil, is asked before every body row
// whether to cut there; called with cut set, it stores the piece written so far.
func (r *renderer) table(t *node, split func(*renderer, bool) bool) {
	if tt := t.child("title"); tt != nil && ink(tt.kids) {
		r.w.open(`<h4 class="gh">`)
		r.inline(tt.kids)
		r.w.close("</h4>")
	}
	for _, g := range t.all("tgroup") {
		r.tgroup(g, split)
	}
	for i, c := range t.kids {
		if c.name != "title" && c.name != "tgroup" && ink(t.kids[i:i+1]) {
			r.flow(t.kids[i : i+1])
		}
	}
}

func (r *renderer) tgroup(g *node, split func(*renderer, bool) bool) {
	rows, headRows, cols := layout(g)
	if len(rows) == 0 {
		return
	}
	save, lv, ind := r.ct, r.level, r.ind
	r.ct, r.level, r.ind = false, 0, 0
	r.w.open(`<div class="tw"><table>`)
	r.rows(rows[:headRows], cols, "<thead>", "</thead>")
	if len(rows) > headRows {
		r.w.open("<tbody>")
		busy := 0 // rows still covered by a cell from above
		for i := headRows; i < len(rows); i++ {
			if busy == 0 && i > headRows && split != nil && split(r, false) {
				r.w.close("</tbody></table></div>")
				split(r, true)
				r.w.open(`<div class="tw"><table>`)
				r.rows(rows[:headRows], cols, `<thead data-cont="1">`, "</thead>")
				r.w.open("<tbody>")
			}
			r.row(rows[i], cols)
			busy--
			for _, c := range rows[i].cells {
				busy = max(busy, c.rowspan-1)
			}
			busy = max(busy, 0)
		}
		r.w.close("</tbody>")
	}
	r.w.close("</table></div>")
	r.ct, r.level, r.ind = save, lv, ind
}

func (r *renderer) rows(rows []tableRow, cols int, open, end string) {
	if len(rows) == 0 {
		return
	}
	r.w.open(open)
	for _, row := range rows {
		r.row(row, cols)
	}
	r.w.close(end)
}

func (r *renderer) row(row tableRow, cols int) {
	r.w.open("<tr>")
	for _, c := range row.cells {
		if c.gap > 0 {
			r.w.open("<td" + span("colspan", c.gap) + ">")
			r.w.close("</td>")
		}
		tag := "td"
		if c.head {
			tag = "th"
		}
		r.w.open("<" + tag + span("colspan", c.colspan) + span("rowspan", c.rowspan) + ">")
		r.cell(c)
		r.w.close("</" + tag + ">")
	}
	r.w.close("</tr>")
}

func span(name string, n int) string {
	if n <= 1 {
		return ""
	}
	return " " + name + `="` + strconv.Itoa(n) + `"`
}

// cell writes the inside of one cell. Dots that only lead the eye to the next
// column are left out.
func (r *renderer) cell(c cell) {
	kids := c.n.kids
	if !c.lastCell {
		kids = trimLeaders(kids)
	}
	block := false
	for _, k := range kids {
		if !inlineNames[k.name] {
			block = true
			break
		}
	}
	if !block {
		r.inline(kids)
		return
	}
	var only *node
	n := 0
	for i, k := range kids {
		if ink(kids[i : i+1]) {
			only = k
			n++
		}
	}
	switch {
	case n == 1 && only.name == "BilingualGroup":
		r.bilingual(only, true)
	case n == 1 && only.name == "Provision" && len(only.all("MarginalNote")) == 0 && !ink(only.all("Label")):
		r.tight(only.kids)
	default:
		r.flow(kids)
	}
}

// trimLeaders drops a right-hand leader that follows the last words of a cell.
func trimLeaders(kids []*node) []*node {
	end := len(kids)
	for end > 0 && kids[end-1].name == "" && !ink(kids[end-1:end]) {
		end--
	}
	if end > 1 && kids[end-1].name == "LeaderRightJustified" && ink(kids[:end-1]) && !onlyLeaders(kids[:end-1]) {
		return kids[:end-1]
	}
	if end > 0 && (kids[end-1].name == "Text" || kids[end-1].name == "Provision" || kids[end-1].name == "Emphasis" || kids[end-1].name == "Language") {
		last := kids[end-1]
		if in := trimLeaders(last.kids); len(in) < len(last.kids) {
			c := *last
			c.kids = in
			out := append([]*node{}, kids[:end-1]...)
			return append(out, &c)
		}
	}
	return kids
}

func onlyLeaders(kids []*node) bool {
	for i, k := range kids {
		if k.name != "Leader" && k.name != "LeaderRightJustified" && ink(kids[i:i+1]) {
			return false
		}
	}
	return true
}

// layout works out where every cell goes. It returns the rows in order, how
// many of them are head rows, and the number of columns.
func layout(g *node) (rows []tableRow, head, cols int) {
	cols, _ = strconv.Atoi(g.get("cols"))
	names := map[string]int{}
	n := 0
	for _, c := range g.all("colspec") {
		if v, err := strconv.Atoi(c.get("colnum")); err == nil && v > 0 {
			n = v - 1
		}
		if s := c.get("colname"); s != "" {
			names[s] = n
		}
		n++
	}
	cols = max(cols, n, 1)

	add := func(part *node, isHead bool) {
		busy := make([]int, cols) // how many more rows each column is taken for
		list := part.all("row")
		for ri, rn := range list {
			row := tableRow{head: isHead}
			taken := append([]int(nil), busy...)
			at := 0
			for _, e := range rn.all("entry") {
				c := cell{n: e, colspan: 1, rowspan: 1, head: isHead || e.get("rowheader") == "yes"}
				for at < cols && taken[at] > 0 {
					at++
				}
				c.col = at
				if v, ok := names[first(e.get("namest"), e.get("colname"))]; ok && v >= at {
					for ; at < v; at++ {
						if at < cols && taken[at] == 0 {
							c.gap++ // a cell the file leaves out
						}
					}
					c.col = v
				}
				if v, ok := names[e.get("nameend")]; ok && v >= c.col {
					c.colspan = v - c.col + 1
				}
				if v, err := strconv.Atoi(strings.TrimSpace(e.get("morerows"))); err == nil && v > 0 {
					c.rowspan = min(v+1, len(list)-ri)
				}
				for i := c.col; i < c.col+c.colspan && i < cols; i++ {
					busy[i] = max(busy[i], c.rowspan)
				}
				at = c.col + c.colspan
				row.cells = append(row.cells, c)
			}
			for i := range busy {
				if busy[i] > 0 {
					busy[i]--
				}
			}
			if len(row.cells) > 0 {
				row.cells[len(row.cells)-1].lastCell = true
			}
			rows = append(rows, row)
		}
	}
	for _, c := range g.kids {
		if c.name == "thead" {
			add(c, true)
			head = len(rows)
		}
	}
	for _, c := range g.kids {
		if c.name == "tbody" || c.name == "tfoot" {
			add(c, false)
		}
	}
	return rows, head, cols
}

func first(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}
