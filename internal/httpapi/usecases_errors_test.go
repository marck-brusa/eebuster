package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	spinemodel "github.com/enbility/spine-go/model"
	"github.com/marck-brusa/eebuster/internal/eebusgo"
)

func TestAWriteTheDeviceDoesNotDeclareWritableIsUnprocessable(t *testing.T) {
	recorder := httptest.NewRecorder()
	refused := &eebusgo.FunctionNotWritableError{
		Feature:  spinemodel.FeatureTypeTypeLoadControl,
		Function: spinemodel.FunctionTypeLoadControlLimitListData,
	}

	writeUsecaseError(recorder, fmt.Errorf("write: %w", refused))

	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("reply is not JSON: %v", err)
	}
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusUnprocessableEntity)
	}
	if body["error"] != "function_not_writable" || body["feature"] != "LoadControl" || body["function"] != "loadControlLimitListData" {
		t.Errorf("body = %v", body)
	}
	if body["detail"] != refused.Error() {
		t.Errorf("detail = %q, want %q", body["detail"], refused.Error())
	}
}

func TestOtherUsecaseErrorsStayPeerErrors(t *testing.T) {
	recorder := httptest.NewRecorder()

	writeUsecaseError(recorder, fmt.Errorf("no reply"))

	if recorder.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusBadGateway)
	}
}

func TestThePhaseSeriesKeepsThePhasesOfTheEntityItRecords(t *testing.T) {
	metered := map[string]any{}
	metered["current_per_phase_a"] = []float64{16, 15.5}
	metered["current_by_phase_a"] = map[string]float64{"b": 16, "c": 15.5}
	metered["voltage_per_phase_v"] = []float64{231}
	metered["voltage_by_phase_v"] = map[string]float64{"a": 231, "ab": 400}
	snap := eebusgo.Snapshot{Monitoring: []map[string]any{{"power_w": 7000.0}, metered}}

	current, voltage, currentByPhase, voltageByPhase, _ := phaseSeries(snap)

	if !reflect.DeepEqual(current, []float64{16, 15.5}) || !reflect.DeepEqual(currentByPhase, map[string]float64{"b": 16, "c": 15.5}) {
		t.Errorf("current = %v, %v", current, currentByPhase)
	}
	if !reflect.DeepEqual(voltage, []float64{231}) || !reflect.DeepEqual(voltageByPhase, map[string]float64{"a": 231, "ab": 400}) {
		t.Errorf("voltage = %v, %v", voltage, voltageByPhase)
	}

	source := snapshotSource(snap)
	if !reflect.DeepEqual(source.CurrentByPhaseA, currentByPhase) || !reflect.DeepEqual(source.VoltageByPhaseV, voltageByPhase) {
		t.Errorf("snapshot source = %v, %v", source.CurrentByPhaseA, source.VoltageByPhaseV)
	}
}
