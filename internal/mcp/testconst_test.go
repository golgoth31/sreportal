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

const (
	fqdnAPI    = "api.example.com"
	fqdnWeb    = "web"
	ip192dot1  = "192.168.1.1"
	ip192dot2  = "192.168.1.2"
	ip10dot1   = "10.0.0.1"
	nsDefault  = "default"
	keySource  = "source"
	keyFqdn    = "fqdn"
	keyAPI     = "api"
	nsSystem   = "sreportal-system"
	nsDev      = "dev"
	mNsSreport = "sreportal"
	mSubDNS    = "dns"
	mFqdnTotal = "fqdns_total"
	mFqdnHelp  = "Total FQDNs"
	kindDeploy = "Deployment"
	nameWorker = "worker"
	nameSvc    = "svc"
	portalMain = "main"
	keyQuery   = "query"

	keyJSONRPC             = "jsonrpc"
	jsonrpc20              = "2.0"
	keyMethod              = "method"
	keyParams              = "params"
	keyName                = "name"
	keyCursor              = "cursor"
	keyLimit               = "limit"
	keyDay                 = "day"
	methodInitialize       = "initialize"
	protoLegacy            = "2025-11-25"
	protoModern            = "2026-07-28"
	clientVersion          = "1.0.0"
	keyClientInfo          = "clientInfo"
	keyCapabilities        = "capabilities"
	metaProtocolVersion    = "io.modelcontextprotocol/protocolVersion"
	metaClientInfo         = "io.modelcontextprotocol/clientInfo"
	metaClientCapabilities = "io.modelcontextprotocol/clientCapabilities"
	headerProtocolVersion  = "MCP-Protocol-Version"
	headerMcpMethod        = "Mcp-Method"
	day20260321            = "2026-03-21"
	registryDocker         = "docker.io"
	groupInternal          = "internal"
	groupServices          = "services"
	portalProd             = "prod"
	keyAlertname           = "alertname"
	statusMaintenance      = "maintenance"
	keyProtocolVersion     = "protocolVersion"
	clientLegacy           = "legacy-client"
	clientModern           = "modern-client"
	methodResourcesRead    = "resources/read"
	methodToolsList        = "tools/list"
	keyURI                 = "uri"
	keyVersion             = "version"
	toolGetPlatformStatus  = "get_platform_status"
	toolImageSummary       = "image_summary"
	toolListIncidents      = "list_incidents"
	toolListMutations      = "list_mutations"
	toolListReleases       = "list_releases"
	toolSearchFQDNs        = "search_fqdns"
	syncStatusSync         = "sync"
	day20260322            = "2026-03-22"
	textABC                = "abc"
	keyService             = "service"
	keyRegion              = "region"
	stateActive            = "active"
	groupCore              = "core"
	keyMeta                = "_meta"
	groupEdge              = "edge"
	toolSummary            = "summary"
	nodeCaller             = "caller"
	nodePayment            = "payment"
	nodeDatabase           = "database"
	compOK                 = "comp-ok"
	changeInjected         = "injected"
	toolListPortals        = "list_portals"
	alertFiringMain        = "Firing-main"
	toolListMetrics        = "list_metrics"
	toolListComponents     = "list_components"
	toolListMaintenances   = "list_maintenances"
	suffixProd             = "-prod"
	toolListUpgrades       = "list_upgrades"
	registryProd           = "prod.registry.io"
	keyChangeType          = "change_type"
	toolListAlerts         = "list_alerts"
	toolListImages         = "list_images"
)
