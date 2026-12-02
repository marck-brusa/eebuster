package eebusgo

import (
	"errors"
	"fmt"

	eebusapi "github.com/enbility/eebus-go/api"
	spinemodel "github.com/enbility/spine-go/model"
)

// FunctionNotWritableError is a write the testbench did not send: eebus-go writes only to a
// function that the device's feature description declares writable (SPINE possibleOperations),
// and the device does not declare this one.
type FunctionNotWritableError struct {
	Feature  spinemodel.FeatureTypeType
	Function spinemodel.FunctionType
}

func (e *FunctionNotWritableError) Error() string {
	return fmt.Sprintf("the device does not declare %s of its %s feature writable, so the write was not sent; "+
		"the feature description in the message trace lists the operations the device allows", e.Function, e.Feature)
}

// Unwrap keeps errors.Is(err, eebusapi.ErrOperationOnFunctionNotSupported) true.
func (e *FunctionNotWritableError) Unwrap() error {
	return eebusapi.ErrOperationOnFunctionNotSupported
}

// notWritable names the feature and function of a write that eebus-go refused because the
// device does not declare the function writable. Any other error passes unchanged.
func notWritable(err error, feature spinemodel.FeatureTypeType, function spinemodel.FunctionType) error {
	if errors.Is(err, eebusapi.ErrOperationOnFunctionNotSupported) {
		err = &FunctionNotWritableError{Feature: feature, Function: function}
	}
	return err
}

// limitNotWritable, keyValueNotWritable and timeSeriesNotWritable apply notWritable to the
// three functions the testbench writes to.
func limitNotWritable(err error) error {
	return notWritable(err, spinemodel.FeatureTypeTypeLoadControl, spinemodel.FunctionTypeLoadControlLimitListData)
}

func keyValueNotWritable(err error) error {
	return notWritable(err, spinemodel.FeatureTypeTypeDeviceConfiguration, spinemodel.FunctionTypeDeviceConfigurationKeyValueListData)
}

func timeSeriesNotWritable(err error) error {
	return notWritable(err, spinemodel.FeatureTypeTypeTimeSeries, spinemodel.FunctionTypeTimeSeriesListData)
}
