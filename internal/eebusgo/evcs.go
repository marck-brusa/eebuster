package eebusgo

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	eebusapi "github.com/enbility/eebus-go/api"
	"github.com/enbility/eebus-go/features/client"
	"github.com/enbility/eebus-go/usecases/usecase"
	spineapi "github.com/enbility/spine-go/api"
	spinemodel "github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
)

// EV Charging Summary (EVCS, EEBus UC TS EV Charging Summary V1.0.1): the testbench plays the
// energy broker that sends the station a summary of a charging session (scenario 1). eebus-go
// has no implementation of this use case, so it is built here on eebus-go's use case base,
// the way eebus-go builds its own.

// The events of EVCS, named the way eebus-go names the events of its use cases.
const (
	// EVCSUseCaseSupportUpdate is a change of the stations that support EVCS.
	EVCSUseCaseSupportUpdate eebusapi.EventType = "cem-evcs-UseCaseSupportUpdate"
	// EVCSDataUpdateBillUpdateRequired is a station asking for a summary: it set updateRequired
	// on one of its bills, as it does once charging finished (EVCS-009).
	EVCSDataUpdateBillUpdateRequired eebusapi.EventType = "cem-evcs-DataUpdateBillUpdateRequired"
	// EVCSDataUpdateBill is a change of the station's bills.
	EVCSDataUpdateBill eebusapi.EventType = "cem-evcs-DataUpdateBill"
)

// billFunctions are the Bill functions the energy broker reads: the descriptions say which
// bill to write and whether the station asks for it, the constraints how many positions a
// bill takes, and the bill list what the station holds.
var billFunctions = []spinemodel.FunctionType{
	spinemodel.FunctionTypeBillDescriptionListData,
	spinemodel.FunctionTypeBillConstraintsListData,
	spinemodel.FunctionTypeBillListData,
}

// evcsUseCase is EVCS as eebus-go's service registers it. Its actor is CEM: the testbench's
// one CEM entity is energy guard and energy broker at once, and for that case the
// specification names the actor CEM, not EnergyBroker.
type evcsUseCase struct {
	*usecase.UseCaseBase
	links *featureLinks
}

func newEVCSUseCase(localEntity spineapi.EntityLocalInterface, eventCB eebusapi.EntityEventCallback) *evcsUseCase {
	uc := &evcsUseCase{links: &featureLinks{state: map[spineapi.FeatureRemoteInterface]linkState{}}}
	scenarios := []eebusapi.UseCaseScenario{{
		Scenario:       spinemodel.UseCaseScenarioSupportType(1),
		Mandatory:      true,
		ServerFeatures: []spinemodel.FeatureTypeType{spinemodel.FeatureTypeTypeBill},
	}}
	// A station that starts supporting scenario 1 gets the broker's initial communication
	// before the event goes on.
	onEvent := func(ski string, device spineapi.DeviceRemoteInterface, entity spineapi.EntityRemoteInterface, event eebusapi.EventType) {
		if event == EVCSUseCaseSupportUpdate && entity != nil && uc.IsScenarioAvailableAtEntity(entity, 1) {
			uc.connect(entity)
		}
		if eventCB != nil {
			eventCB(ski, device, entity, event)
		}
	}
	uc.UseCaseBase = usecase.NewUseCaseBase(localEntity, spinemodel.UseCaseActorTypeCEM,
		spinemodel.UseCaseNameTypeEVChargingSummary, "1.0.1", "release", scenarios, onEvent,
		EVCSUseCaseSupportUpdate, []spinemodel.UseCaseActorType{spinemodel.UseCaseActorTypeEVSE},
		[]spinemodel.EntityTypeType{spinemodel.EntityTypeTypeEVSE}, false)
	_ = localEntity.Device().Events().Subscribe(uc)
	return uc
}

// AddFeatures adds the client the energy broker reads and writes the station's bills with: the
// entity's one Generic client, as for every other use case (SPINE IG 3.4).
func (u *evcsUseCase) AddFeatures() error {
	var err error
	if u.LocalEntity.GetOrAddFeature(spinemodel.FeatureTypeTypeGeneric, spinemodel.RoleTypeClient) == nil {
		err = errors.New("could not add feature: " + string(spinemodel.FeatureTypeTypeGeneric))
	}
	return err
}

