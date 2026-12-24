---
title: Annotations
weight: 4
---

SRE Portal uses annotations on Kubernetes resources to control how discovered endpoints are routed, grouped, and filtered.

## `sreportal.io/portal`

Routes endpoints from a resource to a specific portal. When this annotation is absent, endpoints are routed to the default `main` portal.

If the annotation references a portal that does not exist, the endpoint falls back to the main portal.

```yaml
apiVersion: v1
kind: Service
metadata:
  name: api-server
  annotations:
    external-dns.alpha.kubernetes.io/hostname: "api.example.com"
    sreportal.io/portal: "production"
spec:
  type: LoadBalancer
  ports:
    - port: 443
  selector:
    app: api-server
```

### KubeCloudScaler objects

The same annotation also routes cluster-scoped KubeCloudScaler objects of kinds `K8s`, `Gcp`, and `Flow` to that portal's Scalers page. Without the annotation the object appears on `main`.

- The target portal must exist and have the `cloudScaler` feature enabled. Otherwise the object is not shown. An annotation that names a missing portal logs a warning.
- Objects annotated for a remote portal are not shown: a remote portal's Scalers page mirrors the remote sreportal.
- A Flow child follows its parent Flow. An object is a Flow child when its controller ownerRef is a `kubecloudscaler.cloud` Flow, or else when it has a `flow` label naming the Flow. The child's own `sreportal.io/portal` annotation is ignored. A child whose Flow does not exist appears as its own card until the Flow is created.

## `sreportal.io/groups`

Assigns endpoints from a resource to one or more groups in the web dashboard. This annotation has the highest priority in the group resolution chain.

The value supports **comma-separated group names**, allowing a single FQDN to appear in multiple groups simultaneously.

```yaml
apiVersion: v1
kind: Service
metadata:
  name: nginx
  annotations:
    external-dns.alpha.kubernetes.io/hostname: "nginx.example.com"
    sreportal.io/groups: "Applications"
spec:
  type: LoadBalancer
  ports:
    - port: 80
  selector:
    app: nginx
```

### Multiple Groups

```yaml
apiVersion: v1
kind: Service
metadata:
  name: shared-api
  annotations:
    external-dns.alpha.kubernetes.io/hostname: "shared-api.example.com"
    sreportal.io/groups: "APIs, Shared Services"
spec:
  type: LoadBalancer
  ports:
    - port: 443
  selector:
    app: shared-api
```

This service will appear in both the `APIs` and `Shared Services` groups. Whitespace around group names is trimmed.

## `sreportal.io/ignore`

Excludes a resource's endpoints from DNS discovery entirely. When set to `"true"`, all endpoints from the resource are silently dropped during group conversion and will not appear in the gRPC API or web UI.

This is useful for resources that have external-dns annotations for DNS management but should not be listed in the SRE Portal dashboard.

```yaml
apiVersion: v1
kind: Service
metadata:
  name: internal-api
  annotations:
    external-dns.alpha.kubernetes.io/hostname: "internal.example.com"
    sreportal.io/ignore: "true"
spec:
  type: LoadBalancer
  ports:
    - port: 8080
  selector:
    app: internal-api
```

Only the value `"true"` activates the ignore behavior. Any other value (including `"false"`) is treated as not ignored.

## `sreportal.io/bookmark`

Declares a discovered FQDN as a DNS Links bookmark. When set to `"true"`, the FQDN appears as a card above the FQDN groups on the DNS Links page. The match is exact and case-sensitive: any other value (for example `"True"` or `"yes"`) is ignored and the operator logs a warning. Optional companion annotations refine the card URL and icon.

