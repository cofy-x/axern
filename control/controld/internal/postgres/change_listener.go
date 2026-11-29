package postgres

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/sirupsen/logrus"
)

const (
	listenerReconnectMin = 100 * time.Millisecond
	listenerReconnectMax = 2 * time.Second
	listenerCloseTimeout = 2 * time.Second
)

// ChangeListener owns one dedicated LISTEN connection. Notifications are keyed
// wakeups. Each subscriber must read its authoritative rows after subscribing.
type ChangeListener struct {
	connConfig  *pgx.ConnConfig
	channel     string
	description string
	unavailable error
	ctx         context.Context
	cancel      context.CancelFunc
	stopped     chan struct{}

	mu          sync.Mutex
	ready       bool
	readyCh     chan struct{}
	closed      bool
	subscribers map[*Subscription]struct{}
}

func (db *DB) Listen(channel, description string, unavailable error) *ChangeListener {
	ctx, cancel := context.WithCancel(context.Background())
	l := &ChangeListener{
		connConfig:  db.pool.Config().ConnConfig.Copy(),
		channel:     channel,
		description: description,
		unavailable: unavailable,
		ctx:         ctx,
		cancel:      cancel,
		stopped:     make(chan struct{}),
		readyCh:     make(chan struct{}),
		subscribers: make(map[*Subscription]struct{}),
	}
	go l.run()
	return l
}

func (l *ChangeListener) Subscribe(ctx context.Context, key string) (*Subscription, error) {
	for {
		l.mu.Lock()
		if l.closed {
			l.mu.Unlock()
			return nil, l.unavailable
		}
		if l.ready {
			s := &Subscription{key: key, listener: l, changes: make(chan struct{}, 1), done: make(chan struct{})}
			l.subscribers[s] = struct{}{}
			l.mu.Unlock()
			return s, nil
		}
		readyCh := l.readyCh
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-l.ctx.Done():
			return nil, l.unavailable
		case <-readyCh:
		}
	}
}

func (l *ChangeListener) run() {
	defer close(l.stopped)
	delay := listenerReconnectMin
	reported := false
	for l.ctx.Err() == nil {
		conn, err := pgx.ConnectConfig(l.ctx, l.connConfig)
		if err == nil {
			_, err = conn.Exec(l.ctx, "LISTEN "+pgx.Identifier{l.channel}.Sanitize())
		}
		if err != nil {
			if !reported && l.ctx.Err() == nil {
				logrus.WithError(err).Warn(l.description + " watch listener unavailable")
				reported = true
			}
		} else {
			l.mu.Lock()
			l.ready = true
			close(l.readyCh)
			l.mu.Unlock()
			if reported {
				logrus.Info(l.description + " watch listener recovered")
				reported = false
			}
			delay = listenerReconnectMin
			l.receive(conn)
		}
		if conn != nil {
			ctx, cancel := context.WithTimeout(context.Background(), listenerCloseTimeout)
			_ = conn.Close(ctx)
			cancel()
		}
		select {
		case <-l.ctx.Done():
			return
		case <-time.After(delay):
			delay = min(2*delay, listenerReconnectMax)
		}
	}
}

func (l *ChangeListener) receive(conn *pgx.Conn) {
	for {
		n, err := conn.WaitForNotification(l.ctx)
		l.mu.Lock()
		if err != nil {
			l.ready = false
			l.readyCh = make(chan struct{})
			l.finishAllLocked(errors.Join(l.unavailable, err))
			l.mu.Unlock()
			return
		}
		if n.Channel == l.channel {
			for s := range l.subscribers {
				if s.key == n.Payload {
					select {
					case s.changes <- struct{}{}:
					default:
					}
				}
			}
		}
		l.mu.Unlock()
	}
}

func (l *ChangeListener) SubscriberCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.subscribers)
}

func (l *ChangeListener) Close() {
	l.mu.Lock()
	if !l.closed {
		l.closed = true
		l.finishAllLocked(l.unavailable)
		l.cancel()
	}
	l.mu.Unlock()
	<-l.stopped
}

func (l *ChangeListener) finishAllLocked(err error) {
	for s := range l.subscribers {
		s.finishLocked(err)
	}
}

type Subscription struct {
	listener *ChangeListener
	key      string
	changes  chan struct{}
	done     chan struct{}
	err      error // Set before done closes.
}

func (s *Subscription) Wait(ctx context.Context) error {
	return s.wait(ctx, nil)
}

// WaitFor wakes when the key changes or when the caller must recheck a deadline.
func (s *Subscription) WaitFor(ctx context.Context, timeout time.Duration) error {
	if timeout <= 0 {
		return nil
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	return s.wait(ctx, timer.C)
}

func (s *Subscription) wait(ctx context.Context, deadline <-chan time.Time) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return s.err
	case <-s.changes:
		return nil
	case <-deadline:
		return nil
	}
}

func (s *Subscription) Close() {
	s.listener.mu.Lock()
	defer s.listener.mu.Unlock()
	if _, ok := s.listener.subscribers[s]; ok {
		s.finishLocked(nil)
	}
}

func (s *Subscription) finishLocked(err error) {
	delete(s.listener.subscribers, s)
	s.err = err
	close(s.done)
}
