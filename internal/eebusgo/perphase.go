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
// combined and phase-to-phase values are not part of these arrays.
func perPhase(values map[spinemodel.ElectricalConnectionPhaseNameType]float64) []float64 {
	out := make([]float64, 0, len(restPhases))
	for _, phase := range restPhases {
		if value, present := values[phase]; present {
			out = append(out, value)
		}
	}
	return out
}

// phaseConstraints turns upstream's per-phase current limits (OPEV and OSCEV CurrentLimits)
// into the arrays of CurrentConstraints.
func phaseConstraints(minA, maxA, defaultA map[spinemodel.ElectricalConnectionPhaseNameType]float64, err error) ([]float64, []float64, []float64, error) {
	return perPhase(minA), perPhase(maxA), perPhase(defaultA), err
}
