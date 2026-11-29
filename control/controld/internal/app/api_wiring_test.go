package app

import (
	"strings"
	"testing"

	"github.com/cofy-x/axern/control/controld/internal/testutil/controldtest"
	runv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/run/v1"
)

func TestNewRequiresPostgresDSN(t *testing.T) {
	lifecycle := &closeTrackingLifecycleClient{FakeNodeLifecycleClient: &controldtest.FakeNodeLifecycleClient{}}
	_, err := New(Config{NodeLifecycle: lifecycle})
	if err == nil || !strings.Contains(err.Error(), "postgres dsn is required") {
		t.Fatalf("New() error = %v, want postgres dsn required", err)
	}
	if !lifecycle.closed {
		t.Fatal("New() did not close initialized dependencies after configuration failure")
	}
}

type closeTrackingLifecycleClient struct {
	*controldtest.FakeNodeLifecycleClient
	closed bool
}

func (c *closeTrackingLifecycleClient) Close() error {
	c.closed = true
	return nil
}

func TestNewBuildsCompleteAPIs(t *testing.T) {
	app, _ := newPostgresTestService(t)
	defer app.Close()

	registerReadyNode(t, app, "node-a", app.now())
	createDefaultEnvironment(t, app)
	if _, err := app.PublicV1Handler().ListRuns(t.Context(), &runv1.ListRunsRequest{}); err != nil {
		t.Fatalf("ListRuns() error = %v", err)
	}
	if app.nodeReconciler == nil {
		t.Fatal("New(authoritative) did not build a node availability reconciler")
	}
	if app.IdentityV1Handler() == nil || app.GatewayV1Handler() == nil || app.RelayV1Handler() == nil {
		t.Fatal("New(authoritative) did not build gRPC handlers")
	}
	if app.AdminV1Handler() == nil {
		t.Fatal("New(authoritative) did not build admin gRPC handler")
	}
}
