package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/QFEX-org/cli/internal/config"
	"github.com/QFEX-org/cli/internal/oauth"
)

func TestConcurrentRefreshRotatesOnce(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	old := config.Config{AccessToken: "expired", RefreshToken: "original", UserID: "user", Env: "uat", SelectedSubaccount: "child"}
	if err := config.Save(&old); err != nil {
		t.Fatal(err)
	}
	fresh := "header." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":4102444800}`)) + ".signature"
	var calls atomic.Int32
	refresh := func(_ context.Context, client oauth.Config, token string) (oauth.Tokens, error) {
		calls.Add(1)
		if client.ClientID != oauth.UATClientID || client.AuthURL != oauth.UATAuthURL || token != "original" {
			t.Error("incorrect OAuth client or token")
		}
		return oauth.Tokens{AccessToken: fresh, RefreshToken: "rotated"}, nil
	}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			local := old
			if err := ensureFresh(t.Context(), &local, refresh); err != nil {
				t.Error(err)
			}
			if local.AccessToken != fresh || local.RefreshToken != "rotated" {
				t.Error("did not adopt rotated tokens")
			}
		})
	}
	wg.Wait()
	saved, err := config.Load()
	if err != nil || calls.Load() != 1 || saved.AccessToken != fresh || saved.RefreshToken != "rotated" || saved.SelectedSubaccount != "child" {
		t.Errorf("rotation failed, %d calls, err %v", calls.Load(), err)
	}
}

func TestStaleRefreshCannotReplaceSession(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	old := config.Config{LoginID: "old", AccessToken: "expired", RefreshToken: "old-refresh"}
	for _, current := range []config.Config{
		{}, {LoginID: "other", AccessToken: "new"}, {LoginID: "old", AccessToken: "expired", SelectedSubaccount: "child"}, old,
	} {
		if err := config.Save(&current); err != nil {
			t.Fatal(err)
		}
		local := old
		called := false
		err := ensureFresh(t.Context(), &local, func(context.Context, oauth.Config, string) (oauth.Tokens, error) {
			called = true
			return oauth.Tokens{}, errors.New("refresh denied")
		})
		if err == nil || called != (current == old) || local != old {
			t.Fatal("unexpected stale or failed refresh result")
		}
		saved, err := config.Load()
		if err != nil || *saved != current {
			t.Fatal("session was overwritten")
		}
	}
}
