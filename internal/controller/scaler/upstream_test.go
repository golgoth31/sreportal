package scaler

import (
	"fmt"
	"strings"
	"testing"
	"time"

	v1alpha3 "github.com/kubecloudscaler/kubecloudscaler/api/v1alpha3"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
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
	if typed.Name != standaloneK8s || len(typed.Spec.Config.Namespaces) != 2 {
		t.Fatalf("converted K8s = %+v", typed)
	}
	if typed.Spec.Config.AuthSecret != nil {
		t.Errorf("typed AuthSecret = %q, want nil", *typed.Spec.Config.AuthSecret)
	}
	if got, _, _ := unstructured.NestedString(obj.Object, keySpec, keyConfig, keyAuthSecret); got != "super-secret-credentials" {
		t.Errorf("conversion mutated input authSecret = %q", got)
	}
}

func TestMapUpstreamK8s(t *testing.T) {
	obj := loadFixture(t, "status-with-ready.json")
	converted, err := convertUpstream(obj)
	if err != nil {
		t.Fatal(err)
	}
	var view domainscaler.View
	ready, err := mapUpstream(converted, &view)
	if err != nil {
		t.Fatal(err)
	}
	if !view.DryRun || len(view.Namespaces) != 2 || len(view.Periods) != 1 {
		t.Fatalf("mapped K8s view = %+v", view)
	}
	if len(view.Success) != 1 || view.Success[0].Namespace != namespaceStaging || len(view.Failed) != 1 {
		t.Fatalf("mapped status = %+v", view)
	}
	if view.Kind != KindK8s || fmt.Sprint(view.ResourceTypes) != "[deployments statefulsets]" ||
		fmt.Sprint(view.ExcludeNamespaces) != "[kube-system]" {
		t.Errorf("mapped K8s spec = %+v", view)
	}
	period := view.Periods[0]
	if period.Name != periodNight || period.Type != domainscaler.PeriodDown || !period.Recurring ||
		period.Timezone != timezoneEuropeParis || period.Start != periodStartEvening || period.End != periodEndMidnight ||
		fmt.Sprint(period.Days) != "[all]" {
		t.Errorf("mapped period = %+v", period)
	}
	if view.ObservedGeneration != 3 || view.PeriodType != domainscaler.PeriodDown || view.PeriodName != periodNight {
		t.Errorf("mapped current period = %+v", view)
	}
	wantTransition := time.Date(2026, time.December, 19, 18, 0, 0, 0, time.UTC)
	if !view.LastTransition.Equal(wantTransition) {
		t.Errorf("LastTransition = %v, want %v", view.LastTransition, wantTransition)
	}
	if view.Success[0].Detail != detailScaledToZero || view.Failed[0].Detail != reasonConflict {
		t.Errorf("mapped result details = %+v / %+v", view.Success[0], view.Failed[0])
	}
	wantReady := &domainscaler.ReadyView{
		Status: domainscaler.ReadyFalse, Reason: domainscaler.ReasonScalingFailed, Message: readySummary,
	}
	if ready == nil || *ready != *wantReady {
		t.Errorf("Ready condition = %+v, want %+v", ready, wantReady)
	}
	if strings.Contains(fmt.Sprintf("%+v", view), "super-secret-credentials") {
		t.Error("view leaks authSecret")
	}
}

