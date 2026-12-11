package eebusgo

import (
	"errors"
	"fmt"
	"time"

	eebusapi "github.com/enbility/eebus-go/api"
	spineapi "github.com/enbility/spine-go/api"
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

// The states of a DeviceResult.
const (
	ResultAccepted = "accepted"
	ResultRejected = "rejected"
	ResultNoAnswer = "no_answer"
)

// DeviceResult is the device's answer to a write: accepted, rejected with the device's error,
// or no_answer when no result arrived within refreshTimeout.
type DeviceResult struct {
	Status      string `json:"status"`
	ErrorNumber *uint  `json:"error_number,omitempty"`
	Description string `json:"description,omitempty"`
}

// String is the result as a reader sees it, such as "rejected: error 7 (not allowed)".
func (r DeviceResult) String() string {
	text := r.Status
	if r.ErrorNumber != nil {
		text = fmt.Sprintf("%s: error %d", text, *r.ErrorNumber)
	}
	if r.Description != "" {
		text = fmt.Sprintf("%s (%s)", text, r.Description)
	}
	return text
}

// awaitResult waits up to refreshTimeout for the device's answer to the request behind
// counter. A reply instead of a result counts as accepted.
func awaitResult(feature responder, counter spinemodel.MsgCounterType) DeviceResult {
	result := DeviceResult{Status: ResultNoAnswer}
	answers := make(chan DeviceResult, 1)
	answered := func(msg spineapi.ResponseMessage) {
		select {
		case answers <- resultOf(msg):
		default:
		}
	}
	if feature.AddResponseCallback(counter, answered) == nil {
		select {
		case result = <-answers:
		case <-time.After(refreshTimeout):
		}
	}
	return result
}

func resultOf(msg spineapi.ResponseMessage) DeviceResult {
	result := DeviceResult{Status: ResultAccepted}
	if data, ok := msg.Data.(*spinemodel.ResultDataType); ok {
		if failure := spinemodel.NewErrorTypeFromResult(data); failure != nil {
			number := uint(failure.ErrorNumber)
			result = DeviceResult{Status: ResultRejected, ErrorNumber: &number, Description: deref(failure.Description)}
		}
	}
	return result
}
