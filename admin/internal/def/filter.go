package def

// Filter is a list filter as the browser receives it in the schema.
type Filter struct {
	Type     string   `json:"type"`
	Name     string   `json:"name"`
	Label    string   `json:"label"`
	Options  []Option `json:"options,omitempty"`
	ByLabel  bool     `json:"-"` // as a Field's
	Resource string   `json:"resource,omitempty"`
	Display  string   `json:"display,omitempty"`
	// Currency is set on a NumberRange over a Money column: its two ends are
	// amounts then, 12.50, and not the minor units the column keeps.
	Currency string `json:"currency,omitempty"`
	// Shared is a Tags filter's tag pool.
	Shared string `json:"shared,omitempty"`
	// TrueLabel and FalseLabel name a Boolean filter's two choices.
	TrueLabel  string `json:"true_label,omitempty"`
	FalseLabel string `json:"false_label,omitempty"`
}
