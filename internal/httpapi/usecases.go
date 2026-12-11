package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/marck-brusa/eebuster/internal/eebusgo"
)

func (s *Server) registerUsecaseRoutes() {
	s.mux.HandleFunc("GET /api/v1/lpc/{ski}/limit", s.handleLPCReadLimit)
	s.mux.HandleFunc("PUT /api/v1/lpc/{ski}/limit", s.handleLPCWriteLimit)
	s.mux.HandleFunc("GET /api/v1/lpc/{ski}/failsafe", s.handleLPCReadFailsafe)
	s.mux.HandleFunc("PUT /api/v1/lpc/{ski}/failsafe", s.handleLPCWriteFailsafe)
	s.mux.HandleFunc("GET /api/v1/lpc/{ski}/nominal-max", s.handleLPCNominalMax)
	s.mux.HandleFunc("POST /api/v1/lpc/heartbeat/start", s.handleLPCHeartbeatStart)
	s.mux.HandleFunc("POST /api/v1/lpc/heartbeat/stop", s.handleLPCHeartbeatStop)
	s.mux.HandleFunc("GET /api/v1/lpc/{ski}/heartbeat", s.handleLPCHeartbeatStatus)
	s.mux.HandleFunc("GET /api/v1/heartbeat", s.handleHeartbeatState)
	s.mux.HandleFunc("PUT /api/v1/heartbeat", s.handleHeartbeatCadence)

	s.mux.HandleFunc("GET /api/v1/lpp/{ski}/limit", s.handleLPPReadLimit)
	s.mux.HandleFunc("PUT /api/v1/lpp/{ski}/limit", s.handleLPPWriteLimit)
	s.mux.HandleFunc("GET /api/v1/lpp/{ski}/failsafe", s.handleLPPReadFailsafe)
	s.mux.HandleFunc("PUT /api/v1/lpp/{ski}/failsafe", s.handleLPPWriteFailsafe)
	s.mux.HandleFunc("GET /api/v1/lpp/{ski}/nominal-max", s.handleLPPNominalMax)

	s.mux.HandleFunc("GET /api/v1/mpc/{ski}", s.handleMPCRead)
	s.mux.HandleFunc("GET /api/v1/opev/{ski}", s.handleOPEVRead)
	s.mux.HandleFunc("PUT /api/v1/opev/{ski}/limits", s.handleOPEVWriteLimits)
	s.mux.HandleFunc("GET /api/v1/oscev/{ski}", s.handleOSCEVRead)
	s.mux.HandleFunc("PUT /api/v1/oscev/{ski}/limits", s.handleOSCEVWriteLimits)
	s.mux.HandleFunc("GET /api/v1/cevc/{ski}/power-limits", s.handleCEVCReadPowerLimits)
	s.mux.HandleFunc("PUT /api/v1/cevc/{ski}/power-limits", s.handleCEVCWritePowerLimits)
	s.mux.HandleFunc("GET /api/v1/evcs/{ski}", s.handleEVCSRead)
	s.mux.HandleFunc("PUT /api/v1/evcs/{ski}/summary", s.handleEVCSWriteSummary)
	s.mux.HandleFunc("GET /api/v1/ohpcf/{ski}", s.handleOHPCFRead)
	s.mux.HandleFunc("GET /api/v1/evsecc/{ski}", s.handleEVSECCRead)
	s.mux.HandleFunc("GET /api/v1/evsoc/{ski}", s.handleEVSOCRead)
	s.mux.HandleFunc("POST /api/v1/opev/heartbeat/start", s.handleOPEVHeartbeatStart)
	s.mux.HandleFunc("POST /api/v1/opev/heartbeat/stop", s.handleOPEVHeartbeatStop)
	s.mux.HandleFunc("PUT /api/v1/opev/operating-state", s.handleOPEVOperatingState)
	s.mux.HandleFunc("POST /api/v1/oscev/heartbeat/start", s.handleOSCEVHeartbeatStart)
	s.mux.HandleFunc("POST /api/v1/oscev/heartbeat/stop", s.handleOSCEVHeartbeatStop)
	s.mux.HandleFunc("PUT /api/v1/oscev/operating-state", s.handleOSCEVOperatingState)
	s.mux.HandleFunc("GET /api/v1/mgcp/{ski}", s.handleMGCPRead)
}

