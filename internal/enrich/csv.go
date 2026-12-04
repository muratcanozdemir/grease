package enrich

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/muratcanozdemir/grease/internal/emit"
	"github.com/muratcanozdemir/grease/internal/types"
)

// ReadCSV reads the user's own contact list. The first row names the columns:
// email is required; first_name, last_name, position, seniority and department
// are optional; others are ignored. A department outside grease's vocabulary
// becomes unknown. Any bad address rejects the whole file.
func ReadCSV(r io.Reader) (Result, error) {
	cr := csv.NewReader(r)
	cr.TrimLeadingSpace = true

	header, err := cr.Read()
	if err != nil {
		return Result{}, fmt.Errorf("enrich: reading CSV header: %w", err)
	}
	columns := map[string]int{}
	for i, name := range header {
		// Spreadsheet exports often start with a byte-order mark.
		columns[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")))] = i
	}
	if _, ok := columns["email"]; !ok {
		return Result{}, errors.New("enrich: CSV needs an \"email\" column in its first row")
	}

	var res Result
	for {
		row, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return res, nil
		}
		if err != nil {
			return Result{}, fmt.Errorf("enrich: reading CSV: %w", err)
		}
		field := func(name string) string {
			if i, ok := columns[name]; ok {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		line, _ := cr.FieldPos(0)
		if err := emit.CheckAddress("email", field("email")); err != nil {
			return Result{}, fmt.Errorf("enrich: CSV line %d: %w", line, err)
		}
		dept := types.Department(strings.ToLower(field("department")))
		if !dept.Valid() {
			dept = types.DeptUnknown
		}
		res.Contacts = append(res.Contacts, types.Contact{
			Email:      field("email"),
			FirstName:  field("first_name"),
			LastName:   field("last_name"),
			Position:   field("position"),
			Seniority:  field("seniority"),
			Department: dept,
		})
	}
}

// StaticProvider returns contacts already in hand, whatever the domain.
type StaticProvider struct{ Result Result }

// FindByDomain implements EmailProvider.
func (s StaticProvider) FindByDomain(context.Context, string) (Result, error) {
	return s.Result, nil
}
