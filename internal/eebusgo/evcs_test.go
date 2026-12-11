package eebusgo

import (
	"errors"
	"testing"

	spineapi "github.com/enbility/spine-go/api"
	spinemodel "github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
)

func TestChargingSummaryBillFollowsTheSpecificationLayout(t *testing.T) {
	bill, err := chargingSummaryBill(ChargingSummary{
		EnergyWh: 12345.6, Cost: 4.35, DurationS: 3600, SelfProducedEnergyPct: 30, SelfProducedCostPct: 12.5,
	})
	if err != nil {
		t.Fatal(err)
	}
	out := billFromData(bill)
	if out.BillType != "chargingSummary" || out.BillID != nil {
		t.Fatalf("bill type or id wrong: %+v", out)
	}
	total := out.Total
	if total == nil || total.Unit != "Wh" || *total.Value != 12345.6 {
		t.Fatalf("total energy wrong: %+v", total)
	}
	if total.CostType != "absolutePrice" || total.Currency != "EUR" || *total.Cost != 4.35 {
		t.Fatalf("total cost wrong: %+v", total)
	}
	if total.Start != "-PT1H" || total.End != "PT0S" {
		t.Fatalf("time period wrong: %q to %q", total.Start, total.End)
	}
	if len(out.Positions) != 2 {
		t.Fatalf("want a grid and a self-produced position, got %+v", out.Positions)
	}
	grid, own := out.Positions[0], out.Positions[1]
	if grid.PositionType != "gridElectricEnergy" || *grid.ValuePercentage != 70 || *grid.CostPercentage != 87.5 {
		t.Fatalf("grid share wrong: %+v", grid)
	}
	if own.PositionType != "selfProducedElectricEnergy" || *own.ValuePercentage != 30 || *own.CostPercentage != 12.5 {
		t.Fatalf("self-produced share wrong: %+v", own)
	}
	if *grid.PositionID == *own.PositionID {
		t.Fatalf("positions share the id %d", *grid.PositionID)
	}
}

func TestChargingSummaryBillWithoutDurationHasNoTimePeriod(t *testing.T) {
	bill, err := chargingSummaryBill(ChargingSummary{EnergyWh: 1000, Cost: 0.3, Currency: "CHF"})
	if err != nil {
		t.Fatal(err)
	}
	if bill.Total.TimePeriod != nil || *bill.Total.Cost.Currency != "CHF" {
		t.Fatalf("want no time period and the given currency: %+v", bill.Total)
	}
}

func TestChargingSummaryBillRefusesWhatTheSpecificationForbids(t *testing.T) {
	cases := map[string]ChargingSummary{
		"negative energy":   {EnergyWh: -1},
		"negative cost":     {Cost: -0.01},
		"negative duration": {DurationS: -1},
		"share above 100":   {SelfProducedEnergyPct: 120},
		"negative share":    {SelfProducedCostPct: -5},
		"lower-case code":   {Currency: "eur"},
		"long code":         {Currency: "EURO"},
	}
	for name, summary := range cases {
		_, err := chargingSummaryBill(summary)
		var invalid *InvalidRequestError
		if !errors.As(err, &invalid) {
			t.Errorf("%s: want an InvalidRequestError, got %v", name, err)
		}
	}
}

func TestScaledNumberRoundsInsteadOfCutting(t *testing.T) {
	cases := []struct {
		value  float64
		number spinemodel.NumberType
		scale  spinemodel.ScaleType
	}{
		{12.35, 1235, -2},
		{1.15, 115, -2},
		{0.1, 1, -1},
		{3, 3, 0},
		{0, 0, 0},
		{87.5, 875, -1},
		{1.23456, 12346, -4},
	}
	for _, c := range cases {
		got := scaledNumber(c.value)
		if *got.Number != c.number || *got.Scale != c.scale {
			t.Errorf("%v: got %d e%d, want %d e%d", c.value, *got.Number, *got.Scale, c.number, c.scale)
		}
	}
}