// entityHint parses ?entity=1 or ?entity=1,2, matching routes_lpc.py's _parse_entity_hint.
func entityHint(r *http.Request) ([]uint, error) {
	raw := r.URL.Query().Get("entity")
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	out := make([]uint, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return nil, err
		}
		out = append(out, uint(n))
	}
	return out, nil
}

// writeUsecaseError maps use-case errors to the same status codes app.py's exception
// handlers used: entity ambiguity -> 409 with candidates, not-found -> 404, anything else
// (a real upstream/SPINE error) -> 502, matching "peer_rpc_error" semantics. A current limit
// on phases the device does not declare is the caller's mistake, not the peer's -> 422. So is
// a write to a function the device does not declare writable, which is never sent -> 422. A
// request the specification does not allow is refused before anything is sent -> 400.
func writeUsecaseError(w http.ResponseWriter, err error) {
	var notWritable *eebusgo.FunctionNotWritableError
	var invalid *eebusgo.InvalidRequestError
	var ambiguous *eebusgo.EntityAmbiguousError
	var notFound *eebusgo.NotFoundError
	var phase *eebusgo.PhaseNotDeclaredError
	status, body := http.StatusBadGateway, any(map[string]string{"error": "peer_rpc_error", "detail": err.Error()})
	switch {
	case errors.As(err, &notWritable):
		status, body = http.StatusUnprocessableEntity, map[string]any{
			"error": "function_not_writable", "detail": notWritable.Error(),
			"feature": notWritable.Feature, "function": notWritable.Function,
		}
	case errors.As(err, &invalid):
		status, body = http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": invalid.Detail}
	case errors.As(err, &ambiguous):
		status, body = http.StatusConflict, map[string]any{
			"error": "entity_ambiguous", "ski": ambiguous.SKI, "candidates": ambiguous.Candidates,
		}
	case errors.As(err, &notFound):
		status, body = http.StatusNotFound, map[string]string{"error": "not_found", "detail": notFound.Detail}
	case errors.As(err, &phase):
		status, body = http.StatusUnprocessableEntity, map[string]any{
			"error": "phase_not_declared", "detail": phase.Error(), "requested": phase.Requested, "declared": phase.Declared,
		}
	}
	writeJSON(w, status, body)
}

func decodeBody(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

func (s *Server) handleLPCReadLimit(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	limit, err := s.stack.LPC().ReadLimit(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, limit)
}

func (s *Server) handleLPCWriteLimit(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	var body eebusgo.LoadLimit
	if err := decodeBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": err.Error()})
		return
	}
	if err := s.stack.LPC().WriteLimit(r.PathValue("ski"), body, hint); err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "sent": body})
}

func (s *Server) handleLPCReadFailsafe(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	failsafe, err := s.stack.LPC().ReadFailsafe(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, failsafe)
}

func (s *Server) handleLPCWriteFailsafe(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	var body eebusgo.FailsafeLimit
	if err := decodeBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": err.Error()})
		return
	}
	// ?unchecked=true sends a duration outside 2-24 h as is, to test the device's range check.
	unchecked := r.URL.Query().Get("unchecked") == "true"
	if err := s.stack.LPC().WriteFailsafe(r.PathValue("ski"), body, hint, unchecked); err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "sent": body})
}

func (s *Server) handleLPCNominalMax(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	value, err := s.stack.LPC().NominalMax(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]float64{"value_w": value})
}

// heartbeatCadenceBody sets our heartbeat's cadence. interval_s may be left out: the
// heartbeat then goes out 2 s before each timeout, as the stack sends it.
type heartbeatCadenceBody struct {
	TimeoutS  float64 `json:"timeout_s"`
	IntervalS float64 `json:"interval_s"`
}

func (s *Server) handleHeartbeatState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.stack.Heartbeat().State())
}

// handleHeartbeatCadence changes how often our heartbeat goes out and the timeout it
// announces, e.g. {"timeout_s": 60, "interval_s": 60} as a VDE FNN control box sends it, and
// {"timeout_s": 4} back to the stack's default.
func (s *Server) handleHeartbeatCadence(w http.ResponseWriter, r *http.Request) {
	var body heartbeatCadenceBody
	if err := decodeBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": err.Error()})
		return
	}
	seconds := func(v float64) time.Duration { return time.Duration(v * float64(time.Second)) }
	if err := s.stack.Heartbeat().SetCadence(seconds(body.IntervalS), seconds(body.TimeoutS)); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_cadence", "detail": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.stack.Heartbeat().State())
}

