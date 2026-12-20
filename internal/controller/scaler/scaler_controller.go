package scaler

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	"github.com/golgoth31/sreportal/internal/log"
)

// API group and version of the watched kubecloudscaler objects.
const (
	APIGroup   = "kubecloudscaler.cloud"
	APIVersion = "v1alpha3"
)

const (
	scalerGroupVer = APIGroup + "/" + APIVersion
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
//
// Cards are written only to local Portal buckets (Spec.Remote == nil); the
// buckets of remote portals belong to the Portal chain and are never touched.
type Reconciler struct {
	client.Client
	// reader serves the unstructured scaler reads. It is the client until
	// SetupWithManager switches it to the manager cache, whose informers the
	// watches already maintain.
	reader          client.Reader
	store           domainscaler.Writer
	portalNamespace string
	now             func() time.Time

	mu sync.Mutex
	// childParent maps each Flow child (K8s or Gcp) seen while projecting to
	// its parent Flow name, so deleting or detaching the child re-projects
	// the Flow, and deleting the Flow re-projects its children.
	childParent map[objectRef]string
	// setUp holds the kinds that already have a controller.
	setUp map[string]bool
}

// NewReconciler builds a scaler reconciler that writes to store and resolves
// Portal objects in portalNamespace.
func NewReconciler(c client.Client, store domainscaler.Writer, portalNamespace string) *Reconciler {
	return &Reconciler{
		Client:          c,
		reader:          c,
		store:           store,
		portalNamespace: portalNamespace,
		now:             time.Now,
		childParent:     make(map[objectRef]string),
		setUp:           make(map[string]bool),
	}
}

// +kubebuilder:rbac:groups=kubecloudscaler.cloud,resources=k8s;gcps;flows,verbs=get;list;watch
// +kubebuilder:rbac:groups=sreportal.io,resources=portals,verbs=get;list;watch

// Reconcile is the kind-agnostic entry point: it projects the first watched
// kind (K8s, Gcp, then Flow) found with req.Name, or, when no kind has that
// name, deletes the name for every kind. SetupWithManager uses a
// kind-specific reconciler instead, so two kinds may share a name.
func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	obj, err := r.getWatched(ctx, req.Name)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return r.handleDelete(ctx, "", req.Name)
		}
		return ctrl.Result{}, err
	}
	return r.projectObject(ctx, obj)
}

func (r *Reconciler) reconcileKind(ctx context.Context, kind, name string) (ctrl.Result, error) {
	obj := newUnstructured(kind)
	if err := r.reader.Get(ctx, client.ObjectKey{Name: name}, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return r.handleDelete(ctx, kind, name)
		}
		return ctrl.Result{}, fmt.Errorf("get %s %s: %w", kind, name, err)
	}
	return r.projectObject(ctx, obj)
}

// SetupWithManager registers one watch per kind in kinds that has none yet,
// and switches scaler reads to the manager cache. It is safe to call again
// with more kinds, also after the manager started.
func (r *Reconciler) SetupWithManager(mgr ctrl.Manager, kinds []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.setUp) == 0 {
		// Only on the first call: no controller of this reconciler runs yet,
		// so no reconcile reads the field concurrently.
		r.reader = mgr.GetCache()
	}
	for _, kind := range kinds {
		if r.setUp[kind] || !slices.Contains(watchedKinds, kind) {
			continue
		}
		kr := &kindReconciler{parent: r, kind: kind}
		if err := ctrl.NewControllerManagedBy(mgr).
			Named(controllerName + "-" + strings.ToLower(kind)).
			For(newUnstructured(kind)).
			Complete(kr); err != nil {
			return err
		}
		r.setUp[kind] = true
	}
	return nil
}

