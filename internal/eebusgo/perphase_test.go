package eebusgo

import (
	"encoding/json"
	"reflect"
	"testing"

	spinemodel "github.com/enbility/spine-go/model"
)

func TestByPhaseNamesThePhaseOfEveryValue(t *testing.T) {
	values := map[spinemodel.ElectricalConnectionPhaseNameType]float64{}
	values[spinemodel.ElectricalConnectionPhaseNameTypeB] = 16
	values[spinemodel.ElectricalConnectionPhaseNameTypeC] = 15.5

	if got, want := byPhase(values), map[string]float64{"b": 16, "c": 15.5}; !reflect.DeepEqual(got, want) {
		t.Errorf("byPhase = %v, want %v", got, want)
	}
	// The array lists the phases present in the order a, b, c without naming them.
	if got, want := perPhase(values), []float64{16, 15.5}; !reflect.DeepEqual(got, want) {
		t.Errorf("perPhase = %v, want %v", got, want)
	}
}

func TestByPhaseKeepsPhaseToPhaseVoltages(t *testing.T) {
	values := map[spinemodel.ElectricalConnectionPhaseNameType]float64{}
	values[spinemodel.ElectricalConnectionPhaseNameTypeA] = 231
	values[spinemodel.ElectricalConnectionPhaseNameTypeAb] = 400

	if got, want := byPhase(values), map[string]float64{"a": 231, "ab": 400}; !reflect.DeepEqual(got, want) {
		t.Errorf("byPhase = %v, want %v", got, want)
	}
	if got, want := perPhase(values), []float64{231}; !reflect.DeepEqual(got, want) {
		t.Errorf("perPhase = %v, want %v", got, want)
	}
}

func TestByPhaseOfNoValueEncodesAsAnEmptyObject(t *testing.T) {
	data, err := json.Marshal(byPhase(nil))
	if err != nil || string(data) != "{}" {
		t.Errorf("byPhase(nil) encodes as %s, %v; want {}", data, err)
	}
}

func TestCombinedPhaseKeysTheValueAsAbc(t *testing.T) {
	if got, want := combinedPhase(32), map[string]float64{"abc": 32}; !reflect.DeepEqual(got, want) {
		t.Errorf("combinedPhase = %v, want %v", got, want)
	}
}
