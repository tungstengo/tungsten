package def

// Option is one choice of a Select, Radio or CheckboxList field or of a
// Select filter: the value stored, and the label shown. column.Option,
// field.Option and filter.Option are this type.
type Option struct {
	Value any    `json:"value"`
	Label string `json:"label"`
}
