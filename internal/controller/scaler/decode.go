// Package scaler watches KubeCloudScaler objects (K8s, Gcp and Flow) and
// projects them into the scaler read store: it decodes each object into a
// domain view, joins Flow children into Flow steps, routes each card to its
// portal, and discovers which kinds the cluster serves.
//
// KubeCloudScaler is watched as unstructured objects: this package reads the
// fields it needs from the JSON shape and never imports the kubecloudscaler
// module.
package scaler

import (
	"errors"
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

// Kinds of kubecloudscaler.cloud/v1alpha3 objects the portal decodes. They
// alias the domain constants.
const (
	KindK8s  = domainscaler.KindK8s
	KindGcp  = domainscaler.KindGcp
	KindFlow = domainscaler.KindFlow
)

const readyConditionType = "Ready"

// Decode projects a kubecloudscaler.cloud/v1alpha3 K8s, Gcp, or Flow object
// into a domain view.
//
// The returned view has an empty Portal: the reconciler sets it. Every slice
// on the view is freshly allocated, so the view never aliases obj. The
// spec.config.authSecret field is never read.
//
// For Flow objects, Steps is built from status.resources when that field is
// present (an empty list gives an empty, non-nil slice). When it is absent,
// Steps is nil and the reconciler fills it from the children.
//
// Ready is derived from the period type reported in status.currentPeriod,
// before the schedule fallback fills an empty PeriodType: a scaler that never
// reported a period gets an unknown Ready rather than one inferred from the
// portal's own schedule prediction.
//
// If the periods cannot be decoded or evaluated (malformed days list, bad
// timezone, time format, or day), ScheduleError holds the reason, the
// schedule-derived fields (InWindow, NextTransition, NextTransitionTimezone,
// Approximate) stay zero, and the view is still returned so the portal still
// shows its card.
func Decode(obj *unstructured.Unstructured, now time.Time) (domainscaler.View, error) {
	if obj == nil {
		return domainscaler.View{}, errors.New("decode scaler: nil object")
	}
	kind := obj.GetKind()
	switch kind {
	case KindK8s, KindGcp, KindFlow:
	default:
		return domainscaler.View{}, fmt.Errorf("decode scaler: unsupported kind %q", kind)
	}
	if obj.GetName() == "" {
		return domainscaler.View{}, errors.New("decode scaler: object has no name")
	}

	view := domainscaler.View{
		Kind:       kind,
		Name:       obj.GetName(),
		UID:        string(obj.GetUID()),
		Generation: obj.GetGeneration(),
	}

	periodsErr := decodeSpec(obj, &view)
	decodeStatus(obj, &view)

	if periodsErr != nil {
		view.ScheduleError = periodsErr.Error()
		return view, nil
	}
	res, err := domainscaler.EvaluateSchedule(view.Periods, now)
	if err != nil {
		view.ScheduleError = err.Error()
		return view, nil
	}
	view.InWindow = res.InWindow
	view.NextTransition = res.NextTransition
	view.NextTransitionTimezone = res.NextTransitionTimezone
	view.Approximate = res.Approximate
	if view.PeriodType == "" {
		view.PeriodType = res.ActiveType
	}
	return view, nil
}

// decodeSpec copies the spec fields. It returns the first malformed period
// field; the periods decoded so far are still set.
func decodeSpec(obj *unstructured.Unstructured, view *domainscaler.View) error {
	if view.Kind != KindFlow {
		view.DryRun, _, _ = unstructured.NestedBool(obj.Object, "spec", "dryRun")
		view.ResourceTypes = stringSlice(obj.Object, "spec", "resources", "types")
	}
	switch view.Kind {
	case KindK8s:
		view.Namespaces = stringSlice(obj.Object, "spec", "config", "namespaces")
		view.ExcludeNamespaces = stringSlice(obj.Object, "spec", "config", "excludeNamespaces")
	case KindGcp:
		view.ProjectID, _, _ = unstructured.NestedString(obj.Object, "spec", "config", "projectId")
		view.Region, _, _ = unstructured.NestedString(obj.Object, "spec", "config", "region")
	}
	var err error
	view.Periods, err = decodePeriods(obj.Object)
	return err
}

func decodePeriods(obj map[string]any) ([]domainscaler.PeriodWindow, error) {
	raw, _, _ := unstructured.NestedSlice(obj, "spec", "periods")
	periods := make([]domainscaler.PeriodWindow, 0, len(raw))
	var firstErr error
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		w := domainscaler.PeriodWindow{
			Name: str(m, "name"),
			Type: str(m, "type"),
		}
		timeSpec, _ := m["time"].(map[string]any)
		if rec, ok := timeSpec["recurring"].(map[string]any); ok {
			w.Recurring = true
			days, _, err := unstructured.NestedStringSlice(rec, "days")
			if err != nil && firstErr == nil {
				// A malformed list must not widen the window to every day.
				firstErr = fmt.Errorf("period %q: invalid days: %w", w.Name, err)
			}
			if len(days) > 0 {
				w.Days = days
			}
			fillWindow(&w, rec)
		} else if fixed, ok := timeSpec["fixed"].(map[string]any); ok {
			fillWindow(&w, fixed)
		}
		periods = append(periods, w)
	}
	if len(periods) == 0 {
		periods = nil
	}
	return periods, firstErr
}