// HandleEvent passes a station's bill changes on: a request for a summary, and new bills.
func (u *evcsUseCase) HandleEvent(payload spineapi.EventPayload) {
	isUpdate := payload.EventType == spineapi.EventTypeDataChange && payload.ChangeType == spineapi.ElementChangeUpdate
	if isUpdate && u.EventCB != nil && u.IsCompatibleEntityType(payload.Entity) {
		switch data := payload.Data.(type) {
		case *spinemodel.BillDescriptionListDataType:
			if summaryRequested(data) {
				u.EventCB(payload.Ski, payload.Device, payload.Entity, EVCSDataUpdateBillUpdateRequired)
			}
		case *spinemodel.BillListDataType:
			u.EventCB(payload.Ski, payload.Device, payload.Entity, EVCSDataUpdateBill)
		}
	}
}

// connect is the energy broker's initial communication with a station (EVCS section 3.3):
// subscribe to and bind with its Bill feature, then read its bill descriptions, constraints
// and bills. Asking again is harmless: a station answers a subscription or binding it holds
// already with success.
func (u *evcsUseCase) connect(entity spineapi.EntityRemoteInterface) {
	if bill, err := newBillAccess(u, entity); err == nil {
		bill.subscribe()
		_, _ = bill.bind()
		for _, function := range billFunctions {
			_, _ = bill.request(function)
		}
	}
}

// summaryRequested reports whether a station asks for a summary of one of its bills.
func summaryRequested(data *spinemodel.BillDescriptionListDataType) bool {
	requested := false
	if data != nil {
		for _, description := range data.BillDescriptionData {
			requested = requested || isTrue(description.UpdateRequired)
		}
	}
	return requested
}

// EVCS is the testbench's energy broker for EV Charging Summary.
type EVCS struct{ uc *evcsUseCase }

func (s *Stack) EVCS() *EVCS { return s.evcs }

// EVCSBillDescription is one bill the station describes, with the position counts its
// constraints allow.
type EVCSBillDescription struct {
	BillID           *uint    `json:"bill_id"`
	Writeable        *bool    `json:"writeable"`
	UpdateRequired   *bool    `json:"update_required"`
	SupportedTypes   []string `json:"supported_types"`
	SessionID        *uint    `json:"session_id"`
	PositionCountMin *uint    `json:"position_count_min"`
	PositionCountMax *uint    `json:"position_count_max"`
}

// EVCSBillPosition is the total or one position of a bill.
type EVCSBillPosition struct {
	PositionID      *uint    `json:"position_id"`
	PositionType    string   `json:"position_type,omitempty"`
	Start           string   `json:"start,omitempty"`
	End             string   `json:"end,omitempty"`
	Value           *float64 `json:"value"`
	Unit            string   `json:"unit,omitempty"`
	ValuePercentage *float64 `json:"value_percentage"`
	Cost            *float64 `json:"cost"`
	CostType        string   `json:"cost_type,omitempty"`
	Currency        string   `json:"currency,omitempty"`
	CostPercentage  *float64 `json:"cost_percentage"`
}

// EVCSBill is one bill the station holds.
type EVCSBill struct {
	BillID    *uint              `json:"bill_id"`
	BillType  string             `json:"bill_type,omitempty"`
	Scope     string             `json:"scope,omitempty"`
	Total     *EVCSBillPosition  `json:"total"`
	Positions []EVCSBillPosition `json:"positions"`
}

// EVCSReading is the station's Bill feature: whether the testbench is subscribed and bound,
// whether the bill list is writable and partially so, the bills the station describes, and
// the bills it holds.
type EVCSReading struct {
	Entity       []uint                `json:"entity"`
	Subscribed   bool                  `json:"subscribed"`
	Bound        bool                  `json:"bound"`
	Writable     bool                  `json:"writable"`
	PartialWrite bool                  `json:"partial_write"`
	Descriptions []EVCSBillDescription `json:"descriptions"`
	Bills        []EVCSBill            `json:"bills"`
}

