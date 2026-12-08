package hostbridge

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestVendorEngineNormalizesToOrvo(t *testing.T) {
	// The legacy key is an external community wire format, not the product's
	// own manifest/API identity. Both sources produce only the Orvo key.
	for _, data := range []string{`{"orvo":">=0.2.0"}`, `{"cage":">=0.2.0"}`, `{"orvo":">=0.2.0","cage":">=0.2.0"}`} {
		var engines Engines
		if err := json.Unmarshal([]byte(data), &engines); err != nil || engines.Orvo != ">=0.2.0" {
			t.Fatalf("%s: %+v %v", data, engines, err)
		}
		encoded, err := json.Marshal(engines)
		var fields map[string]string
		if err != nil || json.Unmarshal(encoded, &fields) != nil || len(fields) != 1 || fields["orvo"] != ">=0.2.0" {
			t.Fatalf("vendor field leaked: %s %v", encoded, err)
		}
		compatible := (Manifest{Engines: &engines}).EngineSatisfied("0.2.5")
		if compatible != strings.Contains(data, `"orvo"`) {
			t.Fatal("unadapted vendor plugin treated as Orvo-compatible", data)
		}
	}
	for _, data := range []string{`{"orvo":">=0.2.0","cage":">=9.0.0"}`, `{"unknown":">=0.2.0"}`, `{"orvo":17}`} {
		var engines Engines
		if err := json.Unmarshal([]byte(data), &engines); err == nil {
			t.Fatal("accepted invalid engine metadata", data)
		}
	}
	var engines Engines
	if err := json.Unmarshal([]byte(`{"cage":">=0.2.0"}`), &engines); err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(engines)
	if strings.Contains(string(encoded), "cage") {
		t.Fatal("third-party field became an Orvo API field")
	}
}