func TestPickBillID(t *testing.T) {
	id := func(n uint) *uint { return &n }
	descriptions := []EVCSBillDescription{
		{BillID: id(1), Writeable: util.Ptr(false), UpdateRequired: util.Ptr(true)},
		{BillID: id(2), Writeable: util.Ptr(true), SupportedTypes: []string{"otherType"}, UpdateRequired: util.Ptr(true)},
		{BillID: id(3), Writeable: util.Ptr(true)},
		{BillID: id(4), Writeable: util.Ptr(true), SupportedTypes: []string{"chargingSummary"}, UpdateRequired: util.Ptr(true)},
	}
	cases := []struct {
		name      string
		requested *uint
		described []EVCSBillDescription
		want      spinemodel.BillIdType
		fails     bool
	}{
		{"asked for wins", id(1), descriptions, 1, false},
		{"the bill the station asks a summary for", nil, descriptions, 4, false},
		{"else the first writable bill", nil, descriptions[:3], 3, false},
		{"nothing writable", nil, descriptions[:2], 0, true},
		{"nothing described", nil, nil, 0, true},
		{"asked for without descriptions", id(7), nil, 7, false},
	}
	for _, c := range cases {
		got, err := pickBillID(c.requested, c.described)
		if (err != nil) != c.fails || got != c.want {
			t.Errorf("%s: got %d, %v", c.name, got, err)
		}
	}
}

func TestReplaceBillKeepsTheOtherBills(t *testing.T) {
	bill := func(id spinemodel.BillIdType, billType spinemodel.BillTypeType) spinemodel.BillDataType {
		return spinemodel.BillDataType{BillId: util.Ptr(id), BillType: util.Ptr(billType)}
	}
	list := &spinemodel.BillListDataType{BillData: []spinemodel.BillDataType{bill(0, "old"), bill(1, "other")}}
	replaced := replaceBill(list, bill(0, spinemodel.BillTypeTypeChargingSummary))
	if len(replaced) != 2 || *replaced[0].BillType != spinemodel.BillTypeTypeChargingSummary || *replaced[1].BillType != "other" {
		t.Fatalf("replace wrong: %+v", replaced)
	}
	added := replaceBill(list, bill(5, spinemodel.BillTypeTypeChargingSummary))
	if len(added) != 3 || *added[2].BillId != 5 {
		t.Fatalf("add wrong: %+v", added)
	}
	if fresh := replaceBill(nil, bill(0, "x")); len(fresh) != 1 {
		t.Fatalf("an empty list takes the bill: %+v", fresh)
	}
}

func TestBillDescriptionsCarryTheirConstraints(t *testing.T) {
	descriptions := &spinemodel.BillDescriptionListDataType{BillDescriptionData: []spinemodel.BillDescriptionDataType{{
		BillId: util.Ptr(spinemodel.BillIdType(0)), BillWriteable: util.Ptr(true), UpdateRequired: util.Ptr(true),
		SupportedBillType: []spinemodel.BillTypeType{spinemodel.BillTypeTypeChargingSummary},
	}}}
	constraints := &spinemodel.BillConstraintsListDataType{BillConstraintsData: []spinemodel.BillConstraintsDataType{{
		BillId: util.Ptr(spinemodel.BillIdType(0)), PositionCountMax: util.Ptr(spinemodel.BillPositionCountType(2)),
	}}}
	got := billDescriptions(descriptions, constraints)
	if len(got) != 1 || *got[0].BillID != 0 || !isTrue(got[0].UpdateRequired) || *got[0].PositionCountMax != 2 {
		t.Fatalf("description wrong: %+v", got)
	}
	if got[0].PositionCountMin != nil || got[0].SupportedTypes[0] != "chargingSummary" {
		t.Fatalf("description wrong: %+v", got[0])
	}
	if empty := billDescriptions(nil, nil); empty == nil || len(empty) != 0 {
		t.Fatalf("no descriptions must be an empty list, not nil: %#v", empty)
	}
	if empty := billsFromData(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("no bills must be an empty list, not nil: %#v", empty)
	}
}

func TestSummaryRequested(t *testing.T) {
	data := &spinemodel.BillDescriptionListDataType{BillDescriptionData: []spinemodel.BillDescriptionDataType{
		{BillId: util.Ptr(spinemodel.BillIdType(0)), UpdateRequired: util.Ptr(false)},
		{BillId: util.Ptr(spinemodel.BillIdType(1))},
	}}
	if summaryRequested(data) || summaryRequested(nil) {
		t.Fatal("no bill asks for a summary")
	}
	data.BillDescriptionData[1].UpdateRequired = util.Ptr(true)
	if !summaryRequested(data) {
		t.Fatal("bill 1 asks for a summary")
	}
}

