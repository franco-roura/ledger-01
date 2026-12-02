package uy

import (
	"os"
	"testing"

	"github.com/franco-roura/ledger-01/backend/internal/importer"
	"github.com/franco-roura/ledger-01/backend/internal/importer/pdftest"
)

// testdata/instalments-{nov,dec}.pdf (used by the end-to-end tests) are two made-up months of one
// card: a purchase in 3 instalments shows its second, then its third. Run with
// LEDGER_WRITE_FIXTURES=1 to write them again.
var instalmentFixtures = map[string][]byte{
	"../../testdata/instalments-nov.pdf": pdftest.ItauVisa("03/11/26", "16/11/26", "14/12/26", []pdftest.ItauVisaRow{
		{Date: "13 09 26", Card: "1234", Detail: "MUEBLERIA SUR", Instalment: "2/ 3", Pesos: "1500,00"},
		{Date: "28 10 26", Card: "1234", Detail: "LIBRERIA NORTE", Pesos: "300,00"},
	}, "1.800,00", "0,00", false),
	"../../testdata/instalments-dec.pdf": pdftest.ItauVisa("03/12/26", "16/12/26", "14/01/27", []pdftest.ItauVisaRow{
		{Date: "13 09 26", Card: "1234", Detail: "MUEBLERIA SUR", Instalment: "3/ 3", Pesos: "1500,00"},
		{Date: "25 11 26", Card: "1234", Detail: "CAFE DEL PUERTO", Pesos: "250,00"},
	}, "1.750,00", "0,00", false),
}

func TestInstalmentFixtures(t *testing.T) {
	for path, content := range instalmentFixtures {
		if os.Getenv("LEDGER_WRITE_FIXTURES") == "1" {
			if err := os.WriteFile(path, content, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := importer.PDFLines(b)
		if err != nil {
			t.Fatal(err)
		}
		st, ok, err := ItauVisa.Statement(lines)
		if err != nil || !ok || len(st.Lines) != 2 || st.Lines[0].Instalment == "" {
			t.Fatalf("%s: ok = %v, err = %v, lines = %+v", path, ok, err, st.Lines)
		}
	}
}
