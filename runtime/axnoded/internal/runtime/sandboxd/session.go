package sandboxd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	apipb "github.com/cofy-x/axern/runtime/axnoded/internal/apipb/v1"
	"github.com/cofy-x/axern/runtime/axnoded/internal/runtime/contract"
)

const (
	streamDrainTimeout     = 10 * time.Second
	sessionKillWaitTimeout = time.Second
)

var sessionShutdownTimeout = 2 * time.Second

type SessionClient interface {
	StartProcess(context.Context, ProcessStartRequest) (ProcessStatus, error)
	WriteProcessStdin(context.Context, string, []byte) (ProcessStatus, error)
	CloseProcessStdin(context.Context, string) (ProcessStatus, error)
	ResizeProcess(context.Context, string, uint32, uint32) (ProcessStatus, error)
	SignalProcess(context.Context, string, string) (ProcessStatus, error)
	StreamProcess(context.Context, string, func(ProcessStreamEvent) error) error
	WaitProcess(context.Context, string) (ProcessStatus, error)
}

var NewSessionClient = func(socketPath string) SessionClient {
	return NewClient(socketPath)
}

func OpenExecSession(ctx context.Context, request *apipb.ExecSessionOpen, options contract.HandlerOptions, containerRoot string) (contract.Session, error) {
	socketPath, err := processSocketPath(containerRoot, options)
	if err != nil {
		return nil, err
	}
	client := NewSessionClient(socketPath)
	started, err := client.StartProcess(ctx, ProcessStartRequest{
		Args:         request.GetCommand(),
		Cwd:          request.GetCwd(),
		Env:          requestEnvList(request.GetEnvs()),
		User:         request.GetUser(),
		OpenStdin:    true,
		StreamOutput: true,
		Terminal:     request.GetTty(),
		InitialCols:  request.GetInitialSize().GetCols(),
		InitialRows:  request.GetInitialSize().GetRows(),
	})
	if err != nil {
		return nil, processOperationError("start exec session", err)
	}
	return NewSession(ctx, client, started.ID), nil
}

type Session struct {
	ctx            context.Context
	cancel         context.CancelFunc
	client         SessionClient
	processID      string
	chunks         chan contract.Chunk
	waitDone       chan struct{}
	exit           contract.Exit
	waitErr        error
	closeOnce      sync.Once
	closeErr       error
	closeStdinOnce sync.Once
	closeStdinErr  error
	streamDone     chan error
}

func NewSession(ctx context.Context, client SessionClient, processID string) *Session {
	sessionCtx, cancel := context.WithCancel(ctx)
	session := &Session{
		ctx:        sessionCtx,
		cancel:     cancel,
		client:     client,
		processID:  processID,
		chunks:     make(chan contract.Chunk, 8),
		waitDone:   make(chan struct{}),
		streamDone: make(chan error, 1),
	}
	go session.streamOutput()
	go session.waitProcess()
	return session
}

func (s *Session) Write(data []byte) error {
	_, err := s.client.WriteProcessStdin(s.ctx, s.processID, data)
	return err
}

func (s *Session) CloseStdin() error {
	s.closeStdinOnce.Do(func() {
		_, s.closeStdinErr = s.client.CloseProcessStdin(s.ctx, s.processID)
	})
	return s.closeStdinErr
}

func (s *Session) Resize(cols uint32, rows uint32) error {
	_, err := s.client.ResizeProcess(s.ctx, s.processID, cols, rows)
	return err
}

func (s *Session) Signal(signal string) error {
	_, err := s.client.SignalProcess(s.ctx, s.processID, signal)
	return err
}

func (s *Session) Recv() (contract.Chunk, error) {
	chunk, ok := <-s.chunks
	if !ok {
		return contract.Chunk{}, io.EOF
	}
	return chunk, nil
}

func (s *Session) Wait() (contract.Exit, error) {
	<-s.waitDone
	return s.exit, s.waitErr
}

func (s *Session) Close() error {
	s.closeOnce.Do(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), sessionShutdownTimeout)
		defer cancel()
		s.closeStdinOnce.Do(func() {
			_, s.closeStdinErr = s.client.CloseProcessStdin(cleanupCtx, s.processID)
		})
		defer s.cancel()
		_, termErr := s.client.SignalProcess(cleanupCtx, s.processID, "TERM")
		// An access-side Wait can finish because its context was canceled. Only
		// a fresh, independently bounded runtime wait confirms process exit.
		waitErr := s.waitForCleanup(cleanupCtx)
		if waitErr == nil {
			s.closeErr = errors.Join(s.closeStdinErr, termErr)
			return
		}
		killCtx, killCancel := context.WithTimeout(context.Background(), sessionKillWaitTimeout)
		defer killCancel()
		_, killErr := s.client.SignalProcess(killCtx, s.processID, "KILL")
		finalErr := s.waitForCleanup(killCtx)
		if finalErr != nil {
			finalErr = fmt.Errorf("confirm exec session cleanup: %w", errors.Join(waitErr, finalErr))
		}
		s.closeErr = errors.Join(s.closeStdinErr, termErr, killErr, finalErr)
	})
	return s.closeErr
}

func (s *Session) waitForCleanup(ctx context.Context) error {
	status, err := s.client.WaitProcess(ctx, s.processID)
	if err != nil {
		return err
	}
	_, err = processExitCode(status)
	return err
}

func (s *Session) streamOutput() {
	err := s.client.StreamProcess(s.ctx, s.processID, func(event ProcessStreamEvent) error {
		chunk := contract.Chunk{
			Stdout: append([]byte(nil), event.Stdout...),
			Stderr: append([]byte(nil), event.Stderr...),
		}
		select {
		case s.chunks <- chunk:
			return nil
		case <-s.ctx.Done():
			return s.ctx.Err()
		}
	})
	if errors.Is(err, context.Canceled) {
		err = nil
	}
	if err != nil && s.ctx.Err() != nil {
		err = nil
	}
	s.streamDone <- err
	close(s.streamDone)
	if err != nil {
		s.cancel()
	}
}

func (s *Session) waitProcess() {
	defer close(s.chunks)
	defer close(s.waitDone)
	status, err := s.client.WaitProcess(s.ctx, s.processID)
	if err != nil {
		s.cancel()
		s.waitErr = errors.Join(err, <-s.streamDone)
		return
	}
	if err := s.drainStream(); err != nil {
		s.waitErr = err
		return
	}
	exitCode, err := processExitCode(status)
	if err != nil {
		s.waitErr = err
		return
	}
	s.exit = contract.Exit{Timestamp: time.Now(), Status: exitCode}
}

func (s *Session) drainStream() error {
	select {
	case err := <-s.streamDone:
		return err
	case <-time.After(streamDrainTimeout):
		s.cancel()
		<-s.streamDone
		return fmt.Errorf("sandboxd process stream did not finish within %s", streamDrainTimeout)
	}
}