// SetUpKinds returns the kinds that have a controller.
func (r *Reconciler) SetUpKinds() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, kind := range watchedKinds {
		if r.setUp[kind] {
			out = append(out, kind)
		}
	}
	return out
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
	ref := objectRef{Kind: obj.GetKind(), Name: obj.GetName()}
	// oldRes is the requeue of the old Flow, re-projected without obj: its
	// schedule needs re-evaluating as much as obj's.
	var oldRes ctrl.Result
	if parent, ok := FlowParentName(obj); ok {
		if old, had := r.lookupChildParent(ref); had && old != parent {
			res, err := r.projectFlowNamed(ctx, old, nil)
			if err != nil {
				return ctrl.Result{}, err
			}
			oldRes = res
		}
		r.rememberChild(ref, parent)
		res, err := r.projectFlowNamed(ctx, parent, obj)
		return minResult(oldRes, res), err
	}
	if old, had := r.lookupChildParent(ref); had {
		// The object is no longer a Flow child: drop it from the old Flow.
		r.forgetChild(ref)
		res, err := r.projectFlowNamed(ctx, old, nil)
		if err != nil {
			return ctrl.Result{}, err
		}
		oldRes = res
	}
	res, err := r.projectStandalone(ctx, obj)
	return minResult(oldRes, res), err
}

func (r *Reconciler) projectStandalone(ctx context.Context, obj *unstructured.Unstructured) (ctrl.Result, error) {
	view, err := Decode(obj, r.now())
	if err != nil {
		return r.dropUnreadable(ctx, obj, nil, fmt.Errorf("decode: %w", err))
	}
	view.Portal = PortalOf(obj)
	if view.Kind == KindFlow {
		children, err := r.listFlowChildren(ctx, obj.GetName())
		if err != nil {
			return ctrl.Result{}, err
		}
		refs := r.rememberChildren(obj.GetName(), children)
		if err := JoinFlowSteps(children, &view, r.now()); err != nil {
			return r.dropUnreadable(ctx, obj, refs, fmt.Errorf("join Flow steps: %w", err))
		}
		if err := r.clearChildCards(ctx, refs); err != nil {
			return ctrl.Result{}, err
		}
	}
	return r.writeView(ctx, view)
}

