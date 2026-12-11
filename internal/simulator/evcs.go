package simulator

import (
	"log"

	spineapi "github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
)

// addChargingSummary gives the station the EVSE side of EV Charging Summary (EVCS scenario
// 1): one bill for the current session, for which the station asks the energy broker for a
// summary and which the broker may write in part. spine-go answers the broker's reads and
// writes and notifies its subscription.
func addChargingSummary(id string, station spineapi.EntityLocalInterface) {
	if bill := station.GetOrAddFeature(model.FeatureTypeTypeBill, model.RoleTypeServer); bill != nil {
		bill.AddFunctionType(model.FunctionTypeBillDescriptionListData, true, false)
		bill.AddFunctionType(model.FunctionTypeBillConstraintsListData, true, false)
		bill.AddFunctionType(model.FunctionTypeBillListData, true, true)
		bill.SetData(model.FunctionTypeBillDescriptionListData, &model.BillDescriptionListDataType{
			BillDescriptionData: []model.BillDescriptionDataType{{
				BillId:            util.Ptr(model.BillIdType(0)),
				BillWriteable:     util.Ptr(true),
				UpdateRequired:    util.Ptr(true),
				SupportedBillType: []model.BillTypeType{model.BillTypeTypeChargingSummary},
			}},
		})
		bill.SetData(model.FunctionTypeBillConstraintsListData, &model.BillConstraintsListDataType{
			BillConstraintsData: []model.BillConstraintsDataType{{
				BillId:           util.Ptr(model.BillIdType(0)),
				PositionCountMin: util.Ptr(model.BillPositionCountType(0)),
				PositionCountMax: util.Ptr(model.BillPositionCountType(2)),
			}},
		})
		bill.SetData(model.FunctionTypeBillListData, &model.BillListDataType{BillData: []model.BillDataType{}})
		station.AddUseCaseSupport(model.UseCaseActorTypeEVSE, model.UseCaseNameTypeEVChargingSummary,
			model.SpecificationVersionType("1.0.1"), "", true, []model.UseCaseScenarioSupportType{1})
	} else {
		log.Printf("simulator[%s]: no Bill feature, the station does without EV Charging Summary", id)
	}
}
