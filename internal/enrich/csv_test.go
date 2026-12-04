package enrich

import (
	"strings"
	"testing"

	"github.com/muratcanozdemir/grease/internal/types"
)

func TestReadCSV(t *testing.T) {
	res, err := ReadCSV(strings.NewReader("\ufeffEmail, first_name,department,notes\na@x.com,Ada,IT,hi\nb@x.com,,wizardry,\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Contacts) != 2 {
		t.Fatalf("contacts = %v", res.Contacts)
	}
	if a := res.Contacts[0]; a.Email != "a@x.com" || a.FirstName != "Ada" || a.Department != types.DeptIT {
		t.Errorf("first = %+v", a)
	}
	if d := res.Contacts[1].Department; d != types.DeptUnknown {
		t.Errorf("department = %q", d)
	}
}

func TestReadCSV_Rejects(t *testing.T) {
	for _, in := range []string{"", "name\nAda\n", "email\nnot-an-address\n", "email,position\na@x.com\n"} {
		if _, err := ReadCSV(strings.NewReader(in)); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}
