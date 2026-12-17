package cmd

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/QFEX-org/cli/internal/config"
	"github.com/QFEX-org/cli/internal/oauth"
)

type loginOptions struct {
	env, account, publicKey                  string
	apiKey, secretStdin, noBrowser, noDaemon bool
}

func newLoginCmd() *cobra.Command {
	var opts loginOptions
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Sign in through your browser or with an API key",
		Args:  cobra.NoArgs,
		Example: `  qfex login --env uat
  qfex login --api-key
  qfex login --env uat --api-key --public-key "$QFEX_PUBLIC_KEY" --secret-stdin < secret.txt`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return opts.run(cmd)
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.env, "env", "", "Environment (prod or uat), defaults to prompting")
	f.StringVar(&opts.account, "account", "", "Select primary or a subaccount ID without prompting")
	f.BoolVar(&opts.apiKey, "api-key", false, "Use an API key pair from QFEX Developer Settings")
	f.StringVar(&opts.publicKey, "public-key", "", "Public key for --api-key")
	f.BoolVar(&opts.secretStdin, "secret-stdin", false, "Read one secret key line from stdin (requires --api-key, --public-key and --env, uses the default account unless --account is set)")
	f.BoolVar(&opts.noBrowser, "no-browser", false, "Print the sign-in link without opening a browser")
	f.BoolVar(&opts.noDaemon, "no-daemon", false, "Stop any existing daemon and save credentials for REST use without starting it")
	return cmd
}

func (o loginOptions) run(cmd *cobra.Command) error {
	in := bufio.NewReader(cmd.InOrStdin())
	out := cmd.ErrOrStderr()
	if o.apiKey && o.noBrowser {
		return fmt.Errorf("--no-browser only applies to browser login")
	}
	if !o.apiKey && (o.secretStdin || o.publicKey != "") {
		return fmt.Errorf("--public-key and --secret-stdin require --api-key")
	}
	if o.secretStdin && (o.env == "" || strings.TrimSpace(o.publicKey) == "") {
		return fmt.Errorf("--secret-stdin requires --env and --public-key")
	}
	if o.env == "" {
		fmt.Fprintf(out, "Environment (prod/uat) [%s]: ", cfg.Environment())
		line, err := in.ReadString('\n')
		if err != nil {
			return fmt.Errorf("specify --env prod or --env uat")
		}
		o.env = strings.TrimSpace(line)
		if o.env == "" {
			o.env = cfg.Environment()
		}
	}
	if o.env != "prod" && o.env != "uat" {
		return fmt.Errorf("environment must be 'prod' or 'uat'")
	}

	// Stage the login so cancelled or rejected credentials never replace a working session.
	next := *cfg
	next.ClearCredentials()
	next.Env = o.env
	next.LoginID = rand.Text()
	if o.apiKey {
		if err := o.readKeys(in, out, &next, cmd.InOrStdin() == os.Stdin && term.IsTerminal(int(os.Stdin.Fd()))); err != nil {
			return err
		}
	} else {
		flow := oauth.ForEnv(o.env)
		flow.NoBrowser, flow.Output = o.noBrowser, out
		tokens, err := oauth.RunBrowserFlow(cmd.Context(), flow)
		if err != nil {
			return err
		}
		next.AccessToken, next.RefreshToken = tokens.AccessToken, tokens.RefreshToken
		next.UserID = oauth.SubFromToken(tokens.AccessToken)
	}

	ids, err := fetchSubaccountIDs(&next)
	if errors.Is(err, errSubaccountPermission) && o.account == "" {
		next.KeyDefault = o.apiKey
		fmt.Fprintln(out, "Subaccount discovery is unavailable with these permissions. Using the default account.")
	} else if err != nil {
		if errors.Is(err, errSubaccountPermission) {
			return fmt.Errorf("cannot verify --account with these permissions, omit --account to use the default account")
		}
		return fmt.Errorf("checking login: %w", err)
	}
	if o.account != "" {
		selected, err := normalizeSelectedSubaccount(o.account)
		if err != nil {
			return err
		}
		if selected != "" {
			if err := validateSelectableSubaccount(selected, ids); err != nil {
				return err
			}
		}
		next.SelectedSubaccount = selected
	} else if !o.secretStdin {
		next.SelectedSubaccount, err = chooseSelectedSubaccount(in, out, ids)
		if err != nil {
			return err
		}
	}

	if err := config.Save(&next); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}
	cfg = &next
	if _, err := stopDaemon(cmd.Context()); err != nil {
		return fmt.Errorf("credentials saved but the previous daemon could not be stopped: %w", err)
	}
	if !o.noDaemon {
		if _, err := startDaemon(); err != nil {
			return fmt.Errorf("credentials saved but daemon startup failed: %w", err)
		}
		if err := waitForTrade(cmd.Context()); err != nil {
			return fmt.Errorf("credentials saved but %w", err)
		}
	}
	return runAuthStatus(cmd, nil)
}

