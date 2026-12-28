package orders

import "encoding/json"

// Keep historical publications intact while avoiding legacy copy fields in scene drafts.
func (v PreparedVariation) MarshalJSON() ([]byte, error) {
	type wireVariation PreparedVariation
	if v.Scenes == nil {
		return json.Marshal(wireVariation(v))
	}
	return json.Marshal(struct {
		wireVariation
		Copy   *TakeCopy `json:"copy,omitempty"`
		Scenes []Scene   `json:"scenes"`
	}{wireVariation: wireVariation(v), Scenes: v.Scenes})
}
