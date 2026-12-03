package model

// TeachNote is one trigger-driven concept explanation (ontology slug in Topic).
// Emitted only when --teach is on and a matching signal was observed.
type TeachNote struct {
	Topic       string `json:"topic"`
	Trigger     string `json:"trigger"`
	Explanation string `json:"explanation"`
}
