package scaler

import (
	"errors"
	"fmt"
	"slices"

	"github.com/kubecloudscaler/kubecloudscaler/api/common"
	v1alpha3 "github.com/kubecloudscaler/kubecloudscaler/api/v1alpha3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

func convertUpstream(obj *unstructured.Unstructured) (runtime.Object, error) {
	if obj == nil {
		return nil, errors.New("convert scaler: nil object")
	}
	input := obj.DeepCopy()
	stripAuthSecrets(input.Object["spec"])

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
	if obj.GetKind() != KindFlow {
		// The reflection converter omits field paths from type errors. Check this
		// scalar first so fatal compatibility errors identify the invalid field.
		spec, _ := input.Object["spec"].(map[string]any)
		if value, found := spec["dryRun"]; found && value != nil {
			if _, ok := value.(bool); !ok {
				return nil, fmt.Errorf("convert scaler %s: spec.dryRun: expected bool, got %T", obj.GetKind(), value)
			}
		}
	}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(input.Object, out); err != nil {
		return nil, fmt.Errorf("convert scaler %s: %w", obj.GetKind(), err)
	}
	return out, nil
}

// stripAuthSecrets removes every authSecret key from a copied spec subtree.
func stripAuthSecrets(value any) {
	switch typed := value.(type) {
	case map[string]any:
		delete(typed, "authSecret")
		for _, nested := range typed {
			stripAuthSecrets(nested)
		}
	case []any:
		for _, nested := range typed {
			stripAuthSecrets(nested)
		}
	}
}

func mapUpstream(obj runtime.Object, view *domainscaler.View) (*domainscaler.ReadyView, error) {
	switch typed := obj.(type) {
	case *v1alpha3.K8s:
		view.Kind = KindK8s
		return mapK8s(typed, view), nil
	case *v1alpha3.Gcp:
		view.Kind = KindGcp
		return mapGcp(typed, view), nil
	case *v1alpha3.Flow:
		view.Kind = KindFlow
		return mapFlow(typed, view), nil
	default:
		return nil, fmt.Errorf("map scaler: unexpected type %T", obj)
	}
}

func mapK8s(in *v1alpha3.K8s, view *domainscaler.View) *domainscaler.ReadyView {
	view.DryRun = in.Spec.DryRun
	view.Namespaces = cloneNonEmptyStrings(in.Spec.Config.Namespaces)
	view.ExcludeNamespaces = cloneNonEmptyStrings(in.Spec.Config.ExcludeNamespaces)
	view.ResourceTypes = resourceTypeStrings(in.Spec.Resources.Types)
	view.Periods = mapPeriods(in.Spec.Periods)
	return mapScalerStatus(in.Status, view)
}

func cloneNonEmptyStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return slices.Clone(in)
}

func mapGcp(in *v1alpha3.Gcp, view *domainscaler.View) *domainscaler.ReadyView {
	view.DryRun = in.Spec.DryRun
	view.ProjectID = in.Spec.Config.ProjectID
	view.Region = in.Spec.Config.Region
	view.ResourceTypes = resourceTypeStrings(in.Spec.Resources.Types)
	view.Periods = mapPeriods(in.Spec.Periods)
	return mapScalerStatus(in.Status, view)
}

func mapPeriods(in []common.ScalerPeriod) []domainscaler.PeriodWindow {
	if len(in) == 0 {
		return nil
	}
	out := make([]domainscaler.PeriodWindow, len(in))
	for i, period := range in {
		window := domainscaler.PeriodWindow{Name: period.Name, Type: string(period.Type)}
		if recurring := period.Time.Recurring; recurring != nil {
			window.Recurring = true
			window.Days = dayStrings(recurring.Days)
			window.Start = recurring.StartTime
			window.End = recurring.EndTime
			window.Timezone = stringValue(recurring.Timezone)
			window.Once = boolValue(recurring.Once)
			window.GracePeriod = stringValue(recurring.GracePeriod)
			window.Reverse = boolValue(recurring.Reverse)
		} else if fixed := period.Time.Fixed; fixed != nil {
			window.Start = fixed.StartTime
			window.End = fixed.EndTime
			window.Timezone = stringValue(fixed.Timezone)
			window.Once = boolValue(fixed.Once)
			window.GracePeriod = stringValue(fixed.GracePeriod)
			window.Reverse = boolValue(fixed.Reverse)
		}
		out[i] = window
	}
	return out
}

func mapScalerStatus(in common.ScalerStatus, view *domainscaler.View) *domainscaler.ReadyView {
	view.ObservedGeneration = in.ObservedGeneration
	if period := in.CurrentPeriod; period != nil {
		view.PeriodType = period.Type
		view.PeriodName = period.Name
		if period.LastTransitionTime != nil {
			view.LastTransition = period.LastTransitionTime.Time
		}
		if len(period.Successful) > 0 {
			view.Success = make([]domainscaler.ResourceResult, len(period.Successful))
			for i, row := range period.Successful {
				view.Success[i] = domainscaler.ResourceResult{
					Kind: row.Kind, Namespace: row.Namespace, Name: row.Name, Detail: row.Comment,
				}
			}
		}
		if len(period.Failed) > 0 {
			view.Failed = make([]domainscaler.ResourceResult, len(period.Failed))
			for i, row := range period.Failed {
				view.Failed[i] = domainscaler.ResourceResult{
					Kind: row.Kind, Namespace: row.Namespace, Name: row.Name, Detail: row.Reason,
				}
			}
		}
	}
	return mapReadyCondition(in.Conditions)
}

func mapFlow(in *v1alpha3.Flow, view *domainscaler.View) *domainscaler.ReadyView {
	view.Periods = mapPeriods(in.Spec.Periods)
	view.ObservedGeneration = in.Status.ObservedGeneration
	if period := in.Status.CurrentPeriod; period != nil {
		view.PeriodType = period.Type
		view.PeriodName = period.Name
	}
	if in.Status.Resources != nil {
		view.Steps = make([]domainscaler.Step, len(in.Status.Resources))
		for i, resource := range in.Status.Resources {
			view.Steps[i] = domainscaler.Step{
				Name:         resource.Name,
				Kind:         resource.Kind,
				PeriodType:   resource.PeriodType,
				PeriodName:   resource.PeriodName,
				Ready:        string(resource.Ready),
				SuccessCount: resource.SuccessCount,
				FailedCount:  resource.FailedCount,
			}
		}
	}
	return mapReadyCondition(in.Status.Conditions)
}

func mapReadyCondition(in []metav1.Condition) *domainscaler.ReadyView {
	for _, condition := range in {
		if condition.Type != readyConditionType {
			continue
		}
		return &domainscaler.ReadyView{
			Status:  string(condition.Status),
			Reason:  condition.Reason,
			Message: condition.Message,
		}
	}
	return nil
}

func resourceTypeStrings(in []common.ResourceKind) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	for i, resourceType := range in {
		out[i] = string(resourceType)
	}
	return out
}

func dayStrings(in []common.DayOfWeek) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	for i, day := range in {
		out[i] = string(day)
	}
	return out
}

func stringValue(in *string) string {
	if in == nil {
		return ""
	}
	return *in
}

func boolValue(in *bool) bool {
	if in == nil {
		return false
	}
	return *in
}
