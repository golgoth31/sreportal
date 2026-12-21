/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package externaldns_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/yaml"
)

const (
	verbGet   = "get"
	verbList  = "list"
	verbWatch = "watch"

	groupGatewayAPI = "gateway.networking.k8s.io"
)

var readVerbs = []string{verbGet, verbList, verbWatch}

// sourceRBAC is every Kubernetes resource a DNS discovery source reads.
// Gateway API route sources additionally list Namespaces to resolve parents.
var sourceRBAC = []struct {
	group    string
	resource string
	verbs    []string
}{
	{group: "", resource: "services", verbs: readVerbs},
	{group: "", resource: "pods", verbs: readVerbs},
	{group: "", resource: "nodes", verbs: readVerbs},
	{group: "", resource: "namespaces", verbs: readVerbs},
	{group: "discovery.k8s.io", resource: "endpointslices", verbs: readVerbs},
	{group: "networking.k8s.io", resource: "ingresses", verbs: readVerbs},
	{group: "networking.istio.io", resource: "gateways", verbs: readVerbs},
	{group: "networking.istio.io", resource: "virtualservices", verbs: readVerbs},
	{group: groupGatewayAPI, resource: "gateways", verbs: readVerbs},
	{group: groupGatewayAPI, resource: "httproutes", verbs: readVerbs},
	{group: groupGatewayAPI, resource: "grpcroutes", verbs: readVerbs},
	{group: groupGatewayAPI, resource: "tcproutes", verbs: readVerbs},
	{group: groupGatewayAPI, resource: "tlsroutes", verbs: readVerbs},
	{group: groupGatewayAPI, resource: "udproutes", verbs: readVerbs},
	{group: "externaldns.k8s.io", resource: "dnsendpoints", verbs: readVerbs},
	{group: "externaldns.k8s.io", resource: "dnsendpoints/status", verbs: []string{verbGet, "update", "patch"}},
	{group: "domain.scaleway.upbound.io", resource: "records", verbs: readVerbs},
}

func TestManagerClusterRole_DNSSources_GrantRequiredReads(t *testing.T) {
	role := loadClusterRole(t, filepath.Join(repoRoot(t), "config", "rbac", "role.yaml"), false)
	assertSourceRBAC(t, "manager ClusterRole", role.Rules)
}

func TestHelmManagerRBAC_DNSSources_GrantRequiredReads(t *testing.T) {
	role := loadClusterRole(t, filepath.Join(repoRoot(t), "helm", "templates", "manager-rbac.yaml"), true)
	assertSourceRBAC(t, "helm manager ClusterRole", role.Rules)
}

func loadClusterRole(t *testing.T, path string, helm bool) rbacv1.ClusterRole {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if helm {
		// Helm templates are not valid YAML until rendered; the RBAC rules
		// themselves are static, so drop template lines and keep the first document.
		raw = stripHelmTemplates(raw)
	}
	var role rbacv1.ClusterRole
	if err := yaml.Unmarshal(raw, &role); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return role
}

func assertSourceRBAC(t *testing.T, label string, rules []rbacv1.PolicyRule) {
	t.Helper()
	for _, need := range sourceRBAC {
		if !clusterRoleAllows(rules, need.group, need.resource, need.verbs...) {
			t.Errorf("%s must grant %v on %s/%s", label, need.verbs, need.group, need.resource)
		}
	}
}

func stripHelmTemplates(raw []byte) []byte {
	var b strings.Builder
	for line := range strings.SplitSeq(string(raw), "\n") {
		if strings.Contains(line, "{{") {
			continue
		}
		if strings.TrimSpace(line) == "---" {
			break
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func clusterRoleAllows(rules []rbacv1.PolicyRule, apiGroup, resource string, verbs ...string) bool {
	for _, rule := range rules {
		if !contains(rule.APIGroups, apiGroup) || !contains(rule.Resources, resource) {
			continue
		}
		ok := true
		for _, verb := range verbs {
			if !contains(rule.Verbs, verb) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want || item == "*" {
			return true
		}
	}
	return false
}
