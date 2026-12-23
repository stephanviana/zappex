package orders

import "encoding/json"

// Keep historical publications intact while avoiding legacy copy fields in scene drafts.
func (v PreparedVariation) MarshalJSON() ([]byte, error) {
	type wireVariation PreparedVariation
	if len(v.Scenes) == 0 {
		return json.Marshal(wireVariation(v))
	}
	return json.Marshal(struct {
		wireVariation
		Copy *TakeCopy `json:"copy,omitempty"`
	}{wireVariation: wireVariation(v)})
}