func TestMapUpstreamGcp(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{
		keyAPIVersion: scalerAPI,
		keyKind:       KindGcp,
		keyMetadata:   map[string]any{keyName: stepVMs, keyGeneration: int64(1)},
		keySpec: map[string]any{
			keyDryRun: true,
			keyPeriods: []any{map[string]any{
				keyType: domainscaler.PeriodUp,
				keyTime: map[string]any{"fixed": map[string]any{
					keyStartTime:  fixedStartTime,
					keyEndTime:    fixedEndTime,
					keyTimezone:   "UTC",
					keyOnce:       true,
					"gracePeriod": "30s",
					"reverse":     true,
				}},
			}},
			"resources": map[string]any{"types": []any{"vm-instances"}},
			keyConfig: map[string]any{
				"projectId":   testProjectID,
				"region":      testRegion,
				keyAuthSecret: "gcp-secret",
			},
		},
		keyStatus: map[string]any{
			keyCurrentPeriod: map[string]any{keyType: domainscaler.PeriodNoAction},
		},
	}}
	converted, err := convertUpstream(obj)
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := converted.(*v1alpha3.Gcp)
	if !ok {
		t.Fatalf("converted type = %T, want *v1alpha3.Gcp", converted)
	}
	if typed.Spec.Config.AuthSecret != nil {
		t.Errorf("typed AuthSecret = %q, want nil", *typed.Spec.Config.AuthSecret)
	}
	var view domainscaler.View
	ready, err := mapUpstream(converted, &view)
	if err != nil {
		t.Fatal(err)
	}
	if view.Kind != KindGcp || !view.DryRun || view.ProjectID != testProjectID || view.Region != testRegion {
		t.Errorf("mapped Gcp view = %+v", view)
	}
	if fmt.Sprint(view.ResourceTypes) != "[vm-instances]" || len(view.Periods) != 1 {
		t.Fatalf("mapped Gcp resources/periods = %+v", view)
	}
	period := view.Periods[0]
	if period.Recurring || !period.Once || !period.Reverse || period.Timezone != "UTC" || period.GracePeriod != "30s" ||
		period.Start != fixedStartTime || period.End != fixedEndTime {
		t.Errorf("mapped fixed period = %+v", period)
	}
	if ready != nil {
		t.Errorf("Ready condition = %+v, want nil", ready)
	}
	if strings.Contains(fmt.Sprintf("%+v", view), "gcp-secret") {
		t.Error("view leaks authSecret")
	}
}

func TestMapUpstreamFlow(t *testing.T) {
	obj := flowObject([]any{map[string]any{
		"name": stepApps, keyKind: KindK8s, keyPeriodType: domainscaler.PeriodDown, keyPeriodName: periodNight,
		keyReady: domainscaler.ReadyTrue, keySuccessCount: int64(12), keyFailedCount: int64(2),
	}})
	converted, err := convertUpstream(obj)
	if err != nil {
		t.Fatal(err)
	}
	var view domainscaler.View
	ready, err := mapUpstream(converted, &view)
	if err != nil {
		t.Fatal(err)
	}
	if view.Kind != KindFlow || len(view.Steps) != 1 || view.Steps[0].Name != stepApps {
		t.Fatalf("mapped Flow view = %+v", view)
	}
	step := view.Steps[0]
	if step.Kind != KindK8s || step.PeriodType != domainscaler.PeriodDown || step.PeriodName != periodNight ||
		step.Ready != domainscaler.ReadyTrue || step.SuccessCount != 12 || step.FailedCount != 2 {
		t.Errorf("mapped Flow step = %+v", step)
	}
	if view.PeriodType != domainscaler.PeriodDown || view.PeriodName != periodNight || len(view.Periods) != 1 {
		t.Fatalf("mapped Flow periods = %+v", view)
	}
	period := view.Periods[0]
	if !period.Recurring || period.Name != periodNight || period.Type != domainscaler.PeriodDown ||
		period.Start != "20:00" || period.End != "23:00" || fmt.Sprint(period.Days) != "[mon tue]" {
		t.Errorf("mapped Flow period = %+v", period)
	}
	if ready == nil || ready.Status != readyUnknown || ready.Reason != reasonChildrenNotReady {
		t.Errorf("Ready condition = %+v", ready)
	}
}

