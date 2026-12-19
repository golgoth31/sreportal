package scaler

import (
	"errors"
	"fmt"

	v1alpha3 "github.com/kubecloudscaler/kubecloudscaler/api/v1alpha3"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

func convertUpstream(obj *unstructured.Unstructured) (runtime.Object, error) {
	if obj == nil {
		return nil, errors.New("convert scaler: nil object")
	}
	var out runtime.Object
	switch obj.GetKind() {
	case KindK8s:
		out = &v1alpha3.K8s{}
	case KindGcp:
		out = &v1alpha3.Gcp{}
	case KindFlow:
		out = &v1alpha3.Flow{}
	default:
		return nil, fmt.Errorf("convert scaler: unsupported kind %q", obj.GetKind())
	}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, out); err != nil {
		return nil, fmt.Errorf("convert scaler %s: %w", obj.GetKind(), err)
	}
	return out, nil
}