// ChargingSummary is the summary the testbench writes (EVCS scenario 1): the energy charged,
// what it cost, and which share of both came from the site's own production; the grid has
// the rest. BillID picks the bill; without it the testbench takes the bill the station asks a
// summary for, else its first writable one. DurationS, when set, dates the session as
// ending now.
type ChargingSummary struct {
	BillID                *uint   `json:"bill_id,omitempty"`
	EnergyWh              float64 `json:"energy_wh"`
	Cost                  float64 `json:"cost"`
	Currency              string  `json:"currency,omitempty"`
	DurationS             float64 `json:"duration_s,omitempty"`
	SelfProducedEnergyPct float64 `json:"self_produced_energy_pct"`
	SelfProducedCostPct   float64 `json:"self_produced_cost_pct"`
}

// SummaryWrite is a summary as sent and the station's answer to it.
type SummaryWrite struct {
	Accepted     bool         `json:"accepted"`
	Sent         EVCSBill     `json:"sent"`
	PartialWrite bool         `json:"partial_write"`
	DeviceResult DeviceResult `json:"device_result"`
}

// Read requests the station's bill descriptions, constraints and bills, then reports them.
func (e *EVCS) Read(ski string, entityHint []uint) (EVCSReading, error) {
	reading := EVCSReading{Descriptions: []EVCSBillDescription{}, Bills: []EVCSBill{}}
	entity, err := resolveEntity(e.uc.RemoteEntitiesScenarios(), ski, entityHint)
	var bill *billAccess
	if err == nil {
		bill, err = newBillAccess(e.uc, entity)
	}
	if err == nil {
		refresh(bill.reads()...)
		reading = bill.reading()
	}
	return reading, err
}

// WriteSummary sends a charging session summary to the station behind ski and waits for the
// station's result. The broker binds before it writes, as the specification requires; a
// station that refuses the binding gets no write.
func (e *EVCS) WriteSummary(ski string, summary ChargingSummary, entityHint []uint) (SummaryWrite, error) {
	written := SummaryWrite{Sent: EVCSBill{Positions: []EVCSBillPosition{}}}
	data, err := chargingSummaryBill(summary)
	var entity spineapi.EntityRemoteInterface
	if err == nil {
		entity, err = resolveEntity(e.uc.RemoteEntitiesScenarios(), ski, entityHint)
	}
	var bill *billAccess
	if err == nil {
		bill, err = newBillAccess(e.uc, entity)
	}
	var billID spinemodel.BillIdType
	if err == nil {
		if summary.BillID == nil && len(bill.descriptions()) == 0 {
			refresh(bill.reads()...)
		}
		billID, err = pickBillID(summary.BillID, bill.descriptions())
	}
	if err == nil {
		data.BillId = util.Ptr(billID)
		err = bill.ensureBinding()
	}
	if err == nil {
		written, err = bill.write(data)
	}
	return written, err
}

// billAccess is the station's Bill feature as the testbench reaches it: the local client, the
// station's Bill server, eebus-go's client feature for subscribing, binding and following up
// on requests, and the local NodeManagement, where the station answers subscribing and
// binding.
type billAccess struct {
	entity         spineapi.EntityRemoteInterface
	local          spineapi.FeatureLocalInterface
	remote         spineapi.FeatureRemoteInterface
	client         *client.Feature
	nodeManagement responder
	links          *featureLinks
}

func newBillAccess(uc *evcsUseCase, entity spineapi.EntityRemoteInterface) (*billAccess, error) {
	localEntity := uc.LocalEntity
	access := &billAccess{entity: entity, nodeManagement: localEntity.Device().NodeManagement(), links: uc.links}
	feature, err := client.NewFeature(spinemodel.FeatureTypeTypeBill, localEntity, entity)
	if err == nil {
		access.client = feature
		access.local = localEntity.FeatureOfTypeAndRole(spinemodel.FeatureTypeTypeBill, spinemodel.RoleTypeClient)
		if access.local == nil {
			access.local = localEntity.FeatureOfTypeAndRole(spinemodel.FeatureTypeTypeGeneric, spinemodel.RoleTypeClient)
		}
		access.remote = entity.Device().FeatureByEntityTypeAndRole(entity, spinemodel.FeatureTypeTypeBill, spinemodel.RoleTypeServer)
	}
	if err != nil || access.local == nil || access.remote == nil {
		err = &NotFoundError{Detail: "the entity has no Bill feature the testbench can reach"}
	}
	return access, err
}

