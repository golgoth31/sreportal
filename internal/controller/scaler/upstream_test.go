package scaler

import (
	"testing"

	v1alpha3 "github.com/kubecloudscaler/kubecloudscaler/api/v1alpha3"
)

func TestConvertUpstreamK8s(t *testing.T) {
	obj := loadFixture(t, "status-current.json")
	got, err := convertUpstream(obj)
	if err != nil {
		t.Fatalf("convertUpstream: %v", err)
	}
	typed, ok := got.(*v1alpha3.K8s)
	if !ok {
		t.Fatalf("converted type = %T, want *v1alpha3.K8s", got)
	}
	if typed.Name != "nightly-downscale" || len(typed.Spec.Config.Namespaces) != 2 {
		t.Fatalf("converted K8s = %+v", typed)
	}
}
