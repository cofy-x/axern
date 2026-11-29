package app

import (
	"context"
	"time"

	apiadminv1 "github.com/cofy-x/axern/control/controld/internal/api/adminv1"
	apigatewayv1 "github.com/cofy-x/axern/control/controld/internal/api/gatewayv1"
	apiidentityv1 "github.com/cofy-x/axern/control/controld/internal/api/identityv1"
	apinodev1 "github.com/cofy-x/axern/control/controld/internal/api/nodev1"
	publicv1 "github.com/cofy-x/axern/control/controld/internal/api/publicv1"
	apirelayv1 "github.com/cofy-x/axern/control/controld/internal/api/relayv1"
	appaccess "github.com/cofy-x/axern/control/controld/internal/application/access"
	appadmin "github.com/cofy-x/axern/control/controld/internal/application/admin"
	appenvironment "github.com/cofy-x/axern/control/controld/internal/application/environment"
	appgateway "github.com/cofy-x/axern/control/controld/internal/application/gateway"
	appnode "github.com/cofy-x/axern/control/controld/internal/application/node"
	apprun "github.com/cofy-x/axern/control/controld/internal/application/run"
	"github.com/cofy-x/axern/control/controld/internal/placement"
	pgaudit "github.com/cofy-x/axern/control/controld/internal/postgres/audit"
	pggateway "github.com/cofy-x/axern/control/controld/internal/postgres/gateway"
)

func (a *App) buildAPIs() {
	now := func() time.Time { return a.now() }
	selector := placement.NewSelector(a.registry, a.placement, now).WithObserver(placementMetricsObserver{})
	allocations := appnode.NewAuthoritative(a.runStore)
	health := nodeHealthSource{store: a.adminPG, heartbeatWindow: a.heartbeatFreshnessWindow, summaryWindow: a.summaryFreshnessWindow}
	a.adminAPI = apiadminv1.New(apiadminv1.Dependencies{
		Now:                        now,
		AllocationLifecycleRetries: a.adminPG,
		AdminAuditEvents:           pgaudit.NewReader(a.db),
		Reliability:                appadmin.NewReliabilityControl(a.adminPG, a.reconcileHealthSnapshot, a.backgroundReconcileTimeout(), health),
		Nodes:                      appadmin.NewNodeControl(a.adminPG, a.registry, a.heartbeatFreshnessWindow),
		CapabilityDiagnostics:      a.adminPG,
		NodeHeartbeatWindow:        a.heartbeatFreshnessWindow,
		NodeSummaryWindow:          a.summaryFreshnessWindow,
		Access:                     a.accessControl,
	})
	a.identityAPI = apiidentityv1.New()
	a.publicAPI = publicv1.New(publicv1.Dependencies{
		Now:          now,
		Environments: appenvironment.NewAuthoritative(a.imageResolver, a.secretDB, a.runStore),
		Secrets:      a.secretDB,
		Runs:         apprun.NewAuthoritative(a.runStore, selector),
		Workspaces:   a.workspaceService,
		Tunnels:      a.tunnelPG,
		Namespaces:   a.namespacePG,
		Quotas:       a.namespacePG,
	})
	a.nodeAPI = apinodev1.New(apinodev1.Dependencies{
		Now:         now,
		NodeStore:   a.nodeStore,
		Registry:    a.registry,
		Reporter:    appnode.NewReporter(a.nodeStore, a.registry, allocations, now),
		Allocations: allocations,
		Tunnels:     a.tunnelPG,
	})
	a.nodeReconciler = appnode.NewAvailabilityReconciler(appnode.AvailabilityReconcilerDeps{
		Nodes:           a.nodeStore,
		Lifecycle:       a.registry,
		Allocations:     allocations,
		HeartbeatWindow: a.heartbeatFreshnessWindow,
	})
	a.relayAPI = apirelayv1.New(apirelayv1.Dependencies{
		Now:     now,
		Tunnels: a.tunnelPG,
	})
	a.gatewayAPI = apigatewayv1.New(apigatewayv1.Dependencies{
		Now:        now,
		Resolver:   appgateway.NewResolver(pggateway.NewReader(a.db), a.runStore),
		DefaultTTL: defaultAllocationAccessGrantTTL,
		Access:     a.accessControl,
		Tunnels:    a.tunnelPG,
	})
}

func (a *App) AdminV1Handler() *apiadminv1.Server { return a.adminAPI }

func (a *App) IdentityV1Handler() *apiidentityv1.Server { return a.identityAPI }

func (a *App) AccessControl() *appaccess.Service { return a.accessControl }

func (a *App) HasActivePlatformAdmin(ctx context.Context) (bool, error) {
	return a.accessControl.HasActivePlatformAdmin(ctx)
}

func (a *App) PublicV1Handler() *publicv1.Server { return a.publicAPI }

func (a *App) GatewayV1Handler() *apigatewayv1.Server { return a.gatewayAPI }

func (a *App) NodeV1Handler() *apinodev1.Server { return a.nodeAPI }

func (a *App) RelayV1Handler() *apirelayv1.Server { return a.relayAPI }
