package column

// Option is one choice of a Select, Radio or CheckboxList field or of a
// Select filter: the value stored, and the label shown. field.Option and
// filter.Option are this same type, so one list serves a form and a
// filter alike.
type Option struct {
	Value any    `json:"value"`
	Label string `json:"label"`
}
