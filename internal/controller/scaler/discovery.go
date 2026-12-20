package scaler

import (
	"context"
	"fmt"
	"slices"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/discovery"

	"github.com/golgoth31/sreportal/internal/log"
)

// resourceKinds maps the plural resource names of kubecloudscaler.cloud to
// the kinds the portal watches.
var resourceKinds = map[string]string{
	"k8s":   KindK8s,
	"gcps":  KindGcp,
	"flows": KindFlow,
}

// ServedKinds returns the watched kinds (K8s, Gcp, Flow, in that order) that
// the cluster serves under kubecloudscaler.cloud/v1alpha3. Each kind is
// checked on its own: a cluster may install only some CRDs. A group/version
// that is not served returns no kinds and no error; any other discovery
// error is returned.
//
// It assumes the CRDs keep the upstream plural names k8s, gcps and flows.
func ServedKinds(disco discovery.DiscoveryInterface) ([]string, error) {
	if disco == nil {
		return nil, nil
	}
	list, err := disco.ServerResourcesForGroupVersion(scalerGroupVer)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("discover %s: %w", scalerGroupVer, err)
	}
	if list == nil {
		return nil, nil
	}
	var kinds []string
	for _, res := range list.APIResources {
		if kind, ok := resourceKinds[res.Name]; ok && !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	slices.SortFunc(kinds, func(a, b string) int {
		return slices.Index(watchedKinds, a) - slices.Index(watchedKinds, b)
	})
	return kinds, nil
}

// CRDWatcher is a manager Runnable that polls discovery and sets up a
// controller for each kubecloudscaler kind as soon as the cluster serves it,
// so installing kubecloudscaler after sreportal needs no restart. It returns
// once every watched kind has a controller.
type CRDWatcher struct {
	// Discovery is polled for the served kinds.
	Discovery discovery.DiscoveryInterface
	// Setup registers controllers for kinds. It must be idempotent per kind.
	// The watcher calls it with one kind at a time and retries a kind whose
	// setup failed at the next tick; a failure never stops the manager.
	Setup func(kinds []string) error
	// Interval is the polling period. Zero means one minute.
	Interval time.Duration
	// OnKindsAdded, when set, is called after a tick that set up at least
	// one kind, so the scaler lists built while the CRDs were missing get
	// refilled.
	OnKindsAdded func(ctx context.Context, kinds []string)
}

// Start implements manager.Runnable.
func (w *CRDWatcher) Start(ctx context.Context) error {
	logger := log.FromContext(ctx).WithName("scaler-crd-watcher")
	interval := w.Interval
	if interval <= 0 {
		interval = time.Minute
	}
	var setUp []string
	loggedMissing := false
	for {
		kinds, err := ServedKinds(w.Discovery)
		switch {
		case err != nil:
			logger.Warn("kubecloudscaler discovery failed, retrying", "error", err.Error(), "retryIn", interval.String())
		case len(kinds) == 0:
			if !loggedMissing {
				logger.Info("kubecloudscaler CRDs are not served; scaler controllers wait for them", "groupVersion", scalerGroupVer)
				loggedMissing = true
			}
		default:
			// Each kind is set up on its own, so one failure neither stops
			// the others nor the manager: a failed kind is retried at the
			// next tick.
			var added []string
			for _, k := range kinds {
				if slices.Contains(setUp, k) {
					continue
				}
				if err := w.Setup([]string{k}); err != nil {
					logger.Warn("failed to set up scaler controller, retrying", "kind", k, "error", err.Error(), "retryIn", interval.String())
					continue
				}
				setUp = append(setUp, k)
				added = append(added, k)
			}
			if len(added) > 0 {
				logger.Info("scaler controllers set up", "kinds", added)
				if w.OnKindsAdded != nil {
					w.OnKindsAdded(ctx, added)
				}
			}
			if len(setUp) == len(watchedKinds) {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval):
		}
	}
}
