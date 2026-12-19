package scaler

import (
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

// decodeLegacySpec copies the spec fields tolerantly when typed conversion
// fails. It returns the first malformed period field; the periods decoded so
// far are still set.
func decodeLegacySpec(obj *unstructured.Unstructured, view *domainscaler.View) error {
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

// decodeLegacyFlowStatus preserves current-period fields that are not
// represented by the upstream FlowStatus API.
func decodeLegacyFlowStatus(obj *unstructured.Unstructured, view *domainscaler.View) {
	status, _ := obj.Object["status"].(map[string]any)
	period, _ := status["currentPeriod"].(map[string]any)
	if ts := str(period, "lastTransitionTime"); ts != "" {
		if parsed, err := time.Parse(time.RFC3339, ts); err == nil {
			view.LastTransition = parsed
		}
	}
	view.Success = successRows(period["success"])
	view.Failed = failedRows(period["failed"])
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

func observedGenerationPresent(obj *unstructured.Unstructured) bool {
	status, _ := obj.Object["status"].(map[string]any)
	_, found := status["observedGeneration"]
	return found
}

func setObservedGenerationStale(obj *unstructured.Unstructured, view *domainscaler.View) {
	if !observedGenerationPresent(obj) {
		return
	}
	status, _ := obj.Object["status"].(map[string]any)
	observed, ok := int64Value(status["observedGeneration"])
	if !ok {
		return
	}
	view.ObservedGeneration = observed
	view.Stale = observed < view.Generation
}

func flowResourcesPresent(obj *unstructured.Unstructured) bool {
	_, found, _ := unstructured.NestedSlice(obj.Object, "status", "resources")
	return found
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