// dropUnreadable removes the card of obj, and the standalone cards of its
// Flow children, when obj cannot be decoded or its Flow steps cannot be
// joined. That is permanent until the object changes, whose event projects
// it again: no retry is asked. The Portal refill leaves such an object out
// the same way.
func (r *Reconciler) dropUnreadable(ctx context.Context, obj *unstructured.Unstructured, children []objectRef, cause error) (ctrl.Result, error) {
	log.FromContext(ctx).Warn("kubecloudscaler object cannot be read; its card is removed until it changes",
		"kind", obj.GetKind(), "name", obj.GetName(), "error", cause.Error())
	if err := r.clearChildCards(ctx, append(children, objectRef{Kind: obj.GetKind(), Name: obj.GetName()})); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

// projectFlowNamed re-projects the Flow name. When the Flow does not exist
// and child is set, child is projected as a standalone card instead, so it
// does not vanish while its parent is missing.
func (r *Reconciler) projectFlowNamed(ctx context.Context, name string, child *unstructured.Unstructured) (ctrl.Result, error) {
	flow := newUnstructured(KindFlow)
	if err := r.reader.Get(ctx, client.ObjectKey{Name: name}, flow); err != nil {
		if !apierrors.IsNotFound(err) && !meta.IsNoMatchError(err) {
			return ctrl.Result{}, fmt.Errorf("get Flow %s: %w", name, err)
		}
		if child == nil {
			return ctrl.Result{}, nil
		}
		log.FromContext(ctx).V(1).Info("parent Flow not found, projecting child as a standalone card",
			"flow", name, "kind", child.GetKind(), "name", child.GetName())
		return r.projectStandalone(ctx, child)
	}
	return r.projectStandalone(ctx, flow)
}

// clearChildCards removes the cards of refs from the local portals: the
// standalone cards of Flow children, projected while their Flow was
// missing, or the card of an unreadable object.
func (r *Reconciler) clearChildCards(ctx context.Context, children []objectRef) error {
	if len(children) == 0 {
		return nil
	}
	local, _, err := r.localPortals(ctx)
	if err != nil {
		return err
	}
	for _, c := range children {
		if err := r.store.DeleteKindName(ctx, c.Kind, c.Name, local); err != nil {
			return fmt.Errorf("clear Flow child %s/%s: %w", c.Kind, c.Name, err)
		}
	}
	return nil
}

func (r *Reconciler) writeView(ctx context.Context, view domainscaler.View) (ctrl.Result, error) {
	local, portals, err := r.localPortals(ctx)
	if err != nil {
		return ctrl.Result{}, err
	}
	if enabled, reason := cloudScalerEnabled(portals, view.Portal); !enabled {
		logger := log.FromContext(ctx)
		if _, exists := portals[view.Portal]; !exists {
			logger.Warn("scaler annotated for a portal that does not exist; check the sreportal.io/portal annotation",
				"kind", view.Kind, "name", view.Name, "portal", view.Portal, "namespace", r.portalNamespace)
		} else {
			logger.V(1).Info("scaler not projected", "kind", view.Kind, "name", view.Name,
				"portal", view.Portal, "reason", reason)
		}
		if err := r.store.DeleteKindName(ctx, view.Kind, view.Name, local); err != nil {
			return ctrl.Result{}, fmt.Errorf("clear scaler %s/%s: %w", view.Kind, view.Name, err)
		}
		return ctrl.Result{}, nil
	}
	if err := r.store.Move(ctx, view, local); err != nil {
		return ctrl.Result{}, fmt.Errorf("store scaler %s/%s: %w", view.Kind, view.Name, err)
	}
	return ctrl.Result{RequeueAfter: requeueAfter(view.NextTransition, r.now())}, nil
}

// localPortals lists the Portal objects of the portal namespace. It returns
// the names of the local ones (Spec.Remote == nil) and every portal by name.
func (r *Reconciler) localPortals(ctx context.Context) ([]string, map[string]*sreportalv1alpha1.Portal, error) {
	var list sreportalv1alpha1.PortalList
	if err := r.List(ctx, &list, client.InNamespace(r.portalNamespace)); err != nil {
		return nil, nil, fmt.Errorf("list portals in %s: %w", r.portalNamespace, err)
	}
	local := make([]string, 0, len(list.Items))
	byName := make(map[string]*sreportalv1alpha1.Portal, len(list.Items))
	for i := range list.Items {
		p := &list.Items[i]
		byName[p.Name] = p
		if p.Spec.Remote == nil {
			local = append(local, p.Name)
		}
	}
	return local, byName, nil
}

// cloudScalerEnabled reports whether a card annotated for name is projected.
// It is not when the portal does not exist (its creation triggers a Portal
// reconcile that refills the bucket), is remote (its bucket mirrors the
// remote portal), or has the cloudScaler feature disabled. reason says why.
func cloudScalerEnabled(portals map[string]*sreportalv1alpha1.Portal, name string) (bool, string) {
	portal, ok := portals[name]
	switch {
	case !ok:
		return false, "portal not found"
	case portal.Spec.Remote != nil:
		return false, "portal is remote"
	case !portal.Spec.Features.IsCloudScalerEnabled():
		return false, "cloudScaler feature disabled"
	default:
		return true, ""
	}
}

// rememberChildren records children as the children of flow and returns
// their refs.
func (r *Reconciler) rememberChildren(flow string, children []unstructured.Unstructured) []objectRef {
	refs := make([]objectRef, 0, len(children))
	for i := range children {
		ref := objectRef{Kind: children[i].GetKind(), Name: children[i].GetName()}
		r.rememberChild(ref, flow)
		refs = append(refs, ref)
	}
	return refs
}

func (r *Reconciler) listFlowChildren(ctx context.Context, flowName string) ([]unstructured.Unstructured, error) {
	var objects []unstructured.Unstructured
	for _, kind := range []string{KindK8s, KindGcp} {
		items, err := r.listKind(ctx, kind)
		if err != nil {
			return nil, err
		}
		objects = append(objects, items...)
	}
	return FlowChildren(objects, flowName), nil
}

// listKind lists kind. A kind the cluster does not serve lists as empty.
func (r *Reconciler) listKind(ctx context.Context, kind string) ([]unstructured.Unstructured, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{
		Group: APIGroup, Version: APIVersion, Kind: kind + "List",
	})
	if err := r.reader.List(ctx, list); err != nil {
		if meta.IsNoMatchError(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("list %s: %w", kind, err)
	}
	return list.Items, nil
}

// getWatched returns the first watched kind (K8s, Gcp, then Flow) that has
// an object called name.
func (r *Reconciler) getWatched(ctx context.Context, name string) (*unstructured.Unstructured, error) {
	var notFound error
	for _, kind := range watchedKinds {
		obj := newUnstructured(kind)
		err := r.reader.Get(ctx, client.ObjectKey{Name: name}, obj)
		if err == nil {
			return obj, nil
		}
		if !apierrors.IsNotFound(err) && !meta.IsNoMatchError(err) {
			return nil, fmt.Errorf("get %s %s: %w", kind, name, err)
		}
		notFound = err
	}
	if notFound == nil || !apierrors.IsNotFound(notFound) {
		notFound = apierrors.NewNotFound(schema.GroupResource{Group: APIGroup, Resource: "scalers"}, name)
	}
	return nil, notFound
}

// handleDelete removes kind/name (every kind when kind is empty) from the
// local portal buckets. The card is removed first; then, for a Flow child,
// its parent Flow is re-projected without the child, and, for a Flow, its
// remembered children are re-projected (as standalone cards when they still
// exist). It returns the earliest requeue of the re-projected cards, so
// their schedule state is re-evaluated in time.
func (r *Reconciler) handleDelete(ctx context.Context, kind, name string) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	kinds := watchedKinds
	if kind != "" {
		kinds = []string{kind}
	}
	local, _, err := r.localPortals(ctx)
	if err != nil {
		return ctrl.Result{}, err
	}
	var out ctrl.Result
	for _, k := range kinds {
		logger.V(1).Info("scaler deleted, removing from store", "kind", k, "name", name)
		if err := r.store.DeleteKindName(ctx, k, name, local); err != nil {
			return ctrl.Result{}, fmt.Errorf("delete scaler %s/%s from store: %w", k, name, err)
		}
		ref := objectRef{Kind: k, Name: name}
		if parent, ok := r.lookupChildParent(ref); ok {
			r.forgetChild(ref)
			res, err := r.projectFlowNamed(ctx, parent, nil)
			if err != nil {
				return ctrl.Result{}, err
			}
			out = minResult(out, res)
		}
		if k == KindFlow {
			for _, child := range r.takeChildrenOf(name) {
				res, err := r.reconcileKind(ctx, child.Kind, child.Name)
				if err != nil {
					return ctrl.Result{}, err
				}
				out = minResult(out, res)
			}
		}
	}
	return out, nil
}