func TestConvertUpstreamFlowStripsNestedAuthSecrets(t *testing.T) {
	obj := flowObject(nil)
	const (
		k8sSecret = "flow-k8s-secret"
		gcpSecret = "flow-gcp-secret"
	)
	if err := unstructured.SetNestedSlice(obj.Object, []any{map[string]any{
		keyName: stepApps, keyConfig: map[string]any{keyAuthSecret: k8sSecret},
	}}, keySpec, "resources", "k8s"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedSlice(obj.Object, []any{map[string]any{
		keyName: stepVMs, keyConfig: map[string]any{keyAuthSecret: gcpSecret},
	}}, keySpec, "resources", "gcp"); err != nil {
		t.Fatal(err)
	}

	converted, err := convertUpstream(obj)
	if err != nil {
		t.Fatalf("convertUpstream: %v", err)
	}
	typed, ok := converted.(*v1alpha3.Flow)
	if !ok {
		t.Fatalf("converted type = %T, want *v1alpha3.Flow", converted)
	}
	if len(typed.Spec.Resources.K8s) != 1 || typed.Spec.Resources.K8s[0].Config.AuthSecret != nil {
		t.Errorf("typed Flow K8s config = %+v, want nil AuthSecret", typed.Spec.Resources.K8s)
	}
	if len(typed.Spec.Resources.Gcp) != 1 || typed.Spec.Resources.Gcp[0].Config.AuthSecret != nil {
		t.Errorf("typed Flow Gcp config = %+v, want nil AuthSecret", typed.Spec.Resources.Gcp)
	}
	rawK8s := obj.Object[keySpec].(map[string]any)["resources"].(map[string]any)["k8s"].([]any)[0].(map[string]any)
	if got := rawK8s[keyConfig].(map[string]any)[keyAuthSecret]; got != k8sSecret {
		t.Errorf("conversion mutated input K8s authSecret = %v", got)
	}

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	for _, secret := range []string{k8sSecret, gcpSecret} {
		if strings.Contains(fmt.Sprintf("%+v", view), secret) {
			t.Errorf("domain view exposes %q", secret)
		}
	}
}

func TestMapUpstreamFlowResourcesPresence(t *testing.T) {
	absent := flowObject(nil)
	converted, err := convertUpstream(absent)
	if err != nil {
		t.Fatal(err)
	}
	var view domainscaler.View
	if _, err := mapUpstream(converted, &view); err != nil {
		t.Fatal(err)
	}
	if view.Steps != nil {
		t.Fatalf("absent resources steps = %#v, want nil", view.Steps)
	}

	empty := flowObject([]any{})
	converted, err = convertUpstream(empty)
	if err != nil {
		t.Fatal(err)
	}
	view = domainscaler.View{}
	if _, err := mapUpstream(converted, &view); err != nil {
		t.Fatal(err)
	}
	if view.Steps == nil || len(view.Steps) != 0 {
		t.Fatalf("empty resources steps = %#v, want non-nil empty", view.Steps)
	}
}

func TestMapK8sClonesNamespaceSlices(t *testing.T) {
	t.Parallel()

	in := &v1alpha3.K8s{}
	in.Spec.Config.Namespaces = []string{namespaceStaging}
	in.Spec.Config.ExcludeNamespaces = []string{"kube-system"}
	var view domainscaler.View
	mapK8s(in, &view)

	if len(view.Namespaces) != 1 || len(view.ExcludeNamespaces) != 1 {
		t.Fatalf("mapped namespaces = %+v / %+v", view.Namespaces, view.ExcludeNamespaces)
	}
	view.Namespaces[0] = testMutated
	view.ExcludeNamespaces[0] = testMutated
	if in.Spec.Config.Namespaces[0] != namespaceStaging {
		t.Errorf("Namespaces aliases typed input: %+v", in.Spec.Config.Namespaces)
	}
	if in.Spec.Config.ExcludeNamespaces[0] != "kube-system" {
		t.Errorf("ExcludeNamespaces aliases typed input: %+v", in.Spec.Config.ExcludeNamespaces)
	}
}
