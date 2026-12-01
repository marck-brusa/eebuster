package conformance

import (
	"fmt"
	"strings"
)

// The content checks report list entries that leave out an element the SPINE Resource
// Specification makes mandatory. The structural checks cannot see them: an entry that carries
// its identifiers and nothing else is well-formed JSON, yet the data it exists to publish never
// arrives, and a receiver that validates the element rules rejects the whole message.
//
// The element rules hold for complete data only. A cmd with a filter (a partial or delete
// exchange) may leave mandatory elements out and is not checked, and a read carries empty
// functions by design, so only replies, notifications and writes are checked.
const (
	refPermittedValueSet = "SPINE TS ResourceSpecification 1.3.0 §4.3.10.5.3 Table 58 (every entry states at least one permitted value set)"
	refCharacteristic    = "SPINE TS ResourceSpecification 1.3.0 §4.3.10.6.3 Table 59 (characteristicContext, characteristicType and value are mandatory)"
	refMeasurementValue  = "SPINE TS ResourceSpecification 1.3.0 §4.3.16.4.3 (an entry carries its value, or valueState error when none is available); SPINE IG 1.0.0 §3.1"
	refKeyValue          = "SPINE TS ResourceSpecification 1.3.0 §4.3.7.4.3 Table 38 (value is mandatory)"
	refLimitValue        = "SPINE TS ResourceSpecification 1.3.0 §4.3.15.7.3 Table 88 (value is mandatory while the limit is active)"
	refHeartbeat         = "SPINE TS ResourceSpecification 1.3.0 §4.3.8.5.2 (a heartbeat carries at least one element)"
)

// entryRule is one element the Resource Specification requires in the entries of a list
// function: in every entry, or in the entries for which required reports true. ids name the
// entry in a finding.
type entryRule struct {
	function string
	entry    string
	element  string
	ids      []string
	required func(map[string]any) bool
	specRef  string
}

// dataClassifiers are the classifiers whose functions carry data.
var dataClassifiers = map[string]bool{"reply": true, "notify": true, "write": true}

var characteristicIDs = []string{"electricalConnectionId", "parameterId", "characteristicId"}

var entryRules = []entryRule{
	{function: "electricalConnectionPermittedValueSetListData", entry: "electricalConnectionPermittedValueSetData", element: "permittedValueSet", ids: []string{"electricalConnectionId", "parameterId"}, required: always, specRef: refPermittedValueSet},
	{function: "electricalConnectionCharacteristicListData", entry: "electricalConnectionCharacteristicData", element: "characteristicContext", ids: characteristicIDs, required: always, specRef: refCharacteristic},
	{function: "electricalConnectionCharacteristicListData", entry: "electricalConnectionCharacteristicData", element: "characteristicType", ids: characteristicIDs, required: always, specRef: refCharacteristic},
	{function: "electricalConnectionCharacteristicListData", entry: "electricalConnectionCharacteristicData", element: "value", ids: characteristicIDs, required: always, specRef: refCharacteristic},
	{function: "measurementListData", entry: "measurementData", element: "value", ids: []string{"measurementId", "valueType"}, required: withoutErrorState, specRef: refMeasurementValue},
	{function: "deviceConfigurationKeyValueListData", entry: "deviceConfigurationKeyValueData", element: "value", ids: []string{"keyId"}, required: always, specRef: refKeyValue},
	{function: "loadControlLimitListData", entry: "loadControlLimitData", element: "value", ids: []string{"limitId"}, required: whileActive, specRef: refLimitValue},
}

func always(map[string]any) bool {
	return true
}

// whileActive: a limit needs its value only while it is active.
func whileActive(entry map[string]any) bool {
	active, _ := entry["isLimitActive"].(bool)
	return active
}

// withoutErrorState: a measurement entry without a value has to say so with valueState error.
func withoutErrorState(entry map[string]any) bool {
	state, _ := entry["valueState"].(string)
	return state != "error"
}

// checkContent runs the element rules on the cmds of a normalized message that carries data.
func checkContent(norm any) []Finding {
	var findings []Finding
	datagram := dig(norm, "data", "payload", "datagram")
	classifier, _ := dig(datagram, "header", "cmdClassifier").(string)
	if dataClassifiers[classifier] {
		for _, cmd := range elementList(dig(datagram, "payload", "cmd")) {
			if _, filtered := cmd["filter"]; !filtered {
				findings = append(findings, checkEntries(cmd)...)
				findings = append(findings, checkHeartbeat(cmd)...)
			}
		}
	}
	return findings
}

// checkEntries reports every entry of a list function that lacks an element its rule requires.
func checkEntries(cmd map[string]any) []Finding {
	var findings []Finding
	for _, rule := range entryRules {
		for i, entry := range elementList(dig(cmd, rule.function, rule.entry)) {
			if _, present := entry[rule.element]; !present && rule.required(entry) {
				path := fmt.Sprintf("$.datagram.payload.cmd.%s.%s[%d].%s", rule.function, rule.entry, i, rule.element)
				message := fmt.Sprintf("%s entry (%s) carries no %s; the entry is incomplete, and a receiver may reject the whole message", rule.entry, identify(entry, rule.ids), rule.element)
				findings = append(findings, Finding{Rule: "missing-element", Severity: SeverityError, Path: path, Message: message, SpecRef: rule.specRef})
			}
		}
	}
	return findings
}

// checkHeartbeat reports a heartbeat without any element, the reply of a device that is read
// before it has created its first heartbeat.
func checkHeartbeat(cmd map[string]any) []Finding {
	var findings []Finding
	heartbeat, present := cmd["deviceDiagnosisHeartbeatData"]
	if present && isEmpty(heartbeat) {
		message := "deviceDiagnosisHeartbeatData carries no element; a heartbeat states at least its timestamp, counter or timeout"
		findings = append(findings, Finding{Rule: "missing-element", Severity: SeverityError, Path: "$.datagram.payload.cmd.deviceDiagnosisHeartbeatData", Message: message, SpecRef: refHeartbeat})
	}
	return findings
}

// identify names an entry by the identifiers it carries, e.g. "electricalConnectionId 0, parameterId 1".
func identify(entry map[string]any, ids []string) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		if value, present := entry[id]; present {
			parts = append(parts, fmt.Sprintf("%s %v", id, value))
		}
	}
	return strings.Join(parts, ", ")
}

// isEmpty reports a normalized element without content: an empty array or object.
func isEmpty(v any) bool {
	empty := false
	switch x := v.(type) {
	case []any:
		empty = len(x) == 0
	case map[string]any:
		empty = len(x) == 0
	}
	return empty
}