func (s *Server) handleLPCHeartbeatStart(w http.ResponseWriter, r *http.Request) {
	s.stack.LPC().StartHeartbeat()
	writeJSON(w, http.StatusOK, map[string]string{"heartbeat": "started"})
}

func (s *Server) handleLPCHeartbeatStop(w http.ResponseWriter, r *http.Request) {
	s.stack.LPC().StopHeartbeat()
	writeJSON(w, http.StatusOK, map[string]string{"heartbeat": "stopped"})
}

func (s *Server) handleLPCHeartbeatStatus(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	within, err := s.stack.LPC().HeartbeatStatus(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	out := map[string]any{"within_duration": within}
	if timeout, ok, err := s.stack.LPC().HeartbeatTimeout(r.PathValue("ski"), hint); err == nil && ok {
		out["heartbeat_timeout_s"] = timeout.Seconds()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleLPPReadLimit(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	limit, err := s.stack.LPP().ReadLimit(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, limit)
}

func (s *Server) handleLPPWriteLimit(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	var body eebusgo.LoadLimit
	if err := decodeBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": err.Error()})
		return
	}
	if err := s.stack.LPP().WriteLimit(r.PathValue("ski"), body, hint); err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "sent": body})
}

func (s *Server) handleLPPReadFailsafe(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	failsafe, err := s.stack.LPP().ReadFailsafe(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, failsafe)
}

func (s *Server) handleLPPWriteFailsafe(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	var body eebusgo.FailsafeLimit
	if err := decodeBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": err.Error()})
		return
	}
	if err := s.stack.LPP().WriteFailsafe(r.PathValue("ski"), body, hint); err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "sent": body})
}

func (s *Server) handleLPPNominalMax(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	value, err := s.stack.LPP().NominalMax(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]float64{"value_w": value})
}

func (s *Server) handleMPCRead(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	result, err := s.stack.MPC().Read(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleMGCPRead(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	result, err := s.stack.MGCP().Read(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// Per-phase charging-current limits. OPEV writes obligations (overload protection: the EV
// must not exceed them), OSCEV writes recommendations (self-consumption optimization: the EV
// may follow them). Same request/response shapes, deliberately.

type phaseLimitsBody struct {
	Limits []eebusgo.PhaseLimit `json:"limits"`
}

func (s *Server) handleOPEVRead(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	result, err := s.stack.OPEV().Read(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleOPEVWriteLimits(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	var body phaseLimitsBody
	if err := decodeBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": err.Error()})
		return
	}
	sent, err := s.stack.OPEV().WriteLimits(r.PathValue("ski"), body.Limits, hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "sent": sent})
}

func (s *Server) handleOSCEVRead(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	result, err := s.stack.OSCEV().Read(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleOSCEVWriteLimits(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	var body phaseLimitsBody
	if err := decodeBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": err.Error()})
		return
	}
	sent, err := s.stack.OSCEV().WriteLimits(r.PathValue("ski"), body.Limits, hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "sent": sent})
}

func (s *Server) handleOHPCFRead(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	result, err := s.stack.OHPCF().Read(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// EVSE station identity (EVSECC scenarios 1+2): manufacturer data and operating state.

func (s *Server) handleEVSECCRead(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
		return
	}
	result, err := s.stack.EVSECC().Read(r.PathValue("ski"), hint)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// handleEVSOCRead returns the vehicle's EV State of Charge data per scenario, each value with
// the description the vehicle published for it.
func (s *Server) handleEVSOCRead(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err == nil {
		var reading eebusgo.EVSOCReading
		if reading, err = s.stack.EVSOC().Read(r.PathValue("ski"), hint); err == nil {
			writeJSON(w, http.StatusOK, reading)
		} else {
			writeUsecaseError(w, err)
		}
	} else {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
	}
}

// OPEV/OSCEV scenario 2 and 3 controls: our heartbeat towards the EV, and our announced
// operating state. Both are local-side operations (no target entity): the EV observes them
// and must fall back to a safe current when the heartbeat stays away >4s (OPEV-005) or a
// failure state is announced (OPEV-007).

type operatingStateBody struct {
	Failure bool `json:"failure"`
}

func (s *Server) handleOPEVHeartbeatStart(w http.ResponseWriter, r *http.Request) {
	s.stack.OPEV().StartHeartbeat()
	writeJSON(w, http.StatusOK, map[string]any{"heartbeat": "started"})
}

func (s *Server) handleOPEVHeartbeatStop(w http.ResponseWriter, r *http.Request) {
	s.stack.OPEV().StopHeartbeat()
	writeJSON(w, http.StatusOK, map[string]any{"heartbeat": "stopped"})
}

func (s *Server) handleOPEVOperatingState(w http.ResponseWriter, r *http.Request) {
	var body operatingStateBody
	if err := decodeBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": err.Error()})
		return
	}
	if err := s.stack.OPEV().SetOperatingState(body.Failure); err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "failure": body.Failure})
}

func (s *Server) handleOSCEVHeartbeatStart(w http.ResponseWriter, r *http.Request) {
	s.stack.OSCEV().StartHeartbeat()
	writeJSON(w, http.StatusOK, map[string]any{"heartbeat": "started"})
}

func (s *Server) handleOSCEVHeartbeatStop(w http.ResponseWriter, r *http.Request) {
	s.stack.OSCEV().StopHeartbeat()
	writeJSON(w, http.StatusOK, map[string]any{"heartbeat": "stopped"})
}

func (s *Server) handleOSCEVOperatingState(w http.ResponseWriter, r *http.Request) {
	var body operatingStateBody
	if err := decodeBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": err.Error()})
		return
	}
	if err := s.stack.OSCEV().SetOperatingState(body.Failure); err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "failure": body.Failure})
}