// request reads one Bill function from the station, if the station declares it readable.
func (b *billAccess) request(function spinemodel.FunctionType) (*spinemodel.MsgCounterType, error) {
	var counter *spinemodel.MsgCounterType
	err := fmt.Errorf("the station does not declare %s readable", function)
	if op, ok := b.remote.Operations()[function]; ok && op.Read() {
		var failure *spinemodel.ErrorType
		counter, failure = b.local.RequestRemoteData(function, nil, nil, b.remote)
		err = nil
		if failure != nil {
			err = errors.New(failure.String())
		}
	}
	return counter, err
}

// reads are a fresh read of every Bill function, for refresh.
func (b *billAccess) reads() []readRequest {
	requests := make([]readRequest, 0, len(billFunctions))
	for _, function := range billFunctions {
		requests = append(requests, readRequest{feature: b.client, send: func() (*spinemodel.MsgCounterType, error) {
			return b.request(function)
		}})
	}
	return requests
}

func (b *billAccess) descriptions() []EVCSBillDescription {
	descriptions, _ := b.remote.DataCopy(spinemodel.FunctionTypeBillDescriptionListData).(*spinemodel.BillDescriptionListDataType)
	constraints, _ := b.remote.DataCopy(spinemodel.FunctionTypeBillConstraintsListData).(*spinemodel.BillConstraintsListDataType)
	return billDescriptions(descriptions, constraints)
}

func (b *billAccess) bills() *spinemodel.BillListDataType {
	bills, _ := b.remote.DataCopy(spinemodel.FunctionTypeBillListData).(*spinemodel.BillListDataType)
	return bills
}

func (b *billAccess) reading() EVCSReading {
	link := b.links.of(b.remote)
	reading := EVCSReading{
		Entity:       entityAddress(b.entity),
		Subscribed:   link.subscribed,
		Bound:        link.bound,
		Descriptions: b.descriptions(),
		Bills:        billsFromData(b.bills()),
	}
	if op, ok := b.remote.Operations()[spinemodel.FunctionTypeBillListData]; ok {
		reading.Writable, reading.PartialWrite = op.Write() || op.WritePartial(), op.WritePartial()
	}
	return reading
}

// subscribe asks the station to notify the testbench of changes to its Bill feature.
func (b *billAccess) subscribe() {
	if counter, err := b.client.Subscribe(); err == nil {
		b.links.recordWhenAccepted(b.nodeManagement, counter, b.remote, func(link *linkState) { link.subscribed = true })
	}
}

// bind asks the station for the binding a write to its Bill feature needs.
func (b *billAccess) bind() (*spinemodel.MsgCounterType, error) {
	counter, err := b.client.Bind()
	if err == nil {
		b.links.recordWhenAccepted(b.nodeManagement, counter, b.remote, func(link *linkState) { link.bound = true })
	}
	return counter, err
}

// ensureBinding binds to the station's Bill feature unless bound already and waits for the
// station's answer. Without an answer in time the write goes ahead: the station's result to
// the write then tells.
func (b *billAccess) ensureBinding() error {
	var err error
	if !b.links.of(b.remote).bound {
		var counter *spinemodel.MsgCounterType
		if counter, err = b.bind(); err == nil && counter != nil {
			if answer := awaitResult(b.nodeManagement, *counter); answer.Status == ResultRejected {
				err = fmt.Errorf("the station answered the binding to its Bill feature with %s", answer)
			}
		}
	}
	return err
}

// write sends the bill, partially or as the full list with the bill replaced, as
// writesPartially picks. Nothing is sent unless the station declares billListData writable.
func (b *billAccess) write(bill spinemodel.BillDataType) (SummaryWrite, error) {
	written := SummaryWrite{Sent: billFromData(bill), DeviceResult: DeviceResult{Status: ResultNoAnswer}}
	op, declared := b.remote.Operations()[spinemodel.FunctionTypeBillListData]
	var err error = &FunctionNotWritableError{Feature: spinemodel.FeatureTypeTypeBill, Function: spinemodel.FunctionTypeBillListData}
	if declared && (op.Write() || op.WritePartial()) {
		written.PartialWrite = writesPartially(op.Write(), op.WritePartial(), holdsBill(b.bills(), bill.BillId))
		cmd := spinemodel.CmdType{
			Function:     util.Ptr(spinemodel.FunctionTypeBillListData),
			BillListData: &spinemodel.BillListDataType{BillData: []spinemodel.BillDataType{bill}},
		}
		if written.PartialWrite {
			cmd.Filter = []spinemodel.FilterType{*spinemodel.NewFilterTypePartial()}
		} else {
			cmd.BillListData.BillData = replaceBill(b.bills(), bill)
		}
		var counter *spinemodel.MsgCounterType
		if counter, err = b.entity.Device().Sender().Write(b.local.Address(), b.remote.Address(), cmd); err == nil && counter != nil {
			written.Accepted, written.DeviceResult = true, awaitResult(b.client, *counter)
		}
	}
	return written, err
}

