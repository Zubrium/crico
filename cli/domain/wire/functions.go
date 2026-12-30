package wire

type Parameter struct {
	Name  string `json:"name"`
	Field Field  `json:"field"`
}
type Function struct {
	Name       string      `json:"name"`
	Parameters []Parameter `json:"parameters"`
	Result     Field       `json:"result"`
}