// CEVC scenario 2: a power limitation curve for the EV.

type powerLimitSlotsBody struct {
	Slots []eebusgo.PowerLimitSlot `json:"slots"`
}

// handleCEVCWritePowerLimits answers with the curve as sent and the EV's answer to the write
// in device_result; accepted only says that the testbench sent it.
func (s *Server) handleCEVCWritePowerLimits(w http.ResponseWriter, r *http.Request) {
	hint, hintErr := entityHint(r)
	var body powerLimitSlotsBody
	bodyErr := decodeBody(r, &body)
	switch {
	case hintErr != nil:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": hintErr.Error()})
	case bodyErr != nil:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": bodyErr.Error()})
	default:
		if result, err := s.stack.CEVC().WritePowerLimits(r.PathValue("ski"), body.Slots, hint); err == nil {
			writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "sent": body.Slots, "device_result": result})
		} else {
			writeUsecaseError(w, err)
		}
	}
}

func (s *Server) handleCEVCReadPowerLimits(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err == nil {
		var curve eebusgo.PowerLimitCurve
		if curve, err = s.stack.CEVC().ReadPowerLimits(r.PathValue("ski"), hint); err == nil {
			writeJSON(w, http.StatusOK, curve)
		} else {
			writeUsecaseError(w, err)
		}
	} else {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
	}
}

// EVCS scenario 1: the station's bills, and a charging session summary for one of them.

func (s *Server) handleEVCSRead(w http.ResponseWriter, r *http.Request) {
	hint, err := entityHint(r)
	if err == nil {
		var reading eebusgo.EVCSReading
		if reading, err = s.stack.EVCS().Read(r.PathValue("ski"), hint); err == nil {
			writeJSON(w, http.StatusOK, reading)
		} else {
			writeUsecaseError(w, err)
		}
	} else {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": err.Error()})
	}
}

// handleEVCSWriteSummary answers with the bill as sent and the station's answer to the write
// in device_result; accepted only says that the testbench sent it.
func (s *Server) handleEVCSWriteSummary(w http.ResponseWriter, r *http.Request) {
	hint, hintErr := entityHint(r)
	var body eebusgo.ChargingSummary
	bodyErr := decodeBody(r, &body)
	switch {
	case hintErr != nil:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_entity_hint", "detail": hintErr.Error()})
	case bodyErr != nil:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "detail": bodyErr.Error()})
	default:
		if written, err := s.stack.EVCS().WriteSummary(r.PathValue("ski"), body, hint); err == nil {
			writeJSON(w, http.StatusOK, written)
		} else {
			writeUsecaseError(w, err)
		}
	}
}
