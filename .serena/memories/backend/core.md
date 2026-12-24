# Backend core

## CRDs
- Hub DNS: `api/v1alpha2` DNS + DNSRecord
- `api/v1alpha1`: Portal, Alertmanager, Component, Incident, Maintenance, Release, FlowObserver, NetworkFlowDiscovery, FlowNodeSet, FlowEdgeSet, ImageInventory, ImageRegistry; DNS/DNSRecord conversion leftovers

## Runtime wiring (`cmd/main.go`)
- ReadStores created once; controllers get writers, gRPC/MCP get readers
- Field indexers on `spec.portalRef` for portal-scoped CRs
- Pod cache transform `stripPodForCache` keeps ImageInventory fields only
- Main portal auto-created in `--portal-namespace` (overridden by `POD_NAMESPACE`)
- Webhooks require `SREPORTAL_CONTROLLER_SA` unless `ENABLE_WEBHOOKS=false`
- Auth optional: API key via `HEADER_API_KEY`, JWT from operator config; disabled auth leaves write endpoints open
- MCP streamable-http mounts: `/mcp`, `/mcp/dns`, `/mcp/alerts`, `/mcp/metrics`, `/mcp/releases`, `/mcp/netpol`, `/mcp/status`, `/mcp/image`, `/mcp/scalers` (one server; the subpaths are aliases)

## DNS contract
- `DNSRecord.spec.entries` is canonical for `origin=auto` and `origin=manual`
- Auto entries written by DNS controller; v1alpha2 webhook restricts auto updates to operator SA
- DNSRecord status written only by DNSRecord controller; `GenerationChangedPredicate` avoids status feedback loops
- Resolve drift requeue `DNSRecordResolveInterval` (1h)

## Sources
- Native external-dns Provider for ingress, service, Istio gateway/VS, Gateway API, DNSEndpoint
- Hand-rolled resolver remains for Crossplane Scaleway records (`internal/source/crossplanescalewayrecord`)

## Related
- Feature-flag wiring and cleanup: `mem:conventions`
- Commands: `mem:suggested_commands`
