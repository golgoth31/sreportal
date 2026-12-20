package scaler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

// decodeNow is 23:00 in Europe/Paris, inside the 19:00-00:00 fixture window
// (an endTime of 00:00 is the end of the day).
const (
	periodNight            = "night"
	keyName                = "name"
	keyType                = "type"
	keyStatus              = "status"
	keyKind                = "kind"
	keyAPIVersion          = "apiVersion"
	keyMetadata            = "metadata"
	keySpec                = "spec"
	keyPeriods             = "periods"
	stepVMs                = "vms"
	scalerAPI              = "kubecloudscaler.cloud/v1alpha3"
	failedAPI              = "api"
	reasonConflict         = "conflict"
	keyGeneration          = "generation"
	keyTime                = "time"
	keyStartTime           = "startTime"
	keyEndTime             = "endTime"
	reasonChildrenNotReady = "ChildrenNotReady"
	keyPeriodType          = "periodType"
	typeDeployments        = "deployments"
	readyUnknown           = "Unknown"
	keyReason              = "reason"
	dayMonday              = "mon"
	readySummary           = "1 succeeded, 1 failed"
	namespaceStaging       = "staging"
	detailScaledToZero     = "scaled to 0"
	timezoneEuropeParis    = "Europe/Paris"
	periodStartEvening     = "19:00"
	periodEndMidnight      = "00:00"
	fixedStartTime         = "2026-12-19 00:00:00"
	fixedEndTime           = "2026-12-20 00:00:00"
	keyConfig              = "config"
	testProjectID          = "proj-1"
	testRegion             = "europe-west1"
	keyAuthSecret          = "authSecret"
	keyCurrentPeriod       = "currentPeriod"
	keyReady               = "ready"
	keyFailedCount         = "failedCount"
	keySuccessCount        = "successCount"
	keyPeriodName          = "periodName"
	keyDryRun              = "dryRun"
	keyTimezone            = "timezone"
	keyOnce                = "once"
	keyReverse             = "reverse"
	keyGracePeriod         = "gracePeriod"
	keyComment             = "comment"
	keyConvertScalerK8s    = "convert scaler K8s"
	testMutated            = "mutated"
	stepWeb                = "web"
)

var decodeNow = time.Date(2026, time.December, 19, 22, 0, 0, 0, time.UTC)

func loadFixture(t *testing.T, name string) *unstructured.Unstructured {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	obj := &unstructured.Unstructured{}
	if err := obj.UnmarshalJSON(data); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", name, err)
	}
	return obj
}

func setMalformedRecurringDays(t *testing.T, obj *unstructured.Unstructured) {
	t.Helper()

	periods, _, _ := unstructured.NestedSlice(obj.Object, keySpec, keyPeriods)
	rec := periods[0].(map[string]any)[keyTime].(map[string]any)["recurring"].(map[string]any)
	rec["days"] = []any{dayMonday, int64(2)}
	if err := unstructured.SetNestedSlice(obj.Object, periods, keySpec, keyPeriods); err != nil {
		t.Fatal(err)
	}
}