// check refuses a summary the specification does not allow: energy and cost are never
// negative, and a share is a percentage.
func (s ChargingSummary) check() error {
	var err error
	switch {
	case s.EnergyWh < 0 || s.Cost < 0:
		err = &InvalidRequestError{Detail: "energy_wh and cost must not be negative"}
	case s.DurationS < 0:
		err = &InvalidRequestError{Detail: "duration_s must not be negative"}
	case !isPercentage(s.SelfProducedEnergyPct) || !isPercentage(s.SelfProducedCostPct):
		err = &InvalidRequestError{Detail: "self_produced_energy_pct and self_produced_cost_pct must lie between 0 and 100"}
	case !isCurrency(s.currency()):
		err = &InvalidRequestError{Detail: "currency must be a three-letter ISO 4217 code such as EUR"}
	}
	return err
}

func (s ChargingSummary) currency() string {
	currency := s.Currency
	if currency == "" {
		currency = string(spinemodel.CurrencyTypeEur)
	}
	return currency
}

func isPercentage(v float64) bool { return v >= 0 && v <= 100 }

func isCurrency(code string) bool {
	valid := len(code) == 3
	for _, r := range code {
		valid = valid && r >= 'A' && r <= 'Z'
	}
	return valid
}

// chargingSummaryBill builds the bill of a summary, without its id, the way the
// specification lays a charging summary out: a total in Wh with an absolute price, then the
// grid's and the self-produced shares of energy and cost as positions (EVCS-001 to EVCS-006).
func chargingSummaryBill(summary ChargingSummary) (spinemodel.BillDataType, error) {
	var bill spinemodel.BillDataType
	err := summary.check()
	if err == nil {
		currency := spinemodel.CurrencyType(summary.currency())
		total := spinemodel.BillPositionType{
			Value: &spinemodel.BillValueType{
				Unit:  util.Ptr(spinemodel.UnitOfMeasurementTypeWh),
				Value: scaledNumber(summary.EnergyWh),
			},
			Cost: &spinemodel.BillCostType{
				CostType: util.Ptr(spinemodel.BillCostTypeTypeAbsolutePrice),
				Currency: &currency,
				Cost:     scaledNumber(summary.Cost),
			},
		}
		if summary.DurationS > 0 {
			total.TimePeriod = &spinemodel.TimePeriodType{
				StartTime: spinemodel.NewAbsoluteOrRelativeTimeTypeFromDuration(-time.Duration(summary.DurationS * float64(time.Second))),
				EndTime:   spinemodel.NewAbsoluteOrRelativeTimeType("PT0S"),
			}
		}
		grid := billShare(0, spinemodel.BillPositionTypeTypeGridElectricEnergy,
			100-summary.SelfProducedEnergyPct, 100-summary.SelfProducedCostPct)
		own := billShare(1, spinemodel.BillPositionTypeTypeSelfProducedElectricEnergy,
			summary.SelfProducedEnergyPct, summary.SelfProducedCostPct)
		bill = spinemodel.BillDataType{
			BillType: util.Ptr(spinemodel.BillTypeTypeChargingSummary),
			Total:    &total,
			Position: []spinemodel.BillPositionType{grid, own},
		}
	}
	return bill, err
}

// billShare is one position of a summary: a share of the energy and a share of the cost.
func billShare(id spinemodel.BillPositionIdType, positionType spinemodel.BillPositionTypeType, energyPct, costPct float64) spinemodel.BillPositionType {
	return spinemodel.BillPositionType{
		PositionId:   util.Ptr(id),
		PositionType: util.Ptr(positionType),
		Value:        &spinemodel.BillValueType{ValuePercentage: scaledNumber(energyPct)},
		Cost:         &spinemodel.BillCostType{CostPercentage: scaledNumber(costPct)},
	}
}

