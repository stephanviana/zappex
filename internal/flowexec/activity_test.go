package flowexec

import (
	"fmt"
	"testing"
)

func TestActivityClassificationPreservesUncertainty(t *testing.T) {
	for _, test := range []struct {
		signal, payload string
		confirmed       bool
	}{
		{"PUBLIC_ERROR_UNUSUAL_ACTIVITY", "null", true},
		{"PUBLIC_ERROR_UNUSUAL_ACTIVITY", `"[]"`, false},
		{"unusual_activity", "null", false},
		{"Unusual activity", "null", false},
	} {
		raw := fmt.Sprintf(`[["wrb.fr","ogiZ0b",%s,null,null,[%q]]]`, test.payload, test.signal)
		_, err := DecodeEnvelope(raw, "ogiZ0b")
		failure, ok := AsExecutionError(err)
		if !ok || failure.Code != "flow_unusual_activity" || failure.NotSubmitted || failure.ConfirmedFailure != test.confirmed {
			t.Fatal(test, err)
		}
	}
}