// fillWindow copies the fields shared by recurring and fixed periods.
func fillWindow(w *domainscaler.PeriodWindow, m map[string]any) {
	w.Start = str(m, "startTime")
	w.End = str(m, "endTime")
	w.Timezone = str(m, "timezone")
	w.GracePeriod = str(m, "gracePeriod")
	w.Once, _ = m["once"].(bool)
	w.Reverse, _ = m["reverse"].(bool)
}

func decodeStatus(obj *unstructured.Unstructured, view *domainscaler.View) {
	status, _ := obj.Object["status"].(map[string]any)

	if observed, ok := int64Value(status["observedGeneration"]); ok {
		view.ObservedGeneration = observed
		view.Stale = observed < view.Generation
	}

	period, _ := status["currentPeriod"].(map[string]any)
	view.PeriodType = str(period, "type")
	view.PeriodName = str(period, "name")
	if ts := str(period, "lastTransitionTime"); ts != "" {
		if t, err := time.Parse(time.RFC3339, ts); err == nil {
			view.LastTransition = t
		}
	}
	view.Success = successRows(period["success"])
	view.Failed = failedRows(period["failed"])

	view.Ready = domainscaler.DeriveReady(readyCondition(status["conditions"]), view.PeriodType, len(view.Failed))

	if view.Kind == KindFlow {
		view.Steps = flowSteps(status["resources"])
	}
}

func readyCondition(raw any) *domainscaler.ReadyView {
	list, _ := raw.([]any)
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok || str(m, "type") != readyConditionType {
			continue
		}
		return &domainscaler.ReadyView{
			Status:  str(m, "status"),
			Reason:  str(m, "reason"),
			Message: str(m, "message"),
		}
	}
	return nil
}

func successRows(raw any) []domainscaler.ResourceResult {
	return resultRows(raw, "comment")
}

func failedRows(raw any) []domainscaler.ResourceResult {
	return resultRows(raw, "reason")
}

// resultRows decodes success or failed rows. detailKey is "comment" for
// success rows and "reason" for failed rows.
func resultRows(raw any, detailKey string) []domainscaler.ResourceResult {
	list, _ := raw.([]any)
	if len(list) == 0 {
		return nil
	}
	rows := make([]domainscaler.ResourceResult, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		rows = append(rows, domainscaler.ResourceResult{
			Kind:      str(m, "kind"),
			Namespace: str(m, "namespace"),
			Name:      str(m, "name"),
			Detail:    str(m, detailKey),
		})
	}
	return rows
}

// flowSteps returns nil when status.resources is absent and an empty non-nil
// slice when it is present but empty.
func flowSteps(raw any) []domainscaler.Step {
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	steps := make([]domainscaler.Step, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		success, _ := int64Value(m["successCount"])
		failed, _ := int64Value(m["failedCount"])
		steps = append(steps, domainscaler.Step{
			Name:         str(m, "name"),
			Kind:         str(m, "kind"),
			PeriodType:   str(m, "periodType"),
			PeriodName:   str(m, "periodName"),
			Ready:        str(m, "ready"),
			SuccessCount: int32(success), //nolint:gosec // counts come from an int32 API field
			FailedCount:  int32(failed),  //nolint:gosec // counts come from an int32 API field
		})
	}
	return steps
}

// str returns m[key] when it is a string, and "" otherwise. A nil map is fine.
func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// stringSlice returns a copy of the string list at path. It returns nil when
// the field is absent, empty, not a list, or holds a non-string item.
func stringSlice(obj map[string]any, path ...string) []string {
	out, found, err := unstructured.NestedStringSlice(obj, path...)
	if err != nil || !found || len(out) == 0 {
		return nil
	}
	return out
}

// int64Value reads a JSON number that may have been decoded as int64, int32,
// int, or float64; a float64 is truncated toward zero. Any other type
// returns false.
func int64Value(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int32:
		return int64(n), true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}