// scaledNumber is value as a SPINE number with at most four decimals, rounded. spine-go's
// NewScaledNumberType cuts the digits off instead, which turns 12.35 into 12.34.
func scaledNumber(value float64) *spinemodel.ScaledNumberType {
	decimals := 0
	for decimals < 4 && math.Abs(value*math.Pow10(decimals)-math.Round(value*math.Pow10(decimals))) > 1e-6 {
		decimals++
	}
	number := spinemodel.NumberType(math.Round(value * math.Pow10(decimals)))
	scale := spinemodel.ScaleType(-decimals)
	return &spinemodel.ScaledNumberType{Number: &number, Scale: &scale}
}

// pickBillID is the bill a summary goes to: the one asked for, else the bill the station asks
// a summary for, else its first writable bill that takes a charging summary.
func pickBillID(requested *uint, descriptions []EVCSBillDescription) (spinemodel.BillIdType, error) {
	var asked, writable *uint
	for _, d := range descriptions {
		if takesSummary(d) && asked == nil && isTrue(d.UpdateRequired) {
			asked = d.BillID
		}
		if takesSummary(d) && writable == nil {
			writable = d.BillID
		}
	}
	var id spinemodel.BillIdType
	var err error
	if chosen := firstSet(requested, asked, writable); chosen != nil {
		id = spinemodel.BillIdType(*chosen)
	} else {
		err = &InvalidRequestError{Detail: "the station describes no writable bill for a charging summary; read its bills and pass bill_id"}
	}
	return id, err
}

// takesSummary reports whether a described bill can take a charging summary: it is not
// marked unwritable, and it supports charging summaries or names no bill type at all.
func takesSummary(d EVCSBillDescription) bool {
	writable := d.Writeable == nil || *d.Writeable
	typed := len(d.SupportedTypes) == 0 || slices.Contains(d.SupportedTypes, string(spinemodel.BillTypeTypeChargingSummary))
	return d.BillID != nil && writable && typed
}

func firstSet(candidates ...*uint) *uint {
	var first *uint
	for _, candidate := range candidates {
		if first == nil {
			first = candidate
		}
	}
	return first
}

func isTrue(flag *bool) bool { return flag != nil && *flag }

// replaceBill is the station's bill list with bill in place of the bill of the same id, or
// added: a full write replaces the whole list, so the other bills have to go along.
func replaceBill(bills *spinemodel.BillListDataType, bill spinemodel.BillDataType) []spinemodel.BillDataType {
	out := []spinemodel.BillDataType{}
	replaced := false
	if bills != nil {
		for _, existing := range bills.BillData {
			if existing.BillId != nil && bill.BillId != nil && *existing.BillId == *bill.BillId {
				existing, replaced = bill, true
			}
			out = append(out, existing)
		}
	}
	if !replaced {
		out = append(out, bill)
	}
	return out
}

// writesPartially says whether a bill goes out as a partial write, which leaves the station's
// other bills as they are. A partial write changes a bill the station holds; a station on
// spine-go refuses one that would add a bill. So a bill the station does not hold yet goes
// out as the full list whenever the station takes full writes.
func writesPartially(full, partial, held bool) bool {
	return partial && (held || !full)
}

// holdsBill says whether the station's bills include the bill with id.
func holdsBill(bills *spinemodel.BillListDataType, id *spinemodel.BillIdType) bool {
	held := false
	if bills != nil && id != nil {
		for _, bill := range bills.BillData {
			held = held || (bill.BillId != nil && *bill.BillId == *id)
		}
	}
	return held
}

// linkState is what a station accepted on one of its features: a subscription, a binding.
type linkState struct{ subscribed, bound bool }

// featureLinks records the subscriptions and bindings stations accepted, per station feature.
// spine-go sends both requests from the local NodeManagement, so the station's result comes
// back to NodeManagement, while spine-go waits for it at the client feature: it never records
// an accepted subscription or binding of a client, and HasSubscription and HasBinding stay
// false. The testbench records them itself from NodeManagement's results. A reconnect brings
// new remote features, so nothing recorded outlives its connection.
type featureLinks struct {
	mux   sync.Mutex
	state map[spineapi.FeatureRemoteInterface]linkState
}

func (l *featureLinks) of(remote spineapi.FeatureRemoteInterface) linkState {
	l.mux.Lock()
	defer l.mux.Unlock()
	return l.state[remote]
}

