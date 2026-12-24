---
title: Getting Started
weight: 1
---

This guide walks you through installing SRE Portal and creating your first portal with DNS discovery.

## Prerequisites

- A Kubernetes cluster (v1.28+)
- `kubectl` configured to access the cluster
- (Optional) Go 1.25+ and Docker for building from source

## Install CRDs

Install the Custom Resource Definitions into the cluster:

```bash
make install
```

This applies the generated CRD manifests from `config/crd/bases/`.

## Deploy the Operator

### Using Helm

Add the chart and install it into its own namespace:

```bash
helm install sreportal oci://ghcr.io/golgoth31/charts/sreportal \
  --namespace sreportal-system \
  --create-namespace
```

To customise settings, create a `values.yaml` file and pass it with `-f`:

```bash
helm install sreportal oci://ghcr.io/golgoth31/charts/sreportal \
  --namespace sreportal-system \
  --create-namespace \
  -f values.yaml
```

### Using Kustomize

```bash
kubectl apply -k config/default
```

### Building from Source

Build and push the container image, then deploy:

```bash
make docker-build IMG=<registry>/<image>:<tag>
make docker-push IMG=<registry>/<image>:<tag>
make deploy IMG=<registry>/<image>:<tag>
```

### Verify

```bash
kubectl get pods -n sreportal-system
```

You should see the `sreportal-controller-manager` pod running.

## Quick Start

Once the operator is running, a default Portal named `main` is created automatically. You can start discovering DNS records right away.

### 1. Create a Portal

The operator creates a `main` portal on startup. To add another portal:

```yaml
apiVersion: sreportal.io/v1alpha1
kind: Portal
metadata:
  name: production
  namespace: sreportal-system
spec:
  title: "Production Services"
  subPath: "production"
```

### 2. Create a DNS Resource

A DNS resource links manual DNS entries to a portal:

```yaml
apiVersion: sreportal.io/v1alpha1
kind: DNS
metadata:
  name: dns-sample
  namespace: default
spec:
  portalRef: main
  groups:
    - name: APIs
      description: Backend API services
      entries:
        - fqdn: api.example.com
          description: Main API endpoint
        - fqdn: graphql.example.com
          description: GraphQL API
    - name: Monitoring
      description: Observability tools
      entries:
        - fqdn: grafana.example.com
          description: Grafana dashboards
```

### 3. Annotate Services for Auto-Discovery

The operator discovers DNS records from Kubernetes resources that have the `external-dns.alpha.kubernetes.io/hostname` annotation:

```yaml
apiVersion: v1
kind: Service
metadata:
  name: my-web-app
  namespace: default
  annotations:
    external-dns.alpha.kubernetes.io/hostname: "myapp.example.com"
spec:
  type: ClusterIP
  ports:
    - port: 80
      targetPort: 8080
  selector:
    app: my-web-app
```

By default, discovered endpoints are routed to the `main` portal. Use the `sreportal.io/portal` annotation to route to a different portal (see [Annotations](../annotations)).

### 4. (Optional) Create a Remote Portal

A remote portal fetches DNS data from another SRE Portal instance instead of the local cluster. Set `spec.remote.url` to the base URL of the remote instance:

```yaml
apiVersion: sreportal.io/v1alpha1
kind: Portal
metadata:
  name: remote-cluster
  namespace: sreportal-system
spec:
  title: "Remote Cluster"
  subPath: "remote-cluster"
  remote:
    url: "https://sreportal.other-cluster.example.com"
    portal: "main"   # optional: defaults to the main portal of the remote instance
```

The operator syncs with the remote portal every 5 minutes. Fetched FQDNs appear with source `remote` and sync status is tracked in `status.remoteSync`.

#### TLS Configuration

You can configure TLS settings for remote portal connections via `spec.remote.tls`:

```yaml
# Self-signed certificate (skip verification)
spec:
  remote:
    url: "https://sreportal.dev.example.com"
    tls:
      insecureSkipVerify: true
---
# Custom CA + mTLS client certificate
spec:
  remote:
    url: "https://sreportal.corp.example.com"
    tls:
      caSecretRef:
        name: remote-portal-ca          # Secret with "ca.crt" key
      certSecretRef:
        name: remote-portal-client-cert # Secret with "tls.crt" and "tls.key" keys
```

The referenced Secrets must exist in the same namespace as the Portal resource.

> **Note:** `spec.remote` cannot be set on the `main` portal (`spec.main: true`).

### 5. (Optional) Track Releases

Release CRs let you record deployment events. Each CR stores entries for a single day (named `release-YYYY-MM-DD`). You can add releases via the gRPC `AddRelease` RPC or by creating CRs directly:

```yaml
apiVersion: sreportal.io/v1alpha1
kind: Release
metadata:
  name: release-2026-03-21
  namespace: sreportal-system
spec:
  entries:
    - type: deployment
      version: v2.1.0
      origin: ci/cd
      date: "2026-03-21T14:30:00Z"
      author: alice
      message: "Deploy new payment service"
      link: "https://github.com/example/repo/pull/42"
```

Releases are displayed on the main portal's Releases page in the web UI. The unified `sreportal` MCP server exposes `list_releases` for read-only access.

### 6. Access the Web UI

The web dashboard is served by the operator on port 8090. Forward the port to your local machine:

```bash
kubectl port-forward -n sreportal-system svc/sreportal-web-mcp-service 8090:8090
```

Open [http://localhost:8090](http://localhost:8090) in your browser. The default route redirects to `/main/links`, showing all FQDNs for the main portal.

## Running Locally

For development, you can run the operator against your current kubeconfig:

```bash
make run
```

This starts the controller, gRPC API, and web server locally. See [Development](../development) for more details.

## MCP Server

Enable MCP with `--enable-mcp`. Connect assistants to one server named `sreportal` at `http://localhost:8090/mcp`. Alias paths `/mcp/dns`, `/mcp/alerts`, `/mcp/metrics`, `/mcp/releases`, `/mcp/netpol`, `/mcp/status`, `/mcp/image`, and `/mcp/scalers` serve the same catalog.

The server speaks MCP `2026-07-28` and still accepts legacy `initialize` clients. List tools take `limit` (default 50, max 200) and `cursor`. The catalog includes `image_summary` (`summary` remains as the compatibility name), resources such as `sreportal://portals`, and prompts `portal_overview`, `firing_alerts`, `dns_failures`, `image_upgrades`, and `failing_scalers`. Optional prompt `portal` defaults to `main`.

See [MCP Server](../mcp) for the full tool, resource, and prompt tables.

## Next Steps

- [Architecture](../architecture) -- understand CRD relationships and controller patterns
- [Configuration](../configuration) -- customize sources, grouping rules, and timing
- [Annotations](../annotations) -- route endpoints to portals and assign groups