| Annotation | Required | Default | Description |
|---|---|---|---|
| `sreportal.io/bookmark` | Yes (opt-in) | — | `"true"` shows a bookmark card. |
| `sreportal.io/bookmark-scheme` | No | `https` | `http` or `https` (case-insensitive). |
| `sreportal.io/bookmark-port` | No | scheme default | TCP port `1`–`65535`. A port equal to the scheme default (`443` for `https`, `80` for `http`) is omitted from the URL. |
| `sreportal.io/bookmark-path` | No | `/` | Path starting with `/`, without control characters. |
| `sreportal.io/bookmark-icon` | No | generic globe | [selfh.st](https://selfh.st/icons/) icon slug (for example `grafana`), matching `^[a-z0-9._-]+$` after lowercasing, at most 128 characters. On the dark theme, an SVG that is mostly too dark to read (under 3:1 contrast with the card, dark brand colors included) is replaced by the matching selfh.st `-light` variant when that file exists. |

The card URL is `{scheme}://{fqdn}[:port]{path}`. Invalid optional values fall back to the defaults.

The user's browser loads icons from `cdn.jsdelivr.net`, not the operator. If the browser cannot reach it, the card shows the generic globe. If you enforce a Content-Security-Policy, allow `https://cdn.jsdelivr.net` in `img-src` and `connect-src`, and `data:` in `img-src`; the dark theme needs the last two to inspect icons.

```yaml
apiVersion: v1
kind: Service
metadata:
  name: grafana
  namespace: monitoring
  annotations:
    external-dns.alpha.kubernetes.io/hostname: "grafana.example.com"
    sreportal.io/groups: "Observability"
    sreportal.io/bookmark: "true"
    sreportal.io/bookmark-icon: "grafana"
spec:
  type: ClusterIP
  ports:
    - port: 3000
  selector:
    app: grafana
```

This service appears as a Grafana bookmark pointing at `https://grafana.example.com/`.

### Manual DNSRecord entries

`DNSRecord` resources with `origin: manual` have no source object. Set the equivalent `bookmark` field on each entry:

```yaml
apiVersion: sreportal.io/v1alpha2
kind: DNSRecord
metadata:
  name: bookmarks-manual
spec:
  origin: manual
  portalRef: main
  entries:
    - fqdn: vault.example.com
      groups: [Security]
      bookmark:
        enabled: true
        scheme: https
        port: 8200
        path: /ui
        icon: hashicorp-vault
```

Invalid optional values fall back to their default, and the operator logs a warning naming the FQDN and its source resource. On manual entries, the CRD rejects an invalid `scheme`, `port`, `path` or `icon` at admission. Bookmarks received from remote portals are validated the same way.

TXT records are not bookmarkable. Bookmark cards follow the DNS Links search and group filters. The FQDN remains listed in the table, and the table link uses the same bookmark URL.

## `sreportal.io/component`

Triggers automatic creation of a `Component` CR for the annotated resource. The value is the component **display name** shown on the status page. When this annotation is present on a source resource (Service, Ingress, Gateway route, etc.), the Components Reconciler creates and maintains a Component CR linked to the same portal — see the [Component Flow]({{< relref "flows/component" >}}).

Removing the annotation deletes the auto-managed component.

```yaml
apiVersion: v1
kind: Service
metadata:
  name: api-server
  annotations:
    external-dns.alpha.kubernetes.io/hostname: "api.example.com"
    sreportal.io/portal: "production"
    sreportal.io/component: "API Gateway"
    sreportal.io/component-group: "Infrastructure"
    sreportal.io/component-description: "Main API ingress point"
    sreportal.io/component-link: "https://grafana.internal/d/api-latency"
    sreportal.io/component-status: "operational"
spec:
  type: LoadBalancer
  ports:
    - port: 443
  selector:
    app: api-server
```

### Component Annotations Reference

| Annotation | Required | Description |
|---|---|---|
| `sreportal.io/component` | Yes (opt-in) | Component display name. Presence triggers auto-creation. |
| `sreportal.io/component-group` | No | Logical group (e.g. "Infrastructure", "Applications"). |
| `sreportal.io/component-description` | No | Short description displayed below the component name. |
| `sreportal.io/component-link` | No | External URL (e.g. Grafana dashboard, GCP console). |
| `sreportal.io/component-status` | No | Initial declared status. Defaults to `operational`. Allowed values: `operational`, `degraded`, `partial_outage`, `major_outage`, `unknown`. |

### Lifecycle

- **Creation**: When the annotation first appears on a source resource, a Component CR is created with a `sreportal.io/managed-by: source-controller` label.
- **Update**: On every reconciliation, metadata fields (display name, group, description, link) are synced from the annotation. The `spec.status` field is **never overwritten** — if a user manually sets a component to `degraded`, the annotation sync preserves that change.
- **Deletion**: When the annotation is removed from the resource, the auto-managed Component CR is hard-deleted. Manually created components (without the `managed-by` label) are never touched.

These annotations are only read from the discovered source resource (Service, Ingress, Gateway route, etc.) — they have no effect when placed on a `DNS` or `DNSRecord` CR. To manage a Component for an entry that has no backing Kubernetes resource, create the `Component` CR directly.

### Deduplication

When the same component display name appears on multiple source resources for the same portal, only one Component CR is created (first-seen wins). This prevents duplicate components when, for example, both a Service and an Ingress represent the same logical service.

## How Enrichment Works

The global source collector (`SourceReconciler`, see the [DNS Source Flow]({{< relref "flows/dns-source" >}})) enriches discovered endpoints with annotation values from the original Kubernetes resource:

1. External-dns sources produce endpoints with a resource label (`kind/namespace/name`)
2. The collector reads the original resource's annotations while listing it
3. Any `sreportal.io/*` annotations on the resource are copied to the endpoint labels
4. These labels are then used for portal routing and group assignment

## Group Resolution Priority

When determining which group(s) an endpoint belongs to, the operator checks these rules in order (first match wins):

| Priority | Source | Description |
|----------|--------|-------------|
| 1 | `sreportal.io/groups` annotation | Annotation on the K8s resource (supports comma-separated values) |
| 2 | `labelKey` config | Endpoint label matching the configured `groupMapping.labelKey` |
| 3 | `byNamespace` config | Namespace-to-group mapping from `groupMapping.byNamespace` |
| 4 | `defaultGroup` config | Fallback from `groupMapping.defaultGroup` (default: `"Services"`) |

Only the `sreportal.io/groups` annotation supports multiple groups. The `labelKey` and `byNamespace` config always resolve to a single group.

## Examples

### Service with Both Annotations

```yaml
apiVersion: v1
kind: Service
metadata:
  name: grafana
  namespace: monitoring
  annotations:
    external-dns.alpha.kubernetes.io/hostname: "grafana.example.com"
    sreportal.io/portal: "production"
    sreportal.io/groups: "Observability"
spec:
  type: ClusterIP
  ports:
    - port: 3000
  selector:
    app: grafana
```

This service is discovered with the FQDN `grafana.example.com`, routed to the `production` portal, and placed in the `Observability` group.

### Ingress

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: web-app
  annotations:
    sreportal.io/portal: "production"
    sreportal.io/groups: "Applications"
spec:
  rules:
    - host: app.example.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: web-app
                port:
                  number: 80
```

### Istio Gateway

```yaml
apiVersion: networking.istio.io/v1
kind: Gateway
metadata:
  name: api-gateway
  annotations:
    sreportal.io/portal: "production"
    sreportal.io/groups: "APIs"
spec:
  selector:
    istio: ingressgateway
  servers:
    - port:
        number: 443
        name: https
        protocol: HTTPS
      hosts:
        - "api.example.com"
```
