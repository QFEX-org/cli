package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"gopkg.in/yaml.v3"
)

type Config struct {
	// LoginID is a local, non-secret generation marker. It survives token rotation.
	LoginID    string `yaml:"login_id,omitempty"`
	PublicKey  string `yaml:"public_key,omitempty"`
	SecretKey  string `yaml:"secret_key,omitempty"`
	KeyDefault bool   `yaml:"key_default,omitempty"`

	// JWT auth — set by `qfex login` (browser OAuth flow).
	// Takes precedence over PublicKey/SecretKey when present.
	AccessToken  string `yaml:"access_token,omitempty"`
	RefreshToken string `yaml:"refresh_token,omitempty"`

	// Env selects the target environment: "prod" (default) or "uat".
	// UAT is identical to prod but uses qfex.io instead of qfex.com.
	Env string `yaml:"env,omitempty"`

	// UserID is the primary account ID (JWT "sub" claim), stored at login time.
	// Used to resolve "primary" in transfer --from/--to flags.
	UserID string `yaml:"user_id,omitempty"`

	// SelectedSubaccount stores the active child account to use for authenticated
	// REST requests and daemon trade auth. Empty means use the primary account.
	SelectedSubaccount string `yaml:"selected_subaccount,omitempty"`

	// Optional per-URL overrides (take precedence over Env).
	TradeWSURL string `yaml:"trade_ws_url,omitempty"`
	MDSURL     string `yaml:"mds_url,omitempty"`
}

func (c *Config) domain() string {
	if c.Env == "uat" {
		return "qfex.io"
	}
	return "qfex.com"
}

func (c *Config) TradeWS() string {
	if c.TradeWSURL != "" {
		return c.TradeWSURL
	}
	return "wss://trade." + c.domain() + "/"
}

func (c *Config) MDS() string {
	if c.MDSURL != "" {
		return c.MDSURL
	}
	return "wss://mds." + c.domain() + "/"
}

func (c *Config) BankerURL() string {
	return "https://banker." + c.domain() + "/address"
}

func (c *Config) APIURL() string {
	return "https://api." + c.domain()
}

func (c *Config) Environment() string {
	if c.IsUAT() {
		return "uat"
	}
	return "prod"
}

func (c *Config) Account() string {
	if c.HasSelectedSubaccount() {
		return c.SelectedSubaccount
	}
	if c.KeyDefault {
		return "key_default"
	}
	return "primary"
}

func (c *Config) IsUAT() bool {
	return c.Env == "uat"
}

func (c *Config) HasCredentials() bool {
	return c.HasJWT() || (c.PublicKey != "" && c.SecretKey != "")
}

// HasJWT returns true when a JWT access token is stored (browser login).
func (c *Config) HasJWT() bool {
	return c.AccessToken != ""
}

func (c *Config) HasSelectedSubaccount() bool {
	return strings.TrimSpace(c.SelectedSubaccount) != ""
}

func Dir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "qfex")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "qfex")
}

func Path() string {
	return filepath.Join(Dir(), "config.yaml")
}

func DataDir() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "qfex")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "qfex")
}

func SocketPath() string {
	if runtime := os.Getenv("XDG_RUNTIME_DIR"); runtime != "" {
		return filepath.Join(runtime, "qfex-daemon.sock")
	}
	return filepath.Join(DataDir(), "daemon.sock")
}

func PIDPath() string {
	return filepath.Join(DataDir(), "daemon.pid")
}

func LogPath() string {
	return filepath.Join(DataDir(), "daemon.log")
}

func Load() (*Config, error) {
	path := Path()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{}, nil
		}
		return nil, fmt.Errorf("reading config %s: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if cfg.Env != "" && cfg.Env != "prod" && cfg.Env != "uat" {
		return nil, fmt.Errorf("invalid environment in %s (expected prod or uat)", path)
	}
	return &cfg, nil
}

func Save(cfg *Config) error {
	return Update(func(current *Config) error {
		*current = *cfg
		return nil
	})
}

// Update holds a separate lock across read/modify/write, including refresh-token
// rotation. The config inode itself changes on every successful write.
func Update(change func(*Config) error) error {
	if err := os.MkdirAll(Dir(), 0700); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}
	lock, err := os.OpenFile(Path()+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}

	current, err := Load()
	if err != nil {
		return err
	}
	if err := change(current); err != nil {
		return err
	}
	data, err := yaml.Marshal(current)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(Dir(), ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	if err := tmp.Close(); err != nil {
		return err
	}
	if writeErr != nil {
		return writeErr
	}
	return os.Rename(tmp.Name(), Path())
}

func (c *Config) ClearCredentials() {
	c.PublicKey, c.SecretKey = "", ""
	c.KeyDefault = false
	c.AccessToken, c.RefreshToken = "", ""
	c.LoginID, c.UserID, c.SelectedSubaccount = "", "", ""
}
