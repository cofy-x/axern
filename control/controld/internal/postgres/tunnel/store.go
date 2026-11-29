package pgtunnel

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"time"

	"github.com/cofy-x/axern/control/controld/internal/postgres"
)

const (
	tunnelChangeChannel = "axern_tunnel_session_changes"
	defaultSessionTTL   = 30 * time.Minute
	minSessionTTL       = time.Minute
	maxSessionTTL       = 24 * time.Hour
	autoPortMin         = 20000
	autoPortMax         = 59999
)

var errWatchUnavailable = errors.New("tunnel session watch listener unavailable")

type Store struct {
	db      *postgres.DB
	relays  []Relay
	aead    cipher.AEAD
	watches *postgres.ChangeListener
}

type Option func(*Store)

func WithRelays(relays []Relay) Option {
	return func(s *Store) {
		s.relays = normalizeRelays(relays)
	}
}

func WithMasterKey(masterKey []byte) Option {
	return func(s *Store) {
		if len(masterKey) == 0 {
			return
		}
		block, err := aes.NewCipher(masterKey)
		if err != nil {
			return
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return
		}
		s.aead = aead
	}
}

func NewStore(db *postgres.DB, options ...Option) *Store {
	s := &Store{db: db}
	if db != nil && db.Pool() != nil {
		s.watches = db.Listen(tunnelChangeChannel, "tunnel session", errWatchUnavailable)
	}
	for _, option := range options {
		if option != nil {
			option(s)
		}
	}
	return s
}

func (s *Store) Close() {
	if s != nil && s.watches != nil {
		s.watches.Close()
	}
}
