package store

import (
	"strings"
	"testing"
)

func TestProvincialNote(t *testing.T) {
	x := &lawIndex{}
	for q, want := range map[string]string{
		"can my landlord raise the rent":           "Renting",
		"evicted by my landlord":                   "Renting",
		"how do i make a will":                     "Wills",
		"who inherits if there is no will":         "Wills",
		"drinking age in alberta":                  "Alcohol",
		"speeding ticket":                          "Rules of the road",
		"minimum wage":                             "Most jobs",
		"i got fired":                              "Most jobs",
		"how much severance do i get":              "Most jobs",
		"small claims court limit":                 "Most lawsuits",
		"neighbour's fence":                        "Homes",
		"landlord won't return my deposit":         "Renting",
		"debt collector harassing me":              "Debt",
		"do i need a licence to sell cars":         "Car dealers",
		"can i get a refund":                       "Buying",
		"what will happen if i do not pay my tax":  "",
		"will my car be seized":                    "",
		"theft over 5000":                          "",
		"right to a lawyer":                        "",
		"odometer rollback":                        "",
		"willful damage to property":               "",
		"bankruptcy":                               "",
		"impaired driving":                         "",
		"director liability for unpaid source tax": "",
		"real estate money laundering reports":     "",
	} {
		q0 := x.parse(q)
		n := q0.notice()
		got := ""
		if n != nil {
			got = n.Title
		}
		if want == "" && got != "" || want != "" && !strings.HasPrefix(got, want) {
			t.Errorf("%q: got %q, want %q", q, got, want)
		}
	}
}
