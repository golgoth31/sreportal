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

package mcp

import (
	"github.com/prometheus/client_golang/prometheus"

	alertstore "github.com/golgoth31/sreportal/internal/readstore/alertmanager"
	componentstore "github.com/golgoth31/sreportal/internal/readstore/component"
	dnsstore "github.com/golgoth31/sreportal/internal/readstore/dns"
	imagestore "github.com/golgoth31/sreportal/internal/readstore/image"
	incidentstore "github.com/golgoth31/sreportal/internal/readstore/incident"
	maintenancestore "github.com/golgoth31/sreportal/internal/readstore/maintenance"
	netpolstore "github.com/golgoth31/sreportal/internal/readstore/netpol"
	portalstore "github.com/golgoth31/sreportal/internal/readstore/portal"
	releasestore "github.com/golgoth31/sreportal/internal/readstore/release"
	scalerstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
)

// newTestServer builds a server from r and fills unset readers with empty stores.
func newTestServer(r Readers) *Server {
	if r.FQDN == nil {
		r.FQDN = dnsstore.NewFQDNStore()
	}
	if r.Portal == nil {
		r.Portal = portalstore.NewPortalStore()
	}
	if r.Alerts == nil {
		r.Alerts = alertstore.NewAlertmanagerStore()
	}
	if r.Metrics == nil {
		r.Metrics = prometheus.NewRegistry()
	}
	if r.Releases == nil {
		r.Releases = releasestore.NewReleaseStore()
	}
	if r.Flows == nil {
		r.Flows = netpolstore.NewFlowGraphStore()
	}
	if r.Components == nil {
		r.Components = componentstore.NewComponentStore()
	}
	if r.Maintenances == nil {
		r.Maintenances = maintenancestore.NewMaintenanceStore()
	}
	if r.Incidents == nil {
		r.Incidents = incidentstore.NewIncidentStore()
	}
	if r.Images == nil {
		r.Images = imagestore.NewStore()
	}
	if r.Scalers == nil {
		r.Scalers = scalerstore.NewStore()
	}
	s, err := NewServer(r)
	if err != nil {
		panic(err)
	}
	return s
}
