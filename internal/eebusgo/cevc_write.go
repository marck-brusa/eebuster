package eebusgo

import (
	"fmt"
	"time"

	"github.com/enbility/eebus-go/features/client"
	spinemodel "github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
)

// PowerLimitSlot is one step of a CEVC power limitation curve (scenario 2): the EV may draw at
// most PowerW for DurationS seconds, slots following each other from the curve's start.
type PowerLimitSlot struct {
	DurationS float64 `json:"duration_s"`
	PowerW    float64 `json:"power_w"`
}

// WritePowerLimits sends a power limitation curve to the EV entity behind ski.
//
// The SPINE write is built here instead of calling eebus-go's WritePowerLimits, which two
// things make unusable against a KEO device:
//
//   - it reads constraints[0] blindly. On a device whose first constraint belongs to the
//     singleDemand series -- one slot by definition -- every curve of more than one slot is
//     refused locally, before anything reaches the wire.
//   - it describes a slot only by its time period, while keo_uc_api treats a slot's duration as
//     mandatory and refuses the whole curve ("A mandatory element was not set for
//     PowerLimitationCurve").
//
// So the constraints of the writeable constraints series are used, and every slot carries its
// duration alongside the time period. The EV's answer to the write comes back with it.
func (c *CEVC) WritePowerLimits(ski string, slots []PowerLimitSlot, entityHint []uint) (DeviceResult, error) {
	entity, err := resolveEntity(c.uc.RemoteEntitiesScenarios(), ski, entityHint)
	if err != nil {
		return DeviceResult{}, err
	}
	if len(slots) == 0 {
		return DeviceResult{}, fmt.Errorf("slots must carry at least one entry")
	}
	for _, slot := range slots {
		if slot.DurationS <= 0 {
			return DeviceResult{}, fmt.Errorf("duration_s must be positive")
		}
	}

	timeSeries, err := client.NewTimeSeries(c.uc.LocalEntity, entity)
	if err != nil {
		return DeviceResult{}, fmt.Errorf("time series feature unavailable: %w", err)
	}
	filter := spinemodel.TimeSeriesDescriptionDataType{
		TimeSeriesType: util.Ptr(spinemodel.TimeSeriesTypeTypeConstraints),
	}
	descriptions, err := timeSeries.GetDescriptionsForFilter(filter)
	if err != nil || len(descriptions) == 0 {
		return DeviceResult{}, fmt.Errorf("device announces no writeable constraints time series")
	}
	seriesID := descriptions[0].TimeSeriesId
	if err := checkSlotCount(timeSeries, seriesID, len(slots)); err != nil {
		return DeviceResult{}, err
	}

	timeSeriesSlots := make([]spinemodel.TimeSeriesSlotType, 0, len(slots))
	total := time.Duration(0)
	for index, slot := range slots {
		duration := time.Duration(slot.DurationS * float64(time.Second))
		timeSeriesSlots = append(timeSeriesSlots, spinemodel.TimeSeriesSlotType{
			TimeSeriesSlotId: util.Ptr(spinemodel.TimeSeriesSlotIdType(index)), //nolint:gosec // slot count is bounded by the device's own constraint
			TimePeriod: &spinemodel.TimePeriodType{
				StartTime: spinemodel.NewAbsoluteOrRelativeTimeTypeFromDuration(total),
				EndTime:   spinemodel.NewAbsoluteOrRelativeTimeTypeFromDuration(total + duration),
			},
			Duration: spinemodel.NewDurationType(duration),
			MaxValue: spinemodel.NewScaledNumberType(slot.PowerW),
		})
		total += duration
	}

	counter, err := timeSeries.WriteData([]spinemodel.TimeSeriesDataType{{
		TimeSeriesId: seriesID,
		TimePeriod: &spinemodel.TimePeriodType{
			StartTime: spinemodel.NewAbsoluteOrRelativeTimeType("PT0S"),
			EndTime:   spinemodel.NewAbsoluteOrRelativeTimeTypeFromDuration(total),
		},
		TimeSeriesSlot: timeSeriesSlots,
	}})
	result := DeviceResult{Status: ResultNoAnswer}
	if err == nil && counter != nil {
		result = awaitResult(timeSeries, *counter)
	}
	return result, timeSeriesNotWritable(err)
}

// checkSlotCount enforces the slot count the device announced for this very series, so a curve
// that the device cannot hold is reported here rather than as an opaque refusal on the wire. A
// series without its own constraint is left unchecked: silence is not a limit of one.
func checkSlotCount(timeSeries *client.TimeSeries, seriesID *spinemodel.TimeSeriesIdType, count int) error {
	constraints, err := timeSeries.GetConstraints()
	if err != nil {
		return nil //nolint:nilerr // no constraints published means nothing to enforce
	}
	for _, constraint := range constraints {
		if constraint.TimeSeriesId != nil && seriesID != nil && *constraint.TimeSeriesId == *seriesID {
			if constraint.SlotCountMin != nil && count < int(*constraint.SlotCountMin) {
				return fmt.Errorf("device wants at least %d slots, %d given", *constraint.SlotCountMin, count)
			}
			if constraint.SlotCountMax != nil && count > int(*constraint.SlotCountMax) {
				return fmt.Errorf("device accepts at most %d slots, %d given", *constraint.SlotCountMax, count)
			}
		}
	}
	return nil
}

