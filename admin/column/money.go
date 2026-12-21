package column

import "strings"

// Money shows an amount stored in minor units (cents) as its currency
// writes it: 1250 with Currency("EUR") is "€12.50". Sum and Avg work on it
// as on a Number column.
func Money(name string) Column {
	c := newColumn("money", name)
	c.spec.Currency = "USD"
	return c
}

// Currency sets a Money column's ISO 4217 code, "USD" by default.
func (c Column) Currency(code string) Column { c.spec.Currency = strings.ToUpper(code); return c }

// Whole shows a Money column in whole amounts, rounded: "€25,000" for a
// price where "€25,000.00" says nothing more. Its totals too.
func (c Column) Whole() Column { c.spec.Whole = true; return c }

// Media shows a Media field's files: the first picture and how many there
// are in the list, every file on the detail page.
func Media(name string) Column { return newColumn("media", name) }

// Shared shows a Tags column from the panel's tag tables, for a field made
// with field.Tags(name).Shared(); give the same pool if the field names one.
func (c Column) Shared(pool ...string) Column {
	c.spec.Shared = c.spec.Name
	if len(pool) > 0 && pool[0] != "" {
		c.spec.Shared = pool[0]
	}
	return c
}
