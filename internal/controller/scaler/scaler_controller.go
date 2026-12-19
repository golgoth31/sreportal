package scaler

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
	"github.com/golgoth31/sreportal/internal/adapter"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	"github.com/golgoth31/sreportal/internal/log"
)

const (
	scalerGroup    = "kubecloudscaler.cloud"
	scalerVersion  = "v1alpha3"
	scalerGroupVer = scalerGroup + "/" + scalerVersion
	crdK8sResource = "k8s"
	defaultPortal  = "main"
	flowLabel      = "flow"
	resourceLabel  = "resource"
	requeueHorizon = 15 * time.Minute
	controllerName = "scaler"
)

var watchedKinds = []string{KindK8s, KindGcp, KindFlow}

// objectRef identifies a watched scaler.
type objectRef struct {
	Kind, Name string
}

// Reconciler projects kubecloudscaler.cloud/v1alpha3 K8s, Gcp, and Flow
// objects into the scaler read store. It never writes those objects.
type Reconciler struct {
	client.Client
	store           domainscaler.Writer
	portalNamespace string
	now             func() time.Time

	mu          sync.Mutex
	projected   map[objectRef]string
	childParent map[objectRef]string
}

// NewReconciler builds a scaler reconciler that writes to store and resolves
// Portal objects in portalNamespace.
func NewReconciler(c client.Client, store domainscaler.Writer, portalNamespace string) *Reconciler {
	return &Reconciler{
		Client:          c,
		store:           store,
		portalNamespace: portalNamespace,
		now:             time.Now,
		projected:       make(map[objectRef]string),
		childParent:     make(map[objectRef]string),
	}
}

// CRDAvailable reports whether the cluster serves k8s.kubecloudscaler.cloud.
func CRDAvailable(disco discovery.DiscoveryInterface) bool {
	if disco == nil {
		return false
	}
	list, err := disco.ServerResourcesForGroupVersion(scalerGroupVer)
	if err != nil || list == nil {
		return false
	}
	for _, res := range list.APIResources {
		if res.Name == crdK8sResource {
			return true
		}
	}
	return false
}

// +kubebuilder:rbac:groups=kubecloudscaler.cloud,resources=k8s;gcps;flows,verbs=get;list;watch
// +kubebuilder:rbac:groups=sreportal.io,resources=portals,verbs=get

// Reconcile projects one watched object, or removes its store entry on delete.
// Tests call this with a cluster-scoped name; SetupWithManager uses a
// kind-specific reconciler so two kinds may share a name.
func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	obj, err := r.getWatched(ctx, req.Name)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, r.handleDelete(ctx, "", req.Name)
		}
		return ctrl.Result{}, err
	}
	return r.projectObject(ctx, obj)
}

func (r *Reconciler) reconcileKind(ctx context.Context, kind, name string) (ctrl.Result, error) {
	obj := newUnstructured(kind)
	if err := r.Get(ctx, client.ObjectKey{Name: name}, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, r.handleDelete(ctx, kind, name)
		}
		return ctrl.Result{}, fmt.Errorf("get %s %s: %w", kind, name, err)
	}
	return r.projectObject(ctx, obj)
}

// SetupWithManager registers one watch per v1alpha3 kind.
func (r *Reconciler) SetupWithManager(mgr ctrl.Manager) error {
	for _, kind := range watchedKinds {
		kr := &kindReconciler{parent: r, kind: kind}
		if err := ctrl.NewControllerManagedBy(mgr).
			Named(controllerName + "-" + strings.ToLower(kind)).
			For(newUnstructured(kind)).
			Complete(kr); err != nil {
			return err
		}
	}
	return nil
}

// kindReconciler binds Reconcile to one watched kind.
type kindReconciler struct {
	parent *Reconciler
	kind   string
}

func (k *kindReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	return k.parent.reconcileKind(ctx, k.kind, req.Name)
}

func (r *Reconciler) projectObject(ctx context.Context, obj *unstructured.Unstructured) (ctrl.Result, error) {
	if parent, ok := flowParentName(obj); ok {
		r.rememberChild(obj.GetKind(), obj.GetName(), parent)
		return r.projectFlowNamed(ctx, parent)
	}
	return r.projectStandalone(ctx, obj)
}

func (r *Reconciler) projectStandalone(ctx context.Context, obj *unstructured.Unstructured) (ctrl.Result, error) {
	view, err := Decode(obj, r.now())
	if err != nil {
		return ctrl.Result{}, err
	}
	view.Portal = portalOf(obj)
	if view.Kind == KindFlow {
		if err := r.fillFlowSteps(ctx, obj, &view); err != nil {
			return ctrl.Result{}, err
		}
	}
	return r.writeView(ctx, view)
}

func (r *Reconciler) projectFlowNamed(ctx context.Context, name string) (ctrl.Result, error) {
	flow := newUnstructured(KindFlow)
	if err := r.Get(ctx, client.ObjectKey{Name: name}, flow); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, fmt.Errorf("get Flow %s: %w", name, err)
	}
	return r.projectStandalone(ctx, flow)
}

func (r *Reconciler) writeView(ctx context.Context, view domainscaler.View) (ctrl.Result, error) {
	enabled, err := r.cloudScalerEnabled(ctx, view.Portal)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !enabled {
		return ctrl.Result{}, nil
	}
	if prev, ok := r.lookupProjected(view.Kind, view.Name); ok && prev != view.Portal {
		if err := r.store.Delete(ctx, prev, view.Kind, view.Name); err != nil {
			return ctrl.Result{}, err
		}
	}
	if err := r.store.Upsert(ctx, view); err != nil {
		return ctrl.Result{}, err
	}
	r.rememberProjected(view.Kind, view.Name, view.Portal)
	return ctrl.Result{RequeueAfter: requeueAfter(view.NextTransition, r.now())}, nil
}

