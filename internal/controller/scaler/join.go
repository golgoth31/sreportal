package scaler

import (
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/golgoth31/sreportal/internal/adapter"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

// PortalOf returns the portal annotation, or main when it is absent. A Flow
// child's own annotation is ignored: it follows its parent Flow.
func PortalOf(obj *unstructured.Unstructured) string {
	if v := obj.GetAnnotations()[adapter.PortalAnnotationKey]; v != "" {
		return v
	}
	return defaultPortal
}

// FlowParentName reports the Flow parent when obj is a Flow child.
//
// A controller ownerRef of kind Flow in the kubecloudscaler.cloud API group
// names the parent. Otherwise a non-empty "flow" label does. An ownerRef of
// kind Flow from another API group is ignored, so the label still applies.
// Every caller (the reconciler, FlowChildren and the Portal refill) uses this
// one rule, so a child is never both a Flow step and a standalone card.
func FlowParentName(obj *unstructured.Unstructured) (string, bool) {
	if ref := metav1.GetControllerOf(obj); ref != nil &&
		ref.Kind == KindFlow && apiGroup(ref.APIVersion) == APIGroup && ref.Name != "" {
		return ref.Name, true
	}
	if name := obj.GetLabels()[flowLabel]; name != "" {
		return name, true
	}
	return "", false
}

// FlowChildren returns the objects whose FlowParentName is flowName.
func FlowChildren(objects []unstructured.Unstructured, flowName string) []unstructured.Unstructured {
	var children []unstructured.Unstructured
	for i := range objects {
		if parent, ok := FlowParentName(&objects[i]); ok && parent == flowName {
			children = append(children, objects[i])
		}
	}
	return children
}

// JoinFlowSteps fills Flow steps from children when status.resources is
// absent, and attaches child failures when steps are already present.
//
// A step matches a child by stepName: the child's "resource" label, else its
// object name. A step with no matching child keeps its reported counts.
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
		view.Steps[i].FailedCount = view.Steps[i].FailedTotal()
	}
	return nil
}

func apiGroup(apiVersion string) string {
	group, _, _ := strings.Cut(apiVersion, "/")
	return group
}

// stepName is the Flow step name of a child: its "resource" label, else its
// object name.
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
