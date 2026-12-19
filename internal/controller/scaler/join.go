package scaler

import (
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/golgoth31/sreportal/internal/adapter"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

// PortalOf returns the portal annotation, or main when it is absent.
func PortalOf(obj *unstructured.Unstructured) string {
	if v := obj.GetAnnotations()[adapter.PortalAnnotationKey]; v != "" {
		return v
	}
	return defaultPortal
}

// FlowParentName reports the Flow parent when obj is a Flow child.
// A child is an object whose controller ownerRef has kind Flow and
// apiGroup kubecloudscaler.cloud.
func FlowParentName(obj *unstructured.Unstructured) (string, bool) {
	ref := metav1.GetControllerOf(obj)
	if ref == nil {
		return "", false
	}
	if ref.Kind != KindFlow {
		return "", false
	}
	if apiGroup(ref.APIVersion) != scalerGroup {
		return "", false
	}
	return ref.Name, true
}

// FlowChildren returns the children of flowName. Controller ownerRefs win;
// the flow label is used only when no owned child matches.
func FlowChildren(objects []unstructured.Unstructured, flowName string) []unstructured.Unstructured {
	var owned, labeled []unstructured.Unstructured
	for i := range objects {
		obj := objects[i]
		if parent, ok := FlowParentName(&obj); ok && parent == flowName {
			owned = append(owned, obj)
			continue
		}
		if obj.GetLabels()[flowLabel] == flowName {
			labeled = append(labeled, obj)
		}
	}
	if len(owned) > 0 {
		return owned
	}
	return labeled
}

// JoinFlowSteps fills Flow steps from children when status.resources is
// absent, and attaches child failures when steps are already present.
func JoinFlowSteps(children []unstructured.Unstructured, view *domainscaler.View, now time.Time) error {
	if view.Steps != nil {
		return attachChildFailures(children, view, now)
	}
	steps := make([]domainscaler.Step, 0, len(children))
	for i := range children {
		step, err := stepFromChild(&children[i], now)
		if err != nil {
			return err
		}
		steps = append(steps, step)
	}
	view.Steps = steps
	return nil
}

func attachChildFailures(children []unstructured.Unstructured, view *domainscaler.View, now time.Time) error {
	byName := make(map[string]unstructured.Unstructured, len(children))
	for i := range children {
		byName[stepName(&children[i])] = children[i]
	}
	for i := range view.Steps {
		child, ok := byName[view.Steps[i].Name]
		if !ok {
			continue
		}
		decoded, err := Decode(&child, now)
		if err != nil {
			return err
		}
		view.Steps[i].Failed = decoded.Failed
		if n := int32(len(decoded.Failed)); n > view.Steps[i].FailedCount { //nolint:gosec // status row counts fit in int32
			view.Steps[i].FailedCount = n
		}
	}
	return nil
}

func apiGroup(apiVersion string) string {
	group, _, _ := strings.Cut(apiVersion, "/")
	return group
}

func stepName(obj *unstructured.Unstructured) string {
	if name := obj.GetLabels()[resourceLabel]; name != "" {
		return name
	}
	return obj.GetName()
}

func stepFromChild(obj *unstructured.Unstructured, now time.Time) (domainscaler.Step, error) {
	view, err := Decode(obj, now)
	if err != nil {
		return domainscaler.Step{}, err
	}
	return domainscaler.Step{
		Name:         stepName(obj),
		Kind:         view.Kind,
		PeriodType:   view.PeriodType,
		PeriodName:   view.PeriodName,
		Ready:        view.Ready.Status,
		SuccessCount: int32(len(view.Success)), //nolint:gosec // status row counts fit in int32
		FailedCount:  int32(len(view.Failed)),  //nolint:gosec // status row counts fit in int32
		Failed:       view.Failed,
	}, nil
}
