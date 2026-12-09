package environmentcache

import (
	api "github.com/cofy-x/axern/runtime/axnoded/internal/apipb/v1"
	runtimeoci "github.com/cofy-x/axern/runtime/axnoded/internal/runtime/oci"
	"google.golang.org/protobuf/proto"
)

func (environment *PreparedEnvironment) LoadOrPrepareBundleTemplate(
	prepare func() (*runtimeoci.BundleTemplate, error),
) (*runtimeoci.BundleTemplate, bool, error) {
	if environment == nil {
		return nil, false, nil
	}

	for {
		environment.templateMu.Lock()
		if environment.template != nil {
			template := environment.template
			environment.templateMu.Unlock()
			return template, true, nil
		}
		if environment.templateReady != nil {
			waitCh := environment.templateReady
			environment.templateMu.Unlock()
			<-waitCh
			continue
		}
		waitCh := make(chan struct{})
		environment.templateReady = waitCh
		environment.templateMu.Unlock()

		template, err := prepare()

		environment.templateMu.Lock()
		if err == nil {
			environment.template = template
		}
		environment.templateReady = nil
		close(waitCh)
		environment.templateMu.Unlock()
		return template, false, err
	}
}

func (environment *PreparedEnvironment) ClearBundleTemplate() {
	if environment == nil {
		return
	}
	environment.templateMu.Lock()
	environment.template = nil
	environment.templateMu.Unlock()
}

func (environment *PreparedEnvironment) ResolvedEnvironment() *api.ResolvedEnvironment {
	if environment == nil || environment.RootFS == nil {
		return nil
	}
	return &api.ResolvedEnvironment{
		ID:               environment.ID,
		Rootfs:           rootfsConfigMessageFromRuntime(environment),
		Argv:             append([]string(nil), environment.Argv...),
		Env:              cloneStringMap(environment.Env),
		Cwd:              environment.Cwd,
		PrimaryUser:      proto.CloneOf(environment.PrimaryUser),
		Mounts:           cloneMounts(environment.Mounts),
		ExecutionProfile: proto.CloneOf(environment.ExecutionProfile),
	}
}

func (environment *PreparedEnvironment) MatchesResolvedEnvironment(fr *api.ResolvedEnvironment) bool {
	return preparedEnvironmentMatchesResolvedSpec(environment, fr)
}
