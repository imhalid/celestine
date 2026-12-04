package library

import (
	"slices"
	"testing"
)

// TestTableCells splits a table's lines into their cells: the edges' pipes left out, an escaped pipe kept in its
// cell, a line without edges and a ragged one read as they are.
func TestTableCells(t *testing.T) {
	for _, c := range []struct {
		line string
		want []string
	}{
		{"| Ev | Gezegen |", []string{"Ev", "Gezegen"}},
		{"Ev | Gezegen", []string{"Ev", "Gezegen"}},
		{"|  a  |  |", []string{"a", ""}},
		{`| a \| b | c |`, []string{"a | b", "c"}},
		{`| a | b \|`, []string{"a", "b |"}},
		{"| one |", []string{"one"}},
	} {
		if got := TableCells(c.line); !slices.Equal(got, c.want) {
			t.Errorf("TableCells(%q) = %q, want %q", c.line, got, c.want)
		}
	}
}

// TestTableAligns reads a column's alignment from its colons.
func TestTableAligns(t *testing.T) {
	got := TableAligns("|:--|:-:|--:|---|")
	want := []TableAlign{AlignStart, AlignCenter, AlignEnd, AlignStart}
	if !slices.Equal(got, want) {
		t.Fatalf("TableAligns = %v, want %v", got, want)
	}
}
