package sdk

import "encoding/json"

func cloneState(s State) State {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	var out State
	if err = json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}