// PowerLimitCurve is the power limitation curve the EV holds (CEVC scenario 2): its
// constraints series, with the slot counts the EV accepts and the slots it reports.
type PowerLimitCurve struct {
	Entity       []uint                `json:"entity"`
	SeriesID     *uint                 `json:"series_id"`
	Writable     *bool                 `json:"writable"`
	SlotCountMin *uint                 `json:"slot_count_min"`
	SlotCountMax *uint                 `json:"slot_count_max"`
	Start        string                `json:"start,omitempty"`
	End          string                `json:"end,omitempty"`
	Slots        []PowerLimitSlotState `json:"slots"`
}

// PowerLimitSlotState is one slot of the curve as the EV reports it.
type PowerLimitSlotState struct {
	SlotID    *uint    `json:"slot_id"`
	Start     string   `json:"start,omitempty"`
	End       string   `json:"end,omitempty"`
	DurationS *float64 `json:"duration_s"`
	PowerW    *float64 `json:"power_w"`
}

// ReadPowerLimits requests the EV's time series descriptions, constraints and data, then
// reports its constraints series, the one a power limitation curve is written to.
func (c *CEVC) ReadPowerLimits(ski string, entityHint []uint) (PowerLimitCurve, error) {
	curve := PowerLimitCurve{Slots: []PowerLimitSlotState{}}
	entity, err := resolveEntity(c.uc.RemoteEntitiesScenarios(), ski, entityHint)
	var timeSeries *client.TimeSeries
	if err == nil {
		curve.Entity = entityAddress(entity)
		if timeSeries, err = client.NewTimeSeries(c.uc.LocalEntity, entity); err != nil {
			err = &NotFoundError{Detail: "the entity has no TimeSeries feature the testbench can reach"}
		}
	}
	if err == nil {
		refresh(
			readRequest{feature: timeSeries, send: func() (*spinemodel.MsgCounterType, error) {
				return timeSeries.RequestDescriptions(nil, nil)
			}},
			readRequest{feature: timeSeries, send: func() (*spinemodel.MsgCounterType, error) {
				return timeSeries.RequestConstraints(nil, nil)
			}},
			readRequest{feature: timeSeries, send: func() (*spinemodel.MsgCounterType, error) {
				return timeSeries.RequestData(nil, nil)
			}})
		curve = constraintsCurve(timeSeries, curve)
	}
	return curve, err
}

// constraintsCurve fills the curve from the EV's constraints series: its description, its
// constraints and its slots.
func constraintsCurve(timeSeries *client.TimeSeries, curve PowerLimitCurve) PowerLimitCurve {
	filter := spinemodel.TimeSeriesDescriptionDataType{TimeSeriesType: util.Ptr(spinemodel.TimeSeriesTypeTypeConstraints)}
	descriptions, err := timeSeries.GetDescriptionsForFilter(filter)
	if err == nil && len(descriptions) > 0 {
		description := descriptions[0]
		curve.SeriesID, curve.Writable = uintOf(description.TimeSeriesId), description.TimeSeriesWriteable
		curve.SlotCountMin, curve.SlotCountMax = slotCounts(timeSeries, description.TimeSeriesId)
		data, dataErr := timeSeries.GetDataForFilter(spinemodel.TimeSeriesDescriptionDataType{TimeSeriesId: description.TimeSeriesId})
		if dataErr == nil && len(data) > 0 {
			if data[0].TimePeriod != nil {
				curve.Start, curve.End = deref(data[0].TimePeriod.StartTime), deref(data[0].TimePeriod.EndTime)
			}
			for _, slot := range data[0].TimeSeriesSlot {
				curve.Slots = append(curve.Slots, slotState(slot))
			}
		}
	}
	return curve
}

func slotCounts(timeSeries *client.TimeSeries, seriesID *spinemodel.TimeSeriesIdType) (*uint, *uint) {
	var countMin, countMax *uint
	constraints, err := timeSeries.GetConstraints()
	if err == nil && seriesID != nil {
		for _, constraint := range constraints {
			if constraint.TimeSeriesId != nil && *constraint.TimeSeriesId == *seriesID {
				countMin, countMax = uintOf(constraint.SlotCountMin), uintOf(constraint.SlotCountMax)
			}
		}
	}
	return countMin, countMax
}

// slotState is a slot as the EV reports it.
func slotState(slot spinemodel.TimeSeriesSlotType) PowerLimitSlotState {
	state := PowerLimitSlotState{SlotID: uintOf(slot.TimeSeriesSlotId), PowerW: scaled(slot.MaxValue), DurationS: slotDuration(slot)}
	if slot.TimePeriod != nil {
		state.Start, state.End = deref(slot.TimePeriod.StartTime), deref(slot.TimePeriod.EndTime)
	}
	return state
}

// slotDuration is a slot's own duration, else the span of its time period when both ends are
// relative times.
func slotDuration(slot spinemodel.TimeSeriesSlotType) *float64 {
	var seconds *float64
	if slot.Duration != nil {
		if d, err := slot.Duration.GetTimeDuration(); err == nil {
			seconds = util.Ptr(d.Seconds())
		}
	} else if slot.TimePeriod != nil && slot.TimePeriod.StartTime != nil && slot.TimePeriod.EndTime != nil {
		start, startErr := slot.TimePeriod.StartTime.GetTimeDuration()
		end, endErr := slot.TimePeriod.EndTime.GetTimeDuration()
		if startErr == nil && endErr == nil {
			seconds = util.Ptr((end - start).Seconds())
		}
	}
	return seconds
}
