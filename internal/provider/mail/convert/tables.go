// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/franckKyete/pigeon/internal/provider"
)

const (
	maxRows     = 200
	maxColumns  = 20
	maxCellText = 500
)

// survey finds in one pass which tables lay out a page rather than hold data.
func (w *walker) survey(root *html.Node) {
	w.complex = map[*html.Node]bool{}
	var visit func(n *html.Node) (complex bool, length int)
	visit = func(n *html.Node) (complex bool, length int) {
		if n.Type == html.TextNode {
			return false, len(strings.TrimSpace(n.Data))
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			inner, l := visit(c)
			complex = complex || inner
			length += l
		}
		if n.Type != html.ElementNode {
			return complex, length
		}
		switch n.Data {
		case "table":
			if complex {
				w.complex[n] = true
			}
			return true, length
		case "td", "th":
			complex = complex || length > maxCellText
		case "img", "ul", "ol", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "hr", "pre":
			complex = true
		}
		return complex, length
	}
	visit(root)
}

// rowsOf are a table's own rows.
func rowsOf(table *html.Node) (rows []*html.Node, headed bool) {
	var add func(n *html.Node, head bool)
	add = func(n *html.Node, head bool) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type != html.ElementNode:
			case c.Data == "tr":
				rows = append(rows, c)
				headed = headed || head && len(rows) == 1
			case c.Data == "thead" || c.Data == "tbody" || c.Data == "tfoot":
				add(c, c.Data == "thead")
			}
		}
	}
	add(table, false)
	return rows, headed
}

func cellsOf(row *html.Node) []*html.Node {
	var cells []*html.Node
	for c := row.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && (c.Data == "td" || c.Data == "th") {
			cells = append(cells, c)
		}
	}
	return cells
}

// isData tells a table of data from one that only places things on a page.
func (w *walker) isData(table *html.Node) bool {
	role := strings.ToLower(attr(table, "role"))
	if w.complex[table] || role == "presentation" || role == "none" {
		return false
	}
	rows, headed := rowsOf(table)
	if len(rows) < 2 || len(rows) > maxRows {
		return false
	}
	columns, even := 0, true
	for i, row := range rows {
		cells := cellsOf(row)
		if len(cells) > maxColumns {
			return false
		}
		even = even && (i == 0 || len(cells) == columns)
		columns = max(columns, len(cells))
		headed = headed || slices.ContainsFunc(cells, func(c *html.Node) bool { return c.Data == "th" })
	}
	border := attr(table, "border")
	return columns >= 2 && (even || headed || border != "" && border != "0")
}

func (w *walker) table(n *html.Node, s state) error {
	var ok bool
	var err error
	w.flush()
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "caption" {
			if err := w.visit(c, s); err != nil {
				return err
			}
		}
	}
	w.flush()
	block := piece{Block: provider.Block{Kind: provider.Table, Quote: w.quoteOf(s)}, signature: s.signature}
	rows, headed := rowsOf(n)
	w.cell = true
	defer func() { w.cell = false }()
	for i, row := range rows {
		inRow := s
		// The row's group and the row itself can hide or colour it.
		if group := row.Parent; group != n {
			if inRow, _, ok, err = w.enter(group, inRow); err != nil {
				return err
			} else if !ok {
				continue
			}
		}
		if inRow, _, ok, err = w.enter(row, inRow); err != nil {
			return err
		} else if !ok {
			continue
		}
		var cells []provider.Cell
		filled, header := false, true
		for _, cell := range cellsOf(row) {
			w.para = writer{}
			if err := w.visit(cell, inRow); err != nil {
				return err
			}
			spans := w.para.take()
			w.block, w.of, w.begun = piece{}, nil, false
			cells = append(cells, spans)
			filled = filled || len(spans) > 0
			header = header && cell.Data == "th"
		}
		if !filled {
			continue
		}
		if len(block.Rows) == 0 {
			block.Header = header || headed && i == 0
		}
		block.Rows = append(block.Rows, cells)
	}
	if len(block.Rows) > 0 {
		w.doc.pieces = append(w.doc.pieces, block)
	}
	return nil
}