func (o loginOptions) readKeys(in *bufio.Reader, out io.Writer, next *config.Config, isTerminal bool) error {
	public := strings.TrimSpace(o.publicKey)
	if public == "" {
		fmt.Fprint(out, "Public key: ")
		line, err := in.ReadString('\n')
		if err != nil {
			return fmt.Errorf("reading public key: %w", err)
		}
		public = strings.TrimSpace(line)
	}
	if public == "" {
		return fmt.Errorf("public key cannot be empty")
	}
	var secret string
	if o.secretStdin {
		if isTerminal {
			return fmt.Errorf("pipe or redirect the secret into --secret-stdin, or omit it to use a hidden prompt")
		}
		line, err := in.ReadString('\n')
		if err != nil && err != io.EOF {
			return fmt.Errorf("reading secret key: %w", err)
		}
		secret = strings.TrimSpace(line)
	} else {
		if !isTerminal {
			return fmt.Errorf("use --secret-stdin with --public-key and --env for non-interactive login")
		}
		fmt.Fprint(out, "Secret key: ")
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(out)
		if err != nil {
			return err
		}
		secret = strings.TrimSpace(string(b))
	}
	if secret == "" {
		return fmt.Errorf("secret key cannot be empty")
	}
	next.PublicKey, next.SecretKey = public, secret
	return nil
}

func newLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove local credentials and stop the daemon",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.Update(func(current *config.Config) error {
				current.ClearCredentials()
				*cfg = *current
				return nil
			}); err != nil {
				return fmt.Errorf("clearing credentials: %w", err)
			}
			if _, err := stopDaemon(cmd.Context()); err != nil {
				return fmt.Errorf("credentials removed but the daemon may still be authenticated: %w", err)
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]string{"status": "logged_out"})
		},
	}
}

func runAuthStatus(cmd *cobra.Command, args []string) error {
	running := daemonIsRunning()
	status := map[string]any{
		"env": cfg.Environment(), "account": cfg.Account(), "method": "none",
		"configured": cfg.HasCredentials(), "daemon_running": running, "trade_authed": false,
	}
	if cfg.HasJWT() {
		status["method"] = "browser"
		status["email"] = oauth.EmailFromToken(cfg.AccessToken)
		status["expires_at"] = oauth.TokenExpiry(cfg.AccessToken)
		status["refresh_needed"] = oauth.IsTokenExpired(cfg.AccessToken)
	} else if cfg.HasCredentials() {
		status["method"] = "api_key"
	}
	if running {
		d, err := daemonStatus(cmd.Context())
		if err != nil {
			return err
		}
		status["daemon_matches"] = sameSession(d)
		status["trade_authed"] = cfg.HasCredentials() && sameSession(d) && d.TradeAuthed
		status["auth_rejected"] = d.AuthRejected
	}
	return json.NewEncoder(cmd.OutOrStdout()).Encode(status)
}

func init() {
	auth := &cobra.Command{Use: "auth", Short: "Manage local credentials and inspect the active session"}
	auth.AddCommand(newLoginCmd(), newLogoutCmd(), &cobra.Command{
		Use: "status", Short: "Show local login and daemon status without starting or refreshing anything",
		Args: cobra.NoArgs, RunE: runAuthStatus,
	})
	rootCmd.AddCommand(auth, newLoginCmd(), newLogoutCmd())
}

func chooseSelectedSubaccount(in io.Reader, out io.Writer, subaccounts []string) (string, error) {
	if len(subaccounts) == 0 {
		return "", nil
	}

	if _, err := fmt.Fprintln(out, "Select active account:"); err != nil {
		return "", err
	}
	if _, err := fmt.Fprintln(out, "  0) primary"); err != nil {
		return "", err
	}
	for i, subaccount := range subaccounts {
		if _, err := fmt.Fprintf(out, "  %d) %s\n", i+1, subaccount); err != nil {
			return "", err
		}
	}
	if _, err := fmt.Fprint(out, "Choice [0]: "); err != nil {
		return "", err
	}

	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil && (err != io.EOF || len(line) == 0) {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return "", nil
	}

	choice, err := strconv.Atoi(line)
	if err != nil {
		return "", fmt.Errorf("enter the number of an account")
	}
	if choice == 0 {
		return "", nil
	}
	if choice < 0 || choice > len(subaccounts) {
		return "", fmt.Errorf("selection out of range: %d", choice)
	}
	return subaccounts[choice-1], nil
}
