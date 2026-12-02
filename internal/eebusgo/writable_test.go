package eebusgo

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	eebusapi "github.com/enbility/eebus-go/api"
	spinemodel "github.com/enbility/spine-go/model"
)

func TestARefusedWriteNamesTheFeatureAndFunction(t *testing.T) {
	err := limitNotWritable(eebusapi.ErrOperationOnFunctionNotSupported)

	var notWritable *FunctionNotWritableError
	if !errors.As(err, &notWritable) {
		t.Fatalf("got %v, want a FunctionNotWritableError", err)
	}
	if notWritable.Feature != spinemodel.FeatureTypeTypeLoadControl || notWritable.Function != spinemodel.FunctionTypeLoadControlLimitListData {
		t.Errorf("got feature %s function %s", notWritable.Feature, notWritable.Function)
	}
	if !strings.Contains(err.Error(), "loadControlLimitListData") || !strings.Contains(err.Error(), "LoadControl") {
		t.Errorf("error %q must name the feature and the function", err)
	}
	if !errors.Is(err, eebusapi.ErrOperationOnFunctionNotSupported) {
		t.Errorf("error %q must keep the upstream error", err)
	}
}

func assertNotWritable(t *testing.T, err error, function spinemodel.FunctionType) {
	t.Helper()
	var notWritable *FunctionNotWritableError
	if !errors.As(err, &notWritable) || notWritable.Function != function {
		t.Errorf("got %v, want a write to %s refused as not writable", err, function)
	}
}

func TestEveryWrittenFunctionIsNamedWhenRefused(t *testing.T) {
	refused := fmt.Errorf("write: %w", eebusapi.ErrOperationOnFunctionNotSupported)

	assertNotWritable(t, limitNotWritable(refused), spinemodel.FunctionTypeLoadControlLimitListData)
	assertNotWritable(t, keyValueNotWritable(refused), spinemodel.FunctionTypeDeviceConfigurationKeyValueListData)
	assertNotWritable(t, timeSeriesNotWritable(refused), spinemodel.FunctionTypeTimeSeriesListData)
}

func TestOtherWriteErrorsPassUnchanged(t *testing.T) {
	other := errors.New("no reply")

	if err := limitNotWritable(other); err != other {
		t.Errorf("got %v, want %v", err, other)
	}
	if err := keyValueNotWritable(nil); err != nil {
		t.Errorf("got %v, want no error", err)
	}
}