// minResult merges two results: it keeps the earliest non-zero RequeueAfter.
func minResult(a, b ctrl.Result) ctrl.Result {
	switch {
	case a.RequeueAfter <= 0:
		return b
	case b.RequeueAfter <= 0 || a.RequeueAfter < b.RequeueAfter:
		return a
	default:
		return b
	}
}

func (r *Reconciler) rememberChild(ref objectRef, parent string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.childParent[ref] = parent
}

func (r *Reconciler) lookupChildParent(ref objectRef) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	parent, ok := r.childParent[ref]
	return parent, ok
}

func (r *Reconciler) forgetChild(ref objectRef) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.childParent, ref)
}

// takeChildrenOf forgets and returns the remembered children of flow.
func (r *Reconciler) takeChildrenOf(flow string) []objectRef {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []objectRef
	for ref, parent := range r.childParent {
		if parent == flow {
			out = append(out, ref)
			delete(r.childParent, ref)
		}
	}
	slices.SortFunc(out, func(a, b objectRef) int {
		if c := strings.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

func newUnstructured(kind string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(schema.GroupVersionKind{
		Group: APIGroup, Version: APIVersion, Kind: kind,
	})
	return obj
}

// requeueAfter returns when to re-evaluate a card: at its next schedule
// transition, at most requeueHorizon away (also when it has none), and one
// second ahead when the transition is already due.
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
