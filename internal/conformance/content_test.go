package conformance

import (
	"strings"
	"testing"
)

// asClassifier turns a wrap()ped notification into a message with another classifier.
func asClassifier(frame []byte, classifier string) []byte {
	return []byte(strings.Replace(string(frame), `{"cmdClassifier":"notify"}`, `{"cmdClassifier":"`+classifier+`"}`, 1))
}

// Shapes devices have sent, each well-formed but missing an element the Resource Specification
// makes mandatory.
func TestIncompleteEntriesAreReported(t *testing.T) {
	cases := []struct {
		name    string
		cmd     string
		element string
	}{
		{"permitted value set entry carrying its identifiers only", `{"electricalConnectionPermittedValueSetListData":[{"electricalConnectionPermittedValueSetData":[[{"electricalConnectionId":0},{"parameterId":0},{"permittedValueSet":[[{"range":[[{"min":[{"number":0},{"scale":0}]},{"max":[{"number":11000},{"scale":0}]}]]}]]}],[{"electricalConnectionId":0},{"parameterId":1}]]}]}`, "permittedValueSet"},
		{"characteristic without its value", `{"electricalConnectionCharacteristicListData":[{"electricalConnectionCharacteristicData":[[{"electricalConnectionId":0},{"parameterId":0},{"characteristicId":0},{"characteristicContext":"entity"},{"characteristicType":"energyCapacityNominalMax"},{"unit":"Wh"}]]}]}`, "value"},
		{"measurement without value or error state", `{"measurementListData":[{"measurementData":[[{"measurementId":0},{"valueType":"value"},{"value":[{"number":16},{"scale":0}]}],[{"measurementId":1}]]}]}`, "value"},
		{"key values without their values", `{"deviceConfigurationKeyValueListData":[{"deviceConfigurationKeyValueData":[[{"keyId":0}],[{"keyId":1}]]}]}`, "value"},
		{"active limit without its value", `{"loadControlLimitListData":[{"loadControlLimitData":[[{"limitId":1},{"isLimitActive":true}]]}]}`, "value"},
		{"heartbeat without any element", `{"deviceDiagnosisHeartbeatData":[]}`, "deviceDiagnosisHeartbeatData"},
	}
	for _, c := range cases {
		findings := CheckFrame(wrap(c.cmd))
		if !hasRule(findings, "missing-element") {
			t.Errorf("%s: expected missing-element, got %v", c.name, rules(findings))
		}
		for _, f := range findings {
			if f.Rule == "missing-element" && !strings.HasSuffix(f.Path, c.element) {
				t.Errorf("%s: finding path %q does not end in %s", c.name, f.Path, c.element)
			}
		}
	}
}

// Complete data, and data the element rules exempt, must not be reported.
func TestCompleteOrExemptEntriesAreNotReported(t *testing.T) {
	cases := []struct {
		name  string
		frame []byte
	}{
		{"descriptions without commodityType, which is only recommended", wrap(`{"measurementDescriptionListData":[{"measurementDescriptionData":[[{"measurementId":4},{"measurementType":"percentage"},{"unit":"pct"},{"scopeType":"stateOfHealth"}],[{"measurementId":5},{"measurementType":"distance"},{"unit":"m"},{"scopeType":"travelRange"}]]}]}`)},
		{"measurement without value in error state", wrap(`{"measurementListData":[{"measurementData":[[{"measurementId":1},{"valueState":"error"}]]}]}`)},
		{"inactive limit without value", wrap(`{"loadControlLimitListData":[{"loadControlLimitData":[[{"limitId":1},{"isLimitActive":false}]]}]}`)},
		{"complete heartbeat", wrap(`{"deviceDiagnosisHeartbeatData":[{"timestamp":"2026-01-01T00:00:00Z"},{"heartbeatCounter":1},{"heartbeatTimeout":"PT1M"}]}`)},
		{"read with an empty heartbeat", asClassifier(wrap(`{"deviceDiagnosisHeartbeatData":[]}`), "read")},
		{"partial notification of an active limit", wrap(`{"filter":[[{"cmdControl":[{"partial":[]}]}]]},{"loadControlLimitListData":[{"loadControlLimitData":[[{"limitId":1},{"isLimitActive":true}]]}]}`)},
	}
	for _, c := range cases {
		if f := CheckFrame(c.frame); len(f) != 0 {
			t.Errorf("%s: reported %v", c.name, rules(f))
		}
	}
}

func TestMissingElementNamesTheEntryAndTheRule(t *testing.T) {
	findings := CheckFrame(asClassifier(wrap(`{"electricalConnectionPermittedValueSetListData":[{"electricalConnectionPermittedValueSetData":[[{"electricalConnectionId":0},{"parameterId":1}]]}]}`), "write"))
	if len(findings) != 1 || !strings.Contains(findings[0].Message, "parameterId 1") || findings[0].SpecRef != refPermittedValueSet {
		t.Fatalf("expected one finding for parameterId 1 citing Table 58, got %+v", findings)
	}
}
