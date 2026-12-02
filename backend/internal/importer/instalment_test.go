package importer

import "testing"

func TestParseInstalment(t *testing.T) {
	i, ok := ParseInstalment("CORNER FURNITURE 2/6 (14/10/26)")
	if !ok || i.Detail != "CORNER FURNITURE" || i.N != 2 || i.M != 6 || i.Purchased != "14/10/26" {
		t.Fatalf("parsed %+v %v", i, ok)
	}
	if got := i.Note(3); got != "CORNER FURNITURE 3/6 (14/10/26)" {
		t.Fatalf("note(3) = %q", got)
	}
	j, _ := ParseInstalment("corner  furniture 5/6 (14/10/26)")
	if i.Key() != j.Key() {
		t.Fatalf("keys differ: %q %q", i.Key(), j.Key())
	}
	if k, ok := ParseInstalment("GREEN GROCER 1/3"); !ok || k.Purchased != "" || k.Note(2) != "GREEN GROCER 2/3" {
		t.Fatalf("no date: %+v %v", k, ok)
	}
	for _, note := range []string{"MONTHLY FEE", "BOOKSHOP 7/6", "BOOKSHOP 0/6", "BOOKSHOP 1/1", "12/10"} {
		if _, ok := ParseInstalment(note); ok {
			t.Fatalf("%q read as an instalment", note)
		}
	}
}
