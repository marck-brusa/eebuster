package eebusgo

import spinemodel "github.com/enbility/spine-go/model"

// restPhases is the order of the per-phase arrays in the REST shapes.
var restPhases = []spinemodel.ElectricalConnectionPhaseNameType{
	spinemodel.ElectricalConnectionPhaseNameTypeA,
	spinemodel.ElectricalConnectionPhaseNameTypeB,
	spinemodel.ElectricalConnectionPhaseNameTypeC,
}

// perPhase lists the values of phases a, b and c that upstream reports, in that order: the
// per-phase arrays of the REST shapes. Upstream keys its per-phase values by phase name;
// combined and phase-to-phase values are not part of these arrays. A phase without a value
// leaves no gap, so the array does not say which phase a value belongs to: byPhase does.
func perPhase(values map[spinemodel.ElectricalConnectionPhaseNameType]float64) []float64 {
	out := make([]float64, 0, len(restPhases))
	for _, phase := range restPhases {
		if value, present := values[phase]; present {
			out = append(out, value)
		}
	}
	return out
}

// byPhase keys the values upstream reports by the phase the device names: a, b and c, and
// for voltages also the phase-to-phase pairs ab, bc and ac. A vehicle that charges on phases
// b and c reads as b and c here, where perPhase lists the same values as its first two.
// No value encodes as {}, not null.
func byPhase(values map[spinemodel.ElectricalConnectionPhaseNameType]float64) map[string]float64 {
	out := make(map[string]float64, len(values))
	for phase, value := range values {
		out[string(phase)] = value
	}
	return out
}

// combinedPhase keys the one value of a device that measures all phases together.
func combinedPhase(value float64) map[string]float64 {
	return map[string]float64{string(spinemodel.ElectricalConnectionPhaseNameTypeAbc): value}
}

// phaseConstraints turns upstream's per-phase current limits (OPEV and OSCEV CurrentLimits)
// into the arrays of CurrentConstraints.
func phaseConstraints(minA, maxA, defaultA map[spinemodel.ElectricalConnectionPhaseNameType]float64, err error) ([]float64, []float64, []float64, error) {
	return perPhase(minA), perPhase(maxA), perPhase(defaultA), err
}
