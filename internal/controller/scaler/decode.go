// Package scaler watches KubeCloudScaler objects (K8s, Gcp and Flow) and
// projects them into the scaler read store: it decodes each object into a
// domain view, joins Flow children into Flow steps, routes each card to its
// portal, and discovers which kinds the cluster serves.
//
// KubeCloudScaler is watched as unstructured objects: Decode converts them
// through the pinned API adapter. Legacy compatibility remains in
// upstream_compat.go.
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
// on the view is freshly allocated, so the view never aliases obj. Every
// authSecret key is stripped from the typed conversion copy and is never
// exposed in the view.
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
		Kind: obj.GetKind(), Name: obj.GetName(), UID: string(obj.GetUID()), Generation: obj.GetGeneration(),
	}
	typed, convertErr := convertUpstream(obj)
	var legacyPeriods []domainscaler.PeriodWindow
	var scheduleErr error
	if convertErr != nil {
		periodConvertErr := convertErr
		legacyErr := decodeLegacySpec(obj, &view)
		legacyPeriods = view.Periods

		// Reconvert without periods to distinguish a schedule-only failure from
		// an unrelated invalid field, which must still be returned to the caller.
		withoutPeriods := obj.DeepCopy()
		unstructured.RemoveNestedField(withoutPeriods.Object, "spec", "periods")
		typed, convertErr = convertUpstream(withoutPeriods)
		if convertErr != nil {
			return view, convertErr
		}
		scheduleErr = legacyErr
		if scheduleErr == nil {
			scheduleErr = fmt.Errorf("invalid spec.periods: %w", periodConvertErr)
		}
	}
	ready, mapErr := mapUpstream(typed, &view)
	if mapErr != nil {
		return view, mapErr
	}
	if scheduleErr != nil {
		view.Periods = legacyPeriods
		view.ScheduleError = scheduleErr.Error()
	}
	if obj.GetKind() == KindFlow {
		decodeLegacyFlowStatus(obj, &view)
		if !flowResourcesPresent(obj) {
			view.Steps = nil
		} else if len(view.Steps) == 0 {
			view.Steps = make([]domainscaler.Step, 0)
		}
	}
	setObservedGenerationStale(obj, &view)
	view.Ready = domainscaler.DeriveReady(ready, view.PeriodType, len(view.Failed))
	if view.ScheduleError != "" {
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