func TestSlotDuration(t *testing.T) {
	ownDuration := spinemodel.TimeSeriesSlotType{Duration: spinemodel.NewDurationType(120e9)}
	fromPeriod := spinemodel.TimeSeriesSlotType{TimePeriod: &spinemodel.TimePeriodType{
		StartTime: spinemodel.NewAbsoluteOrRelativeTimeType("PT2M"),
		EndTime:   spinemodel.NewAbsoluteOrRelativeTimeType("PT6M"),
	}}
	if got := slotDuration(ownDuration); got == nil || *got != 120 {
		t.Fatalf("own duration: %v", got)
	}
	if got := slotDuration(fromPeriod); got == nil || *got != 240 {
		t.Fatalf("time period span: %v", got)
	}
	if got := slotDuration(spinemodel.TimeSeriesSlotType{}); got != nil {
		t.Fatalf("no duration: %v", *got)
	}
	state := slotState(spinemodel.TimeSeriesSlotType{
		TimeSeriesSlotId: util.Ptr(spinemodel.TimeSeriesSlotIdType(1)),
		MaxValue:         spinemodel.NewScaledNumberType(5000),
		Duration:         spinemodel.NewDurationType(120e9),
	})
	if *state.SlotID != 1 || *state.PowerW != 5000 || *state.DurationS != 120 {
		t.Fatalf("slot wrong: %+v", state)
	}
}

func TestDeviceResultString(t *testing.T) {
	number := uint(7)
	cases := map[string]DeviceResult{
		"accepted":                          {Status: ResultAccepted},
		"rejected: error 7":                 {Status: ResultRejected, ErrorNumber: &number},
		"rejected: error 7 (not permitted)": {Status: ResultRejected, ErrorNumber: &number, Description: "not permitted"},
	}
	for want, result := range cases {
		if got := result.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestScaledReadsTheNumberExactly(t *testing.T) {
	for _, value := range []float64{4.35, 12.35, 87.5, 12345.6, 0.0001, 5000} {
		if got := *scaled(scaledNumber(value)); got != value {
			t.Errorf("%v reads back as %v", value, got)
		}
	}
	if scaled(nil) != nil || scaled(&spinemodel.ScaledNumberType{}) != nil {
		t.Error("an absent number must read nil")
	}
}

func TestWritesPartially(t *testing.T) {
	cases := []struct{ full, partial, held, want bool }{
		{full: true, partial: true, held: true, want: true},
		{full: true, partial: true, held: false, want: false},
		{full: false, partial: true, held: false, want: true},
		{full: true, partial: false, held: true, want: false},
	}
	for _, c := range cases {
		if got := writesPartially(c.full, c.partial, c.held); got != c.want {
			t.Errorf("full %v, partial %v, held %v: got %v", c.full, c.partial, c.held, got)
		}
	}
}

func TestHoldsBill(t *testing.T) {
	bills := &spinemodel.BillListDataType{BillData: []spinemodel.BillDataType{{BillId: util.Ptr(spinemodel.BillIdType(0))}}}
	if !holdsBill(bills, util.Ptr(spinemodel.BillIdType(0))) || holdsBill(bills, util.Ptr(spinemodel.BillIdType(1))) {
		t.Error("the held bill must count as held, another one not")
	}
	if holdsBill(nil, util.Ptr(spinemodel.BillIdType(0))) || holdsBill(bills, nil) {
		t.Error("no bills or no id must not count as held")
	}
}

func TestFeatureLinksRecordOnlyAcceptedRequests(t *testing.T) {
	links := &featureLinks{state: map[spineapi.FeatureRemoteInterface]linkState{}}
	accepting, refusing := &fakeFeature{}, &fakeFeature{}
	counter := spinemodel.MsgCounterType(1)
	links.recordWhenAccepted(refusing, &counter, nil, func(link *linkState) { link.bound = true })
	links.recordWhenAccepted(accepting, &counter, nil, func(link *linkState) { link.subscribed = true })
	links.recordWhenAccepted(accepting, nil, nil, func(link *linkState) { link.bound = true })
	refused := spinemodel.ErrorNumberType(1)
	for _, cb := range refusing.callbacks {
		cb(spineapi.ResponseMessage{Data: &spinemodel.ResultDataType{ErrorNumber: &refused}})
	}
	accepting.answerAll()
	if got := links.of(nil); !got.subscribed || got.bound {
		t.Fatalf("got %+v, want subscribed only", got)
	}
}
