// internal/controller/dnsrecords/chain/materialise_entries.go
package chain

import (
	"context"
	"fmt"
	"maps"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/external-dns/endpoint"

	v1alpha2 "github.com/golgoth31/sreportal/api/v1alpha2"
	"github.com/golgoth31/sreportal/internal/adapter"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
	"github.com/golgoth31/sreportal/internal/log"
	"github.com/golgoth31/sreportal/internal/reconciler"
)

// MaterialiseEntriesHandler converts DNSRecord.Spec.Entries into
// status.Endpoints and refreshes status.EndpointsHash. It is the single
// projection step shared by auto and manual records — auto records receive
// their entries from the DNS controller writing spec.entries; manual records
// have entries set by the user.
//
// The handler persists status changes itself via Status().Patch when the
// endpoints hash or observedGeneration moves. Downstream handlers
// (ResolveDNS, ProjectStore) can short-circuit without losing the
// materialisation step.
type MaterialiseEntriesHandler struct {
	client client.Client
}

// NewMaterialiseEntriesHandler returns a new MaterialiseEntriesHandler.
// The client is used to patch DNSRecord status; pass nil only in tests that
// do not exercise persistence (the handler then mutates rc.Resource only).
func NewMaterialiseEntriesHandler(c client.Client) *MaterialiseEntriesHandler {
	return &MaterialiseEntriesHandler{client: c}
}

// Handle materialises spec.entries to status.Endpoints with a fresh
// LastSeen, recomputes EndpointsHash, and stamps LastReconcileTime. It is
// origin-agnostic. When spec.entries is empty, the status is cleared.
func (h *MaterialiseEntriesHandler) Handle(ctx context.Context, rc *reconciler.ReconcileContext[*v1alpha2.DNSRecord, ChainData]) error {
	record := rc.Resource
	base := record.DeepCopy()

	// Preserve the last-known SyncStatus per (DNSName, RecordType): DNS
	// resolution runs asynchronously in the dnsresolve Runnable, not here, so
	// rebuilding endpoints must not blank a status the Runnable already set
	// (otherwise every reconcile would briefly wipe the UI's sync state).
	prevSync := make(map[string]v1alpha2.SyncStatus, len(record.Status.Endpoints))
	for _, ep := range record.Status.Endpoints {
		prevSync[ep.DNSName+"|"+ep.RecordType] = ep.SyncStatus
	}

	now := metav1.Now()
	endpoints := make([]v1alpha2.EndpointStatus, 0, len(record.Spec.Entries))
	var bookmarkWarnings []string

	for _, e := range record.Spec.Entries {
		rt := e.RecordType
		if rt == "" {
			rt = "A"
		}

		var labels map[string]string
		if e.Group != "" {
			labels = map[string]string{"sreportal.io/group": e.Group}
		}
		// Re-inject the multi-group annotation so the read-side group mapping
		// (GroupMappingStrategy.Resolve, priority 1) projects the entry into all
		// its groups in the UI.
		if len(e.Groups) > 0 {
			if labels == nil {
				labels = map[string]string{}
			}
			labels[domaindns.GroupsAnnotationKey] = strings.Join(e.Groups, ",")
		}
		// Re-inject the source resource (kind/namespace/name) into the external-dns
		// "resource" label so the adapter can derive FQDNView.OriginRef. Excluded
		// from the endpoints hash, so it never causes reconcile churn.
		if e.OriginRef != "" {
			if labels == nil {
				labels = map[string]string{}
			}
			labels[endpoint.ResourceLabelKey] = e.OriginRef
		}
		bmLabels, bmWarnings := adapter.BookmarkLabelsFromSpec(e.Bookmark, e.FQDN, rt)
		bookmarkWarnings = append(bookmarkWarnings, bmWarnings...)
		if len(bmLabels) > 0 {
			if labels == nil {
				labels = map[string]string{}
			}
			maps.Copy(labels, bmLabels)
		}

		endpoints = append(endpoints, v1alpha2.EndpointStatus{
			DNSName:    e.FQDN,
			RecordType: rt,
			Targets:    e.Targets,
			Labels:     labels,
			LastSeen:   now,
			SyncStatus: prevSync[e.FQDN+"|"+rt],
		})
	}

	if len(bookmarkWarnings) > 0 {
		log.FromContext(ctx).Info("ignored invalid bookmark values",
			"dnsrecord", record.Name, "namespace", record.Namespace, "warnings", bookmarkWarnings)
	}

	record.Status.Endpoints = endpoints
	record.Status.LastReconcileTime = &now
	if len(endpoints) == 0 {
		record.Status.EndpointsHash = ""
	} else {
		record.Status.EndpointsHash = adapter.EndpointStatusHashV2(endpoints)
	}
	record.Status.ObservedGeneration = record.Generation

	if h.client == nil {
		return nil
	}
	if base.Status.EndpointsHash == record.Status.EndpointsHash &&
		base.Status.ObservedGeneration == record.Status.ObservedGeneration {
		return nil
	}
	if err := h.client.Status().Patch(ctx, record, client.MergeFrom(base)); err != nil {
		return fmt.Errorf("patch DNSRecord status: %w", err)
	}
	return nil
}
