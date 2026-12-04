package enrich

import (
	"os"
	"testing"
)

func TestExampleContactsFileParses(t *testing.T) {
	f, err := os.Open("../../docs/examples/contacts.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	res, err := ReadCSV(f)
	if err != nil || len(res.Contacts) != 2 {
		t.Errorf("%d contacts, %v", len(res.Contacts), err)
	}
}
