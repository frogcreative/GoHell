package account

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"sync"

	"github.com/sandertv/gophertunnel/minecraft/auth"
	"golang.org/x/oauth2"
)

// TokenSource loads the Microsoft token from path, or runs the device login when none is saved.
func TokenSource(path string, log *slog.Logger) (oauth2.TokenSource, error) {
	tok, err := load(path)
	if errors.Is(err, os.ErrNotExist) {
		tok, err = auth.RequestLiveToken()
		if err != nil {
			return nil, err
		}
		if err := save(path, tok); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return &savingSource{inner: auth.RefreshTokenSource(tok), path: path, last: tok.AccessToken, log: log}, nil
}

// savingSource rewrites the token file on every refresh so the refresh token never goes stale.
type savingSource struct {
	mu    sync.Mutex
	inner oauth2.TokenSource
	path  string
	last  string
	log   *slog.Logger
}

func (s *savingSource) Token() (*oauth2.Token, error) {
	tok, err := s.inner.Token()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if tok.AccessToken != s.last {
		s.last = tok.AccessToken
		if err := save(s.path, tok); err != nil {
			s.log.Warn("could not save refreshed token", "err", err)
		}
	}
	return tok, nil
}

func load(path string) (*oauth2.Token, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	tok := new(oauth2.Token)
	if err := json.Unmarshal(raw, tok); err != nil {
		return nil, err
	}
	return tok, nil
}

func save(path string, tok *oauth2.Token) error {
	raw, err := json.Marshal(tok)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}