func setRecurringPeriodField(t *testing.T, obj *unstructured.Unstructured, key string, value any) {
	t.Helper()

	periods, _, _ := unstructured.NestedSlice(obj.Object, keySpec, keyPeriods)
	rec := periods[0].(map[string]any)[keyTime].(map[string]any)["recurring"].(map[string]any)
	rec[key] = value
	if err := unstructured.SetNestedSlice(obj.Object, periods, keySpec, keyPeriods); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeCurrentStatus(t *testing.T) {
	t.Parallel()

	view, err := Decode(loadFixture(t, "status-current.json"), decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if view.Portal != "" {
		t.Errorf("Portal = %q, want empty", view.Portal)
	}
	if view.Kind != KindK8s || view.Name != standaloneK8s {
		t.Errorf("identity = %s/%s", view.Kind, view.Name)
	}
	if view.UID != "6b1f0a52-6e5c-4d0e-9a55-3a1f2c9d7e10" {
		t.Errorf("UID = %q", view.UID)
	}
	want := domainscaler.ReadyView{Status: domainscaler.ReadyFalse, Reason: domainscaler.ReasonScalingFailed}
	if view.Ready != want {
		t.Errorf("Ready = %+v, want %+v", view.Ready, want)
	}
	if len(view.Failed) != 1 {
		t.Fatalf("Failed = %+v", view.Failed)
	}
	if view.Failed[0].Namespace != "" {
		t.Errorf("failed namespace = %q, want empty", view.Failed[0].Namespace)
	}
	if view.Failed[0].Name != failedAPI || view.Failed[0].Detail != reasonConflict {
		t.Errorf("failed row = %+v", view.Failed[0])
	}
	if view.Stale {
		t.Error("Stale = true, want false when observedGeneration is absent")
	}
	if !view.DryRun {
		t.Error("DryRun = false, want true")
	}
	if got := fmt.Sprintf("%+v", view); strings.Contains(got, "super-secret-credentials") {
		t.Errorf("view leaks authSecret: %s", got)
	}
}

func TestDecodeReadyStatus(t *testing.T) {
	t.Parallel()

	view, err := Decode(loadFixture(t, "status-with-ready.json"), decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	want := domainscaler.ReadyView{
		Status:  domainscaler.ReadyFalse,
		Reason:  domainscaler.ReasonScalingFailed,
		Message: readySummary,
	}
	if view.Ready != want {
		t.Errorf("Ready = %+v, want %+v", view.Ready, want)
	}
	if len(view.Failed) != 1 || view.Failed[0].Namespace != namespaceStaging {
		t.Errorf("Failed = %+v, want namespace staging", view.Failed)
	}
	if len(view.Success) != 1 || view.Success[0].Namespace != namespaceStaging || view.Success[0].Detail != detailScaledToZero {
		t.Errorf("Success = %+v", view.Success)
	}
	if view.Stale {
		t.Error("Stale = true, want false")
	}
	if view.Generation != 3 || view.ObservedGeneration != 3 {
		t.Errorf("generations = %d/%d", view.Generation, view.ObservedGeneration)
	}
	wantTransition := time.Date(2026, time.December, 19, 18, 0, 0, 0, time.UTC)
	if !view.LastTransition.Equal(wantTransition) {
		t.Errorf("LastTransition = %v, want %v", view.LastTransition, wantTransition)
	}
}

func TestDecodeSpecSummaryAndSchedule(t *testing.T) {
	t.Parallel()

	view, err := Decode(loadFixture(t, "status-current.json"), decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if view.PeriodType != domainscaler.PeriodDown || view.PeriodName != periodNight {
		t.Errorf("period = %s/%s", view.PeriodType, view.PeriodName)
	}
	if got := fmt.Sprint(view.ResourceTypes); got != "[deployments statefulsets]" {
		t.Errorf("ResourceTypes = %s", got)
	}
	if got := fmt.Sprint(view.Namespaces); got != "[staging dev]" {
		t.Errorf("Namespaces = %s", got)
	}
	if got := fmt.Sprint(view.ExcludeNamespaces); got != "[kube-system]" {
		t.Errorf("ExcludeNamespaces = %s", got)
	}
	if len(view.Periods) != 1 {
		t.Fatalf("Periods = %+v", view.Periods)
	}
	p := view.Periods[0]
	if !p.Recurring || p.Type != domainscaler.PeriodDown || p.Name != periodNight || p.Timezone != timezoneEuropeParis ||
		p.Start != periodStartEvening || p.End != periodEndMidnight || fmt.Sprint(p.Days) != "[all]" {
		t.Errorf("period window = %+v", p)
	}
	if !view.InWindow {
		t.Error("InWindow = false, want true")
	}
	wantNext := time.Date(2026, time.December, 19, 22, 59, 59, 0, time.UTC) // 23:59:59 Paris
	if !view.NextTransition.Equal(wantNext) {
		t.Errorf("NextTransition = %v, want %v", view.NextTransition, wantNext)
	}
}

func TestDecodeStale(t *testing.T) {
	t.Parallel()

	obj := loadFixture(t, "status-with-ready.json")
	if err := unstructured.SetNestedField(obj.Object, int64(2), "status", "observedGeneration"); err != nil {
		t.Fatal(err)
	}

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !view.Stale {
		t.Error("Stale = false, want true when observedGeneration < generation")
	}
}

func TestDecodeGcp(t *testing.T) {
	t.Parallel()

	obj := &unstructured.Unstructured{Object: map[string]any{
		keyAPIVersion: scalerAPI,
		keyKind:       KindGcp,
		keyMetadata:   map[string]any{keyName: stepVMs, keyGeneration: int64(1)},
		keySpec: map[string]any{
			keyPeriods: []any{map[string]any{
				keyType: domainscaler.PeriodUp,
				keyTime: map[string]any{"fixed": map[string]any{
					keyStartTime: fixedStartTime,
					keyEndTime:   fixedEndTime,
					keyOnce:      true,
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

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if view.ProjectID != testProjectID || view.Region != testRegion {
		t.Errorf("project/region = %s/%s", view.ProjectID, view.Region)
	}
	if len(view.Periods) != 1 || view.Periods[0].Recurring || !view.Periods[0].Once {
		t.Errorf("Periods = %+v", view.Periods)
	}
	if !view.Approximate {
		t.Error("Approximate = false, want true for once")
	}
	wantReady := domainscaler.ReadyView{Status: domainscaler.ReadyTrue, Reason: domainscaler.ReasonNoAction}
	if view.Ready != wantReady {
		t.Errorf("Ready = %+v, want %+v", view.Ready, wantReady)
	}
	if strings.Contains(fmt.Sprintf("%+v", view), "gcp-secret") {
		t.Error("view leaks authSecret")
	}
}

func flowObject(resources any) *unstructured.Unstructured {
	status := map[string]any{
		keyCurrentPeriod: map[string]any{keyType: domainscaler.PeriodDown, keyName: periodNight},
		"conditions": []any{map[string]any{
			"type": "Ready", "status": readyUnknown, "reason": reasonChildrenNotReady,
		}},
	}
	if resources != nil {
		status["resources"] = resources
	}
	return &unstructured.Unstructured{Object: map[string]any{
		keyAPIVersion: scalerAPI,
		keyKind:       KindFlow,
		keyMetadata:   map[string]any{keyName: "full-env", keyGeneration: int64(2)},
		keySpec: map[string]any{
			keyPeriods: []any{map[string]any{
				keyType: domainscaler.PeriodDown, keyName: periodNight,
				keyTime: map[string]any{"recurring": map[string]any{
					"days": []any{dayMonday, "tue"}, keyStartTime: "20:00", keyEndTime: "23:00",
				}},
			}},
		},
		keyStatus: status,
	}}
}

func TestDecodeFlowSteps(t *testing.T) {
	t.Parallel()

	view, err := Decode(flowObject([]any{
		map[string]any{
			"name": stepApps, keyKind: "K8s", keyPeriodType: domainscaler.PeriodDown, keyPeriodName: "night",
			keyReady: "True", keySuccessCount: int64(12),
		},
		map[string]any{
			keyName: stepVMs, keyKind: "Gcp", keyReady: "False", keyFailedCount: int64(1),
		},
	}), decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if view.DryRun {
		t.Error("Flow DryRun = true, want false")
	}
	want := []domainscaler.Step{
		{Name: stepApps, Kind: "K8s", PeriodType: domainscaler.PeriodDown, PeriodName: "night", Ready: "True", SuccessCount: 12},
		{Name: "vms", Kind: "Gcp", Ready: "False", FailedCount: 1},
	}
	if len(view.Steps) != len(want) {
		t.Fatalf("Steps = %+v", view.Steps)
	}
	for i := range want {
		got := view.Steps[i]
		if got.Name != want[i].Name || got.Kind != want[i].Kind || got.PeriodType != want[i].PeriodType ||
			got.PeriodName != want[i].PeriodName || got.Ready != want[i].Ready ||
			got.SuccessCount != want[i].SuccessCount || got.FailedCount != want[i].FailedCount {
			t.Errorf("Steps[%d] = %+v, want %+v", i, got, want[i])
		}
	}
	if view.Ready.Status != readyUnknown || view.Ready.Reason != reasonChildrenNotReady {
		t.Errorf("Ready = %+v", view.Ready)
	}
}

func TestDecodeFlowStepsAbsentVersusEmpty(t *testing.T) {
	t.Parallel()

	absent, err := Decode(flowObject(nil), decodeNow)
	if err != nil {
		t.Fatalf("Decode absent: %v", err)
	}
	if absent.Steps != nil {
		t.Errorf("Steps with absent status.resources = %#v, want nil", absent.Steps)
	}

	empty, err := Decode(flowObject([]any{}), decodeNow)
	if err != nil {
		t.Fatalf("Decode empty: %v", err)
	}
	if empty.Steps == nil || len(empty.Steps) != 0 {
		t.Errorf("Steps with empty status.resources = %#v, want empty non-nil", empty.Steps)
	}
}

func TestDecodeFlowWithoutCurrentPeriodUsesSchedule(t *testing.T) {
	t.Parallel()

	obj := &unstructured.Unstructured{Object: map[string]any{
		keyAPIVersion: scalerAPI,
		keyKind:       KindFlow,
		keyMetadata:   map[string]any{keyName: "full-env", keyGeneration: int64(1)},
		keySpec: map[string]any{
			keyPeriods: []any{map[string]any{
				keyType: domainscaler.PeriodDown, keyName: periodNight,
				keyTime: map[string]any{"recurring": map[string]any{
					"days": []any{"all"}, keyStartTime: periodStartEvening, keyEndTime: periodEndMidnight,
					keyTimezone: timezoneEuropeParis,
				}},
			}},
		},
		keyStatus: map[string]any{
			"conditions": []any{map[string]any{
				"type": "Ready", "status": readyUnknown, "reason": reasonChildrenNotReady,
			}},
		},
	}}

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if view.PeriodType != domainscaler.PeriodDown {
		t.Errorf("PeriodType = %q, want %q from the active schedule", view.PeriodType, domainscaler.PeriodDown)
	}
	if !view.InWindow {
		t.Error("InWindow = false, want true")
	}
}

func TestDecodePrefersStatusPeriodType(t *testing.T) {
	t.Parallel()

	obj := loadFixture(t, "status-current.json")
	if err := unstructured.SetNestedField(obj.Object, domainscaler.PeriodUp, "status", keyCurrentPeriod, "type"); err != nil {
		t.Fatal(err)
	}

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if view.PeriodType != domainscaler.PeriodUp {
		t.Errorf("PeriodType = %q, want status %q", view.PeriodType, domainscaler.PeriodUp)
	}
}

func TestDecodeInvalidPeriodKeepsView(t *testing.T) {
	t.Parallel()

	obj := loadFixture(t, "status-current.json")
	periods, _, _ := unstructured.NestedSlice(obj.Object, "spec", "periods")
	rec := periods[0].(map[string]any)[keyTime].(map[string]any)["recurring"].(map[string]any)
	rec[keyTimezone] = "Nowhere/Land"
	if err := unstructured.SetNestedSlice(obj.Object, periods, "spec", "periods"); err != nil {
		t.Fatal(err)
	}

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if view.Name != standaloneK8s || len(view.Periods) != 1 {
		t.Errorf("view = %+v", view)
	}
	if !view.NextTransition.IsZero() || view.InWindow {
		t.Errorf("schedule fields set despite invalid period: %+v", view)
	}
}

func TestDecodeRejectsBadObjects(t *testing.T) {
	t.Parallel()

	if _, err := Decode(nil, decodeNow); err == nil {
		t.Error("nil object: want error")
	}
	obj := loadFixture(t, "status-current.json")
	obj.SetKind("Deployment")
	if _, err := Decode(obj, decodeNow); err == nil {
		t.Error("unsupported kind: want error")
	}
}

func TestDecodeDoesNotShareSlicesWithObject(t *testing.T) {
	t.Parallel()

	obj := loadFixture(t, "status-current.json")
	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	view.ResourceTypes[0] = testMutated
	view.Namespaces[0] = testMutated

	types, _, _ := unstructured.NestedStringSlice(obj.Object, "spec", "resources", "types")
	if types[0] != typeDeployments {
		t.Errorf("object mutated through view: %v", types)
	}
}

func TestDecodeTypedConversionError(t *testing.T) {
	obj := loadFixture(t, "status-current.json")
	if err := unstructured.SetNestedField(obj.Object, "not-a-bool", "spec", keyDryRun); err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(obj, decodeNow); err == nil {
		t.Fatal("Decode: want a typed conversion error")
	}
}

func TestDecodeLegacyFlowStatus(t *testing.T) {
	obj := flowObject(nil)
	if err := unstructured.SetNestedSlice(obj.Object, []any{map[string]any{
		keyKind: typeDeployments, keyName: stepWeb, keyComment: detailScaledToZero,
	}}, keyStatus, keyCurrentPeriod, "success"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedSlice(obj.Object, []any{map[string]any{
		keyKind: typeDeployments, keyName: failedAPI, keyReason: reasonConflict,
	}}, keyStatus, keyCurrentPeriod, "failed"); err != nil {
		t.Fatal(err)
	}

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(view.Success) != 1 || view.Success[0].Name != stepWeb || view.Success[0].Detail != detailScaledToZero {
		t.Errorf("Success = %+v, want legacy comment row", view.Success)
	}
	if len(view.Failed) != 1 || view.Failed[0].Name != failedAPI || view.Failed[0].Detail != reasonConflict {
		t.Errorf("Failed = %+v, want legacy reason row", view.Failed)
	}
}

func TestDecodeObservedGenerationPresence(t *testing.T) {
	obj := loadFixture(t, "status-current.json")
	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatal(err)
	}
	if view.Stale {
		t.Fatal("absent observedGeneration must not mark the view stale")
	}
	if err := unstructured.SetNestedField(obj.Object, int64(0), "status", "observedGeneration"); err != nil {
		t.Fatal(err)
	}
	view, err = Decode(obj, decodeNow)
	if err != nil {
		t.Fatal(err)
	}
	if !view.Stale {
		t.Fatal("explicit zero observedGeneration with generation 3 must mark the view stale")
	}
}

func TestDecodeMalformedDaysPreservesStatus(t *testing.T) {
	obj := loadFixture(t, "status-with-ready.json")
	setMalformedRecurringDays(t, obj)

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !strings.Contains(view.ScheduleError, "days") {
		t.Fatalf("ScheduleError = %q, want malformed days", view.ScheduleError)
	}
	if view.ObservedGeneration != 3 || view.Stale {
		t.Errorf("generations = %d/%d, stale %v; want observed 3 and not stale", view.ObservedGeneration, view.Generation, view.Stale)
	}
	if view.PeriodType != domainscaler.PeriodDown || view.PeriodName != periodNight {
		t.Errorf("current period = %s/%s, want down/night", view.PeriodType, view.PeriodName)
	}
	if len(view.Success) != 1 || len(view.Failed) != 1 || view.Failed[0].Detail != reasonConflict {
		t.Errorf("status rows = %+v / %+v, want one success and one conflict", view.Success, view.Failed)
	}
	wantTransition := time.Date(2026, time.December, 19, 18, 0, 0, 0, time.UTC)
	if !view.LastTransition.Equal(wantTransition) {
		t.Errorf("LastTransition = %v, want %v", view.LastTransition, wantTransition)
	}
	wantReady := domainscaler.ReadyView{
		Status: domainscaler.ReadyFalse, Reason: domainscaler.ReasonScalingFailed, Message: readySummary,
	}
	if view.Ready != wantReady {
		t.Errorf("Ready = %+v, want %+v", view.Ready, wantReady)
	}
}

func TestDecodeMalformedDaysPreservesLegacyFlow(t *testing.T) {
	obj := flowObject([]any{map[string]any{
		keyName: stepApps, keyKind: KindK8s, keyPeriodType: domainscaler.PeriodDown,
		keyPeriodName: periodNight, keyReady: domainscaler.ReadyTrue, keySuccessCount: int64(12),
	}})
	if err := unstructured.SetNestedSlice(obj.Object, []any{map[string]any{
		keyKind: typeDeployments, keyName: stepWeb, keyComment: detailScaledToZero,
	}}, keyStatus, keyCurrentPeriod, "success"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedSlice(obj.Object, []any{map[string]any{
		keyKind: typeDeployments, keyName: failedAPI, keyReason: reasonConflict,
	}}, keyStatus, keyCurrentPeriod, "failed"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(obj.Object, int64(1), keyStatus, "observedGeneration"); err != nil {
		t.Fatal(err)
	}
	unstructured.RemoveNestedField(obj.Object, keyStatus, "conditions")
	setMalformedRecurringDays(t, obj)

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !strings.Contains(view.ScheduleError, "days") {
		t.Fatalf("ScheduleError = %q, want malformed days", view.ScheduleError)
	}
	if view.ObservedGeneration != 1 || !view.Stale {
		t.Errorf("generations = %d/%d, stale %v; want observed 1 and stale", view.ObservedGeneration, view.Generation, view.Stale)
	}
	if len(view.Success) != 1 || view.Success[0].Detail != detailScaledToZero ||
		len(view.Failed) != 1 || view.Failed[0].Detail != reasonConflict {
		t.Errorf("legacy rows = %+v / %+v", view.Success, view.Failed)
	}
	if len(view.Steps) != 1 || view.Steps[0].Name != stepApps || view.Steps[0].SuccessCount != 12 {
		t.Errorf("Steps = %+v, want typed apps resource", view.Steps)
	}
	wantReady := domainscaler.ReadyView{Status: domainscaler.ReadyFalse, Reason: domainscaler.ReasonScalingFailed}
	if view.Ready != wantReady {
		t.Errorf("Ready = %+v, want derived %+v", view.Ready, wantReady)
	}
}

func TestDecodeTypedConversionErrorWithMalformedDays(t *testing.T) {
	obj := loadFixture(t, "status-current.json")
	if err := unstructured.SetNestedField(obj.Object, "not-a-bool", keySpec, keyDryRun); err != nil {
		t.Fatal(err)
	}
	setMalformedRecurringDays(t, obj)

	_, err := Decode(obj, decodeNow)
	if err == nil {
		t.Fatal("Decode: want the unrelated dryRun conversion error")
	}
	for _, want := range []string{keyConvertScalerK8s, keyDryRun} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Decode error = %q, want it to contain %q", err, want)
		}
	}
}

func TestDecodeLegacyFlowLastTransitionTime(t *testing.T) {
	obj := flowObject(nil)
	if err := unstructured.SetNestedField(obj.Object, "2026-12-19T18:00:00Z", keyStatus, keyCurrentPeriod, "lastTransitionTime"); err != nil {
		t.Fatal(err)
	}

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := time.Date(2026, time.December, 19, 18, 0, 0, 0, time.UTC)
	if !view.LastTransition.Equal(want) {
		t.Errorf("LastTransition = %v, want RFC3339 value %v", view.LastTransition, want)
	}
}

func TestDecodePeriodOnlyConversionErrorsPreserveView(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		mutate      func(*testing.T, *unstructured.Unstructured)
		wantReason  string
		wantPeriods int
	}{
		{
			name: "non-string startTime",
			mutate: func(t *testing.T, obj *unstructured.Unstructured) {
				setRecurringPeriodField(t, obj, keyStartTime, int64(1900))
			},
			wantReason: keyStartTime, wantPeriods: 1,
		},
		{
			name: "non-string endTime",
			mutate: func(t *testing.T, obj *unstructured.Unstructured) {
				setRecurringPeriodField(t, obj, keyEndTime, int64(700))
			},
			wantReason: keyEndTime, wantPeriods: 1,
		},
		{
			name: "non-string timezone",
			mutate: func(t *testing.T, obj *unstructured.Unstructured) {
				setRecurringPeriodField(t, obj, keyTimezone, int64(1))
			},
			wantReason: keyTimezone, wantPeriods: 1,
		},
		{
			name: "non-boolean once",
			mutate: func(t *testing.T, obj *unstructured.Unstructured) {
				setRecurringPeriodField(t, obj, keyOnce, "not-a-bool")
			},
			wantReason: keyOnce, wantPeriods: 1,
		},
		{
			name: "non-boolean reverse",
			mutate: func(t *testing.T, obj *unstructured.Unstructured) {
				setRecurringPeriodField(t, obj, keyReverse, "not-a-bool")
			},
			wantReason: keyReverse, wantPeriods: 1,
		},
		{
			name: "non-string gracePeriod",
			mutate: func(t *testing.T, obj *unstructured.Unstructured) {
				setRecurringPeriodField(t, obj, keyGracePeriod, int64(30))
			},
			wantReason: keyGracePeriod, wantPeriods: 1,
		},
		{
			name: "malformed period entry",
			mutate: func(t *testing.T, obj *unstructured.Unstructured) {
				if err := unstructured.SetNestedSlice(obj.Object, []any{"not-a-period"}, keySpec, keyPeriods); err != nil {
					t.Fatal(err)
				}
			},
			wantReason: "period", wantPeriods: 0,
		},
		{
			name: "malformed periods list",
			mutate: func(t *testing.T, obj *unstructured.Unstructured) {
				if err := unstructured.SetNestedField(obj.Object, "not-a-list", keySpec, keyPeriods); err != nil {
					t.Fatal(err)
				}
			},
			wantReason: "period", wantPeriods: 0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			obj := loadFixture(t, "status-with-ready.json")
			if err := unstructured.SetNestedField(obj.Object, int64(2), keyStatus, "observedGeneration"); err != nil {
				t.Fatal(err)
			}
			test.mutate(t, obj)

			view, err := Decode(obj, decodeNow)
			if err != nil {
				t.Fatalf("Decode returned a fatal error for a period-only failure: %v", err)
			}
			if !strings.Contains(view.ScheduleError, test.wantReason) {
				t.Errorf("ScheduleError = %q, want reason containing %q", view.ScheduleError, test.wantReason)
			}
			if view.Name != standaloneK8s || len(view.Periods) != test.wantPeriods {
				t.Errorf("view identity/periods = %s/%d, want %s/%d", view.Name, len(view.Periods), standaloneK8s, test.wantPeriods)
			}
			if view.PeriodType != domainscaler.PeriodDown || view.PeriodName != periodNight {
				t.Errorf("current period = %s/%s, want down/night", view.PeriodType, view.PeriodName)
			}
			if len(view.Success) != 1 || len(view.Failed) != 1 || view.Failed[0].Detail != reasonConflict {
				t.Errorf("status rows = %+v / %+v, want one success and one conflict", view.Success, view.Failed)
			}
			wantTransition := time.Date(2026, time.December, 19, 18, 0, 0, 0, time.UTC)
			if !view.LastTransition.Equal(wantTransition) {
				t.Errorf("LastTransition = %v, want %v", view.LastTransition, wantTransition)
			}
			if view.ObservedGeneration != 2 || !view.Stale {
				t.Errorf("generations = %d/%d, stale %v; want observed 2 and stale", view.ObservedGeneration, view.Generation, view.Stale)
			}
			wantReady := domainscaler.ReadyView{
				Status: domainscaler.ReadyFalse, Reason: domainscaler.ReasonScalingFailed, Message: readySummary,
			}
			if view.Ready != wantReady {
				t.Errorf("Ready = %+v, want %+v", view.Ready, wantReady)
			}
			if view.InWindow || !view.NextTransition.IsZero() || view.Approximate {
				t.Errorf("schedule-derived fields set despite conversion failure: %+v", view)
			}
		})
	}
}

func TestDecodeCombinedPeriodAndFieldConversionErrorsRemainFatal(t *testing.T) {
	t.Parallel()

	obj := loadFixture(t, "status-current.json")
	setRecurringPeriodField(t, obj, keyStartTime, int64(1900))
	if err := unstructured.SetNestedField(obj.Object, "not-a-bool", keySpec, keyDryRun); err != nil {
		t.Fatal(err)
	}

	_, err := Decode(obj, decodeNow)
	if err == nil {
		t.Fatal("Decode: want the unrelated dryRun conversion error")
	}
	for _, want := range []string{keyConvertScalerK8s, keyDryRun} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Decode error = %q, want it to contain %q", err, want)
		}
	}
}

func TestDecodePeriodConversionErrorPreservesLegacyFlow(t *testing.T) {
	t.Parallel()

	obj := flowObject([]any{map[string]any{
		keyName: stepApps, keyKind: KindK8s, keyPeriodType: domainscaler.PeriodDown,
		keyPeriodName: periodNight, keyReady: domainscaler.ReadyTrue, keySuccessCount: int64(12),
	}})
	if err := unstructured.SetNestedSlice(obj.Object, []any{map[string]any{
		keyKind: typeDeployments, keyName: stepWeb, keyComment: detailScaledToZero,
	}}, keyStatus, keyCurrentPeriod, "success"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedSlice(obj.Object, []any{map[string]any{
		keyKind: typeDeployments, keyName: failedAPI, keyReason: reasonConflict,
	}}, keyStatus, keyCurrentPeriod, "failed"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(obj.Object, int64(1), keyStatus, "observedGeneration"); err != nil {
		t.Fatal(err)
	}
	unstructured.RemoveNestedField(obj.Object, keyStatus, "conditions")
	setRecurringPeriodField(t, obj, keyStartTime, int64(2000))

	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode returned a fatal error for a Flow period-only failure: %v", err)
	}
	if !strings.Contains(view.ScheduleError, keyStartTime) {
		t.Errorf("ScheduleError = %q, want startTime conversion reason", view.ScheduleError)
	}
	if view.ObservedGeneration != 1 || !view.Stale {
		t.Errorf("generations = %d/%d, stale %v; want observed 1 and stale", view.ObservedGeneration, view.Generation, view.Stale)
	}
	if len(view.Success) != 1 || view.Success[0].Detail != detailScaledToZero ||
		len(view.Failed) != 1 || view.Failed[0].Detail != reasonConflict {
		t.Errorf("legacy rows = %+v / %+v", view.Success, view.Failed)
	}
	if len(view.Steps) != 1 || view.Steps[0].Name != stepApps || view.Steps[0].SuccessCount != 12 {
		t.Errorf("Steps = %+v, want typed apps resource", view.Steps)
	}
	wantReady := domainscaler.ReadyView{Status: domainscaler.ReadyFalse, Reason: domainscaler.ReasonScalingFailed}
	if view.Ready != wantReady {
		t.Errorf("Ready = %+v, want derived %+v", view.Ready, wantReady)
	}
}

func TestDecodeNamespaceSlicesNormalizeAbsentAndEmpty(t *testing.T) {
	t.Parallel()

	for _, field := range []string{"namespaces", "excludeNamespaces"} {
		for _, test := range []struct {
			name  string
			empty bool
		}{
			{name: "absent"},
			{name: "explicit empty", empty: true},
		} {
			t.Run(field+"/"+test.name, func(t *testing.T) {
				t.Parallel()

				obj := loadFixture(t, "status-current.json")
				if test.empty {
					if err := unstructured.SetNestedSlice(obj.Object, []any{}, keySpec, keyConfig, field); err != nil {
						t.Fatal(err)
					}
				} else {
					unstructured.RemoveNestedField(obj.Object, keySpec, keyConfig, field)
				}

				view, err := Decode(obj, decodeNow)
				if err != nil {
					t.Fatalf("Decode: %v", err)
				}
				got := view.ExcludeNamespaces
				if field == "namespaces" {
					got = view.Namespaces
				}
				if got != nil {
					t.Errorf("%s = %#v, want nil for %s", field, got, test.name)
				}
			})
		}
	}
}
