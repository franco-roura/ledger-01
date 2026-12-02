package importer

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Instalment is one instalment of a card purchase as StatementGrid writes it into a row's note:
// the purchase's detail, then "N/M", then the purchase date when the statement prints one, e.g.
// "CORNER FURNITURE 2/6 (14/10/26)".
type Instalment struct {
	Detail string
	// This instalment and how many there are.
	N, M int
	// The purchase date as written ("02/01/06"), or "".
	Purchased string
}

var instalmentNote = regexp.MustCompile(`^(.*\S)\s+(\d{1,3})/(\d{1,3})(?:\s+\((\d{2}/\d{2}/\d{2})\))?$`)

// ParseInstalment reads a statement row's note. It is false for notes that aren't an instalment
// (or are a nonsense one, like "0/6" or "7/6").
func ParseInstalment(note string) (Instalment, bool) {
	m := instalmentNote.FindStringSubmatch(strings.TrimSpace(note))
	if m == nil {
		return Instalment{}, false
	}
	n, _ := strconv.Atoi(m[2])
	total, _ := strconv.Atoi(m[3])
	if n < 1 || total < 2 || n > total {
		return Instalment{}, false
	}
	return Instalment{Detail: m[1], N: n, M: total, Purchased: m[4]}, true
}

// Key names the purchase, the same for each of its instalments: its normalised detail, purchase
// date and number of instalments.
func (i Instalment) Key() string {
	return fmt.Sprintf("%s|%s|%d", NormNote(i.Detail), i.Purchased, i.M)
}

// Note is instalment n's note, written as StatementGrid would.
func (i Instalment) Note(n int) string {
	s := fmt.Sprintf("%s %d/%d", i.Detail, n, i.M)
	if i.Purchased != "" {
		s += " (" + i.Purchased + ")"
	}
	return s
}