// recordWhenAccepted applies accept to the remote feature's state once the station accepts
// the request behind counter.
func (l *featureLinks) recordWhenAccepted(nodeManagement responder, counter *spinemodel.MsgCounterType,
	remote spineapi.FeatureRemoteInterface, accept func(*linkState)) {
	if counter != nil {
		_ = nodeManagement.AddResponseCallback(*counter, func(msg spineapi.ResponseMessage) {
			if resultOf(msg).Status == ResultAccepted {
				l.mux.Lock()
				defer l.mux.Unlock()
				link := l.state[remote]
				accept(&link)
				l.state[remote] = link
			}
		})
	}
}

func billDescriptions(descriptions *spinemodel.BillDescriptionListDataType, constraints *spinemodel.BillConstraintsListDataType) []EVCSBillDescription {
	out := []EVCSBillDescription{}
	if descriptions != nil {
		for _, d := range descriptions.BillDescriptionData {
			description := EVCSBillDescription{
				BillID: uintOf(d.BillId), Writeable: d.BillWriteable, UpdateRequired: d.UpdateRequired,
				SupportedTypes: []string{}, SessionID: uintOf(d.SessionId),
			}
			for _, billType := range d.SupportedBillType {
				description.SupportedTypes = append(description.SupportedTypes, string(billType))
			}
			description.PositionCountMin, description.PositionCountMax = positionCounts(constraints, d.BillId)
			out = append(out, description)
		}
	}
	return out
}

func positionCounts(constraints *spinemodel.BillConstraintsListDataType, billID *spinemodel.BillIdType) (*uint, *uint) {
	var countMin, countMax *uint
	if constraints != nil && billID != nil {
		for _, c := range constraints.BillConstraintsData {
			if c.BillId != nil && *c.BillId == *billID {
				countMin, countMax = uintOf(c.PositionCountMin), uintOf(c.PositionCountMax)
			}
		}
	}
	return countMin, countMax
}

func billsFromData(data *spinemodel.BillListDataType) []EVCSBill {
	out := []EVCSBill{}
	if data != nil {
		for _, bill := range data.BillData {
			out = append(out, billFromData(bill))
		}
	}
	return out
}

func billFromData(bill spinemodel.BillDataType) EVCSBill {
	out := EVCSBill{
		BillID: uintOf(bill.BillId), BillType: deref(bill.BillType), Scope: deref(bill.ScopeType),
		Total: billPosition(bill.Total), Positions: []EVCSBillPosition{},
	}
	for i := range bill.Position {
		out.Positions = append(out.Positions, *billPosition(&bill.Position[i]))
	}
	return out
}

func billPosition(p *spinemodel.BillPositionType) *EVCSBillPosition {
	var out *EVCSBillPosition
	if p != nil {
		out = &EVCSBillPosition{PositionID: uintOf(p.PositionId), PositionType: deref(p.PositionType)}
		if p.TimePeriod != nil {
			out.Start, out.End = deref(p.TimePeriod.StartTime), deref(p.TimePeriod.EndTime)
		}
		if p.Value != nil {
			out.Value, out.ValuePercentage, out.Unit = scaled(p.Value.Value), scaled(p.Value.ValuePercentage), deref(p.Value.Unit)
		}
		if p.Cost != nil {
			out.Cost, out.CostPercentage = scaled(p.Cost.Cost), scaled(p.Cost.CostPercentage)
			out.CostType, out.Currency = deref(p.Cost.CostType), deref(p.Cost.Currency)
		}
	}
	return out
}

// uintOf is a SPINE identifier or count as a plain number, nil when absent.
func uintOf[T ~uint](p *T) *uint {
	var out *uint
	if p != nil {
		v := uint(*p)
		out = &v
	}
	return out
}

// scaled is a SPINE number as a float, nil when absent. It divides by the power of ten where
// spine-go's GetValue multiplies by its inverse, so 435e-2 reads 4.35, not 4.3500000000000005.
func scaled(n *spinemodel.ScaledNumberType) *float64 {
	var out *float64
	if n != nil && n.Number != nil {
		v := float64(*n.Number)
		if n.Scale != nil && *n.Scale < 0 {
			v /= math.Pow10(int(-*n.Scale))
		} else if n.Scale != nil {
			v *= math.Pow10(int(*n.Scale))
		}
		out = &v
	}
	return out
}