func (r *Reconciler) cloudScalerEnabled(ctx context.Context, portalName string) (bool, error) {
	var portal sreportalv1alpha1.Portal
	err := r.Get(ctx, client.ObjectKey{Namespace: r.portalNamespace, Name: portalName}, &portal)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("get portal %s/%s: %w", r.portalNamespace, portalName, err)
	}
	return portal.Spec.Features.IsCloudScalerEnabled(), nil
}

func (r *Reconciler) fillFlowSteps(ctx context.Context, flow *unstructured.Unstructured, view *domainscaler.View) error {
	children, err := r.listFlowChildren(ctx, flow.GetName())
	if err != nil {
		return err
	}
	for i := range children {
		r.rememberChild(children[i].GetKind(), children[i].GetName(), flow.GetName())
	}
	if view.Steps != nil {
		return r.attachChildFailures(children, view)
	}
	steps := make([]domainscaler.Step, 0, len(children))
	now := r.now()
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

func (r *Reconciler) attachChildFailures(children []unstructured.Unstructured, view *domainscaler.View) error {
	now := r.now()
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
	}
	return nil
}

func (r *Reconciler) listFlowChildren(ctx context.Context, flowName string) ([]unstructured.Unstructured, error) {
	var owned, labeled []unstructured.Unstructured
	for _, kind := range []string{KindK8s, KindGcp} {
		items, err := r.listKind(ctx, kind)
		if err != nil {
			return nil, err
		}
		for i := range items {
			obj := items[i]
			if parent, ok := flowParentName(&obj); ok && parent == flowName {
				owned = append(owned, obj)
				continue
			}
			if obj.GetLabels()[flowLabel] == flowName {
				labeled = append(labeled, obj)
			}
		}
	}
	if len(owned) > 0 {
		return owned, nil
	}
	return labeled, nil
}

func (r *Reconciler) listKind(ctx context.Context, kind string) ([]unstructured.Unstructured, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{
		Group: scalerGroup, Version: scalerVersion, Kind: kind + "List",
	})
	if err := r.List(ctx, list); err != nil {
		return nil, fmt.Errorf("list %s: %w", kind, err)
	}
	return list.Items, nil
}

func (r *Reconciler) getWatched(ctx context.Context, name string) (*unstructured.Unstructured, error) {
	var notFound error
	for _, kind := range watchedKinds {
		obj := newUnstructured(kind)
		err := r.Get(ctx, client.ObjectKey{Name: name}, obj)
		if err == nil {
			return obj, nil
		}
		if !apierrors.IsNotFound(err) {
			return nil, fmt.Errorf("get %s %s: %w", kind, name, err)
		}
		notFound = err
	}
	if notFound == nil {
		notFound = apierrors.NewNotFound(schema.GroupResource{Group: scalerGroup, Resource: "scalers"}, name)
	}
	return nil, notFound
}

func (r *Reconciler) handleDelete(ctx context.Context, kind, name string) error {
	logger := log.FromContext(ctx)
	kinds := watchedKinds
	if kind != "" {
		kinds = []string{kind}
	}
	for _, k := range kinds {
		if k == KindK8s || k == KindGcp {
			if parent, ok := r.lookupChildParent(k, name); ok {
				r.forgetChild(k, name)
				if _, err := r.projectFlowNamed(ctx, parent); err != nil {
					return err
				}
			}
		}
		portal, ok := r.lookupProjected(k, name)
		if !ok {
			continue
		}
		logger.V(1).Info("scaler deleted, removing from store", "kind", k, "name", name, "portal", portal)
		if err := r.store.Delete(ctx, portal, k, name); err != nil {
			return err
		}
		r.forgetProjected(k, name)
	}
	return nil
}

func (r *Reconciler) rememberProjected(kind, name, portal string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.projected[objectRef{Kind: kind, Name: name}] = portal
}

func (r *Reconciler) lookupProjected(kind, name string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	portal, ok := r.projected[objectRef{Kind: kind, Name: name}]
	return portal, ok
}

func (r *Reconciler) forgetProjected(kind, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.projected, objectRef{Kind: kind, Name: name})
}

func (r *Reconciler) rememberChild(kind, name, parent string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.childParent[objectRef{Kind: kind, Name: name}] = parent
}

func (r *Reconciler) lookupChildParent(kind, name string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	parent, ok := r.childParent[objectRef{Kind: kind, Name: name}]
	return parent, ok
}

func (r *Reconciler) forgetChild(kind, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.childParent, objectRef{Kind: kind, Name: name})
}

func newUnstructured(kind string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(schema.GroupVersionKind{
		Group: scalerGroup, Version: scalerVersion, Kind: kind,
	})
	return obj
}

func portalOf(obj *unstructured.Unstructured) string {
	if v := obj.GetAnnotations()[adapter.PortalAnnotationKey]; v != "" {
		return v
	}
	return defaultPortal
}

func flowParentName(obj *unstructured.Unstructured) (string, bool) {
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

func requeueAfter(next, now time.Time) time.Duration {
	if next.IsZero() {
		return requeueHorizon
	}
	until := next.Sub(now)
	if until <= 0 {
		return time.Second
	}
	if until < requeueHorizon {
		return until
	}
	return requeueHorizon
}
