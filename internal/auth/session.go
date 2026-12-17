package auth

import (
	"context"
	"fmt"

	"github.com/QFEX-org/cli/internal/config"
	"github.com/QFEX-org/cli/internal/oauth"
)

// EnsureFresh coordinates refresh across the daemon and short-lived REST clients.
func EnsureFresh(ctx context.Context, cfg *config.Config) error {
	return ensureFresh(ctx, cfg, oauth.RefreshTokens)
}

func ensureFresh(ctx context.Context, cfg *config.Config, refresh func(context.Context, oauth.Config, string) (oauth.Tokens, error)) error {
	if !cfg.HasJWT() || !oauth.IsTokenExpired(cfg.AccessToken) {
		return nil
	}

	var next config.Config
	err := config.Update(func(current *config.Config) error {
		// A login, logout or account change must never be undone by a stale process.
		if !current.HasJWT() || current.LoginID != cfg.LoginID || current.UserID != cfg.UserID ||
			current.Env != cfg.Env || current.SelectedSubaccount != cfg.SelectedSubaccount {
			return fmt.Errorf("login or account changed, retry the command")
		}
		if oauth.IsTokenExpired(current.AccessToken) {
			tokens, err := refresh(ctx, oauth.ForEnv(current.Env), current.RefreshToken)
			if err != nil {
				return fmt.Errorf("session refresh failed: %w (run 'qfex login' to sign in again)", err)
			}
			current.AccessToken = tokens.AccessToken
			current.RefreshToken = tokens.RefreshToken
		}
		next = *current
		return nil
	})
	if err != nil {
		return err
	}
	cfg.AccessToken, cfg.RefreshToken = next.AccessToken, next.RefreshToken
	return nil
}
