package httpapi

import (
	"net/http"
	"strconv"

	"github.com/marck-brusa/eebuster/internal/eebusgo"
	"github.com/marck-brusa/eebuster/internal/telemetry"
)

func (s *Server) handlePeerProfile(w http.ResponseWriter, r *http.Request) {
	profile, err := s.stack.PeerProfile(r.PathValue("ski"))
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

// handlePeerManufacturer reads the manufacturer data of every entity of the peer.
func (s *Server) handlePeerManufacturer(w http.ResponseWriter, r *http.Request) {
	if entities, err := s.stack.PeerManufacturer(r.PathValue("ski")); err != nil {
		writeUsecaseError(w, err)
	} else {
		writeJSON(w, http.StatusOK, map[string]any{"entities": entities})
	}
}

// handlePeerSubscriptions lists what the peer subscribed to on our side: a device that
// implements a use case's heartbeat or error-state scenario holds a subscription to our
// DeviceDiagnosis feature.
func (s *Server) handlePeerSubscriptions(w http.ResponseWriter, r *http.Request) {
	if subs, subscribers, err := s.stack.PeerSubscriptions(r.PathValue("ski")); err != nil {
		writeUsecaseError(w, err)
	} else {
		writeJSON(w, http.StatusOK, map[string]any{"subscriptions": subs, "server_feature_subscribers": subscribers})
	}
}

func (s *Server) handleEnergySnapshot(w http.ResponseWriter, r *http.Request) {
	ski := r.PathValue("ski")
	snap, err := s.stack.EnergySnapshot(ski)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

// snapshotSource adapts an eebusgo.Snapshot to telemetry.SnapshotSource -- kept as an
// explicit mapping, not a shared type, so telemetry stays independent of eebusgo (see
// telemetry.SnapshotSource's doc comment).
func snapshotSource(snap eebusgo.Snapshot) telemetry.SnapshotSource {
	current, voltage, currentByPhase, voltageByPhase, soc := phaseSeries(snap)
	evCurrent, evPower, evCurrentByPhase, evPowerByPhase, evEnergy := evSeries(snap)
	source := telemetry.SnapshotSource{
		Ts: snap.Ts, ConsumptionW: snap.Power.ConsumptionW, GridW: snap.Power.GridW,
		PVW: snap.Power.PVW, BatteryW: snap.Power.BatteryW, EVW: snap.Power.EVW,
		ConsumptionLimitW: snap.Limits.ConsumptionW, ProductionLimitW: snap.Limits.ProductionW,
		EVConnectedCount: snap.EV.ConnectedCount, EVChargingCount: snap.EV.ChargingCount,
		CurrentPerPhaseA: current, VoltagePerPhaseV: voltage, StateOfCharge: soc,
		EVCurrentPerPhaseA: evCurrent, EVPowerPerPhaseW: evPower, EVEnergyChargedWh: evEnergy,
	}
	source.CurrentByPhaseA, source.VoltageByPhaseV = currentByPhase, voltageByPhase
	source.EVCurrentByPhaseA, source.EVPowerByPhaseW = evCurrentByPhase, evPowerByPhase
	return source
}

// evSeries takes the first vehicle's own EVCEM measurements, so the chart can show what the EV
// draws next to what the pad meters. Each array comes with the same values keyed by phase.
func evSeries(snap eebusgo.Snapshot) (current, power []float64, currentByPhase, powerByPhase map[string]float64, energy *float64) {
	for _, ev := range snap.EV.Vehicles {
		if current == nil && len(ev.CurrentPerPhaseA) > 0 {
			current, currentByPhase = ev.CurrentPerPhaseA, ev.CurrentByPhaseA
		}
		if power == nil && len(ev.PowerPerPhaseW) > 0 {
			power, powerByPhase = ev.PowerPerPhaseW, ev.PowerByPhaseW
		}
		if energy == nil && ev.EnergyChargedWh != nil {
			energy = ev.EnergyChargedWh
		}
	}
	return current, power, currentByPhase, powerByPhase, energy
}

// phaseSeries picks the per-phase current and voltage to record, preferring the metered
// side (MPC/MGCP, present whenever the device meters at all) and falling back to the EV's
// own charging measurements (EVCEM), which exist only during a session. Recording one
// series per sample keeps the history a flat time series -- the chart draws phases, not
// entities, and a device metering the same phases twice would otherwise double the lines.
// Each array comes with the same values keyed by phase, taken from the same entity.
func phaseSeries(snap eebusgo.Snapshot) (current, voltage []float64, currentByPhase, voltageByPhase map[string]float64, soc *float64) {
	take := func(entries []map[string]any) {
		for _, fields := range entries {
			if current == nil {
				if v, ok := fields["current_per_phase_a"].([]float64); ok && len(v) > 0 {
					current = v
					currentByPhase, _ = fields["current_by_phase_a"].(map[string]float64)
				}
			}
			if voltage == nil {
				if v, ok := fields["voltage_per_phase_v"].([]float64); ok && len(v) > 0 {
					voltage = v
					voltageByPhase, _ = fields["voltage_by_phase_v"].(map[string]float64)
				}
			}
		}
	}
	take(snap.Monitoring)
	take(snap.Grid)
	for _, ev := range snap.EV.Vehicles {
		if current == nil && len(ev.CurrentPerPhaseA) > 0 {
			current, currentByPhase = ev.CurrentPerPhaseA, ev.CurrentByPhaseA
		}
		// One SoC per sample: the first vehicle reporting one. Several EVs on one peer is
		// rare enough that a single line beats an unbounded set of them.
		if soc == nil && ev.StateOfCharge != nil {
			soc = ev.StateOfCharge
		}
	}
	return current, voltage, currentByPhase, voltageByPhase, soc
}

func (s *Server) handleEnergyHistory(w http.ResponseWriter, r *http.Request) {
	ski := r.PathValue("ski")
	seconds := 3600.0
	if raw := r.URL.Query().Get("seconds"); raw != "" {
		if n, err := strconv.ParseFloat(raw, 64); err == nil {
			seconds = n
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ski": ski, "seconds": seconds, "samples": s.telemetry.History(ski, seconds),
	})
}

func (s *Server) handleEnergyHistoryClear(w http.ResponseWriter, r *http.Request) {
	ski := r.PathValue("ski")
	s.telemetry.Clear(ski)
	writeJSON(w, http.StatusOK, map[string]string{"cleared": ski})
}
