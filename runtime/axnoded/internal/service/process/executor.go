package process

import (
	"context"

	runtime "github.com/cofy-x/axern/runtime/axnoded/internal/apipb/v1"
	"github.com/cofy-x/axern/runtime/axnoded/internal/runtime/contract"
	"github.com/cofy-x/axern/runtime/axnoded/internal/service/sandboxtarget"
	"github.com/cofy-x/axern/runtime/axnoded/internal/service/startplan"
	"github.com/cofy-x/axern/runtime/axnoded/pkg/errord"
)

type StreamResult int

const (
	StreamResultNone StreamResult = iota
	StreamResultExit
	StreamResultTimeout
)

type ExecStream interface {
	Recv() (*runtime.ExecStreamRequest, error)
	Send(*runtime.ExecStreamResponse) error
}

type ProcessStream interface {
	Recv() (*runtime.ProcessRequest, error)
	Send(*runtime.ProcessResponse) error
}

func execContainer(ctx context.Context, target sandboxtarget.Target, request *runtime.ExecRequest) (*runtime.ExecResponse, error) {
	if target.Handler == nil {
		return nil, errord.ErrInvalidContainer
	}
	resp, err := target.Handler.ExecContainer(ctx, &runtime.ExecContainerRequest{
		ID:      request.GetID(),
		Command: request.GetCommand(),
		Tty:     false,
		Envs:    startplan.KeyValuesFromStringMap(request.GetEnv()),
		Cwd:     request.GetCwd(),
		User:    request.GetUser(),
	}, contract.HandlerOptions{
		ContainerID: target.ID,
	})
	if err != nil {
		return nil, err
	}
	return &runtime.ExecResponse{
		ExitCode:        resp.GetExitCode(),
		Stdout:          resp.GetStdout(),
		Stderr:          resp.GetStderr(),
		StdoutTruncated: resp.GetStdoutTruncated(),
		StderrTruncated: resp.GetStderrTruncated(),
	}, nil
}

type sessionOpen interface {
	GetID() string
	GetCommand() []string
	GetTty() bool
	GetEnv() map[string]string
	GetCwd() string
	GetUser() string
	GetInitialSize() *runtime.TerminalResize
}

func openSession(ctx context.Context, target sandboxtarget.Target, open sessionOpen) (contract.Session, error) {
	if target.Handler == nil {
		return nil, errord.ErrInvalidContainer
	}
	return target.Handler.OpenExecSession(ctx, &runtime.ExecSessionOpen{
		ID:          open.GetID(),
		Command:     open.GetCommand(),
		Tty:         open.GetTty(),
		Envs:        startplan.KeyValuesFromStringMap(open.GetEnv()),
		Cwd:         open.GetCwd(),
		User:        open.GetUser(),
		InitialSize: open.GetInitialSize(),
	}, contract.HandlerOptions{
		ContainerID: target.ID,
	})
}
