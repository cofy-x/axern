package startplan

import (
	"path/filepath"
	"reflect"
	"testing"

	apipb "github.com/cofy-x/axern/runtime/axnoded/internal/apipb/v1"
	environmentcache "github.com/cofy-x/axern/runtime/axnoded/internal/environmentcache"
	"github.com/cofy-x/axern/runtime/axnoded/internal/runtime/oci"
)

func TestTerminalEnvironmentPrecedenceAcrossStartAndTemplate(t *testing.T) {
	for _, level := range []string{"image", "environment", "run"} {
		t.Run(level, func(t *testing.T) {
			root := t.TempDir()
			lrt := &environmentcache.PreparedEnvironment{RootFS: newTestRootFS(t, root, []string{"TERM=image"}, nil)}
			request := &apipb.StartRequest{
				Environment: &apipb.ResolvedEnvironment{Argv: []string{"/bin/true"}},
				Env:         map[string]string{},
			}
			if level != "image" {
				request.Environment.Env = map[string]string{"TERM": "environment"}
			}
			if level == "run" {
				request.Env["TERM"] = "run"
			}
			loader, err := oci.NewBundleLoader(filepath.Join(root, "bundles"))
			if err != nil {
				t.Fatal(err)
			}
			static := BuildBundleTemplateRequest(lrt, request)
			template, err := loader.PrepareBundleTemplate(oci.TemplateOptions{Request: static})
			if err != nil {
				t.Fatal(err)
			}
			for _, cached := range []bool{false, true} {
				create := BuildCreateContainerRequest(lrt, request, BuildStartEnv(lrt, request))
				opts := oci.LoadOptions{ContainerID: "allocation", Request: create}
				if cached {
					opts.ContainerID = "allocation-template"
					create.Envs = BuildDynamicStartEnv(request)
					_, s, err := loader.MaterializeBundle(template, opts)
					if err != nil {
						t.Fatal(err)
					}
					if !containsEnv(s.Process.Env, "TERM="+level) {
						t.Fatalf("template env: %v", s.Process.Env)
					}
				} else {
					_, s, err := loader.Generate(opts)
					if err != nil {
						t.Fatal(err)
					}
					if !containsEnv(s.Process.Env, "TERM="+level) {
						t.Fatalf("direct env: %v", s.Process.Env)
					}
				}
			}
		})
	}
}

func containsEnv(env []string, want string) bool {
	for _, v := range env {
		if v == want {
			return true
		}
	}
	return false
}

func TestBuildContainerRootfsPreservesPreparedEnvironmentSettings(t *testing.T) {
	rootfsDir := t.TempDir()
	rootfsSource := newTestRootFS(t, rootfsDir, nil, nil)
	lrt := &environmentcache.PreparedEnvironment{
		Readonly: false,
		RootFS:   rootfsSource,
	}

	rootfs := BuildContainerRootfs(lrt)
	if rootfs == nil {
		t.Fatal("BuildContainerRootfs() = nil")
	}
	if rootfs.Readonly {
		t.Fatalf("Readonly = true, want false from PreparedEnvironment")
	}
	if rootfs.RootDir != rootfsDir {
		t.Fatalf("RootDir = %q, want %q", rootfs.RootDir, rootfsDir)
	}
	if rootfs.GetImmutableMount().GetEffectiveRoot() != rootfsDir || !rootfs.GetImmutableMount().GetReadonly() {
		t.Fatalf("ImmutableMount = %#v, want source-owned descriptor for %q", rootfs.GetImmutableMount(), rootfsDir)
	}
}

func TestBuildContainerRootfsPreservesConfiguredReadonly(t *testing.T) {
	rootfsDir := t.TempDir()
	lrt := &environmentcache.PreparedEnvironment{
		Readonly: true,
		RootFS:   newTestRootFS(t, rootfsDir, nil, nil),
	}

	rootfs := BuildContainerRootfs(lrt)
	if rootfs == nil {
		t.Fatal("BuildContainerRootfs() = nil")
	}
	if !rootfs.Readonly {
		t.Fatalf("Readonly = false, want true when runtime is configured readonly")
	}
}

func TestBuildCreateContainerRequestUsesImageDefaultsWhenCommandEmpty(t *testing.T) {
	rootfs := newTestRootFS(t, t.TempDir(), nil, &environmentcache.ImageConfig{
		Entrypoint: []string{"/usr/bin/supervisord"},
		Cmd:        []string{"-c", "/etc/supervisor/conf.d/supervisord.conf"},
		WorkingDir: "/home/axern",
	})
	lrt := &environmentcache.PreparedEnvironment{RootFS: rootfs}

	req := &apipb.StartRequest{
		Environment: &apipb.ResolvedEnvironment{},
	}
	containerReq := BuildCreateContainerRequest(lrt, req, nil)
	if got := containerReq.GetCommand(); !reflect.DeepEqual(got, []string{"/usr/bin/supervisord", "-c", "/etc/supervisor/conf.d/supervisord.conf"}) {
		t.Fatalf("command = %#v, want image entrypoint plus cmd", got)
	}
	if got := containerReq.GetCwd(); got != "/home/axern" {
		t.Fatalf("cwd = %q, want image working dir", got)
	}
}

func TestBuildCreateContainerRequestExplicitCommandOverridesImageDefaults(t *testing.T) {
	rootfs := newTestRootFS(t, t.TempDir(), nil, &environmentcache.ImageConfig{
		Cmd:        []string{"/image-default"},
		WorkingDir: "/image",
	})
	lrt := &environmentcache.PreparedEnvironment{RootFS: rootfs}

	req := &apipb.StartRequest{
		Environment: &apipb.ResolvedEnvironment{
			Argv: []string{"/bin/sh", "-lc", "sleep 60"},
			Cwd:  "/workspace",
		},
	}
	containerReq := BuildCreateContainerRequest(lrt, req, nil)
	if got := containerReq.GetCommand(); !reflect.DeepEqual(got, []string{"/bin/sh", "-lc", "sleep 60"}) {
		t.Fatalf("command = %#v, want explicit request command", got)
	}
	if got := containerReq.GetCwd(); got != "/workspace" {
		t.Fatalf("cwd = %q, want explicit request cwd", got)
	}
}

// The local mounter supplies a real rootfs descriptor. The fixture supplies
// the image metadata that an image-manager mount would return.
type testImageMounter struct {
	environmentcache.ImageMounter
	env    []string
	config *environmentcache.ImageConfig
}

func (m testImageMounter) Mount(cfg environmentcache.RootfsConfig) (*environmentcache.MountResult, error) {
	result, err := m.ImageMounter.Mount(cfg)
	if err != nil {
		return nil, err
	}
	result.Env = m.env
	result.ImageConfig = m.config
	return result, nil
}

func newTestRootFS(t *testing.T, path string, env []string, config *environmentcache.ImageConfig) *environmentcache.RootFS {
	t.Helper()
	mounter := testImageMounter{ImageMounter: environmentcache.NewDefaultMounter(false, ""), env: env, config: config}
	rootfs, err := environmentcache.NewRootFS(environmentcache.RootfsConfig{SrcType: apipb.RootfsSrcType_LOCAL, Path: path}, mounter, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rootfs
}
