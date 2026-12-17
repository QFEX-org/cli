package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/QFEX-org/cli/internal/config"
	"github.com/QFEX-org/cli/internal/daemon"
	"github.com/QFEX-org/cli/internal/protocol"
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Manage the qfex daemon",
}

var daemonStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the qfex daemon",
	RunE:  runDaemonStart,
}

var daemonStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the qfex daemon",
	RunE:  runDaemonStop,
}

var daemonStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show daemon status",
	RunE:  runDaemonStatus,
}

var daemonRestartCmd = &cobra.Command{
	Use:   "restart",
	Short: "Restart the qfex daemon",
	RunE:  runDaemonRestart,
}

// daemonRunCmd is the hidden command that actually runs the daemon process.
var daemonRunCmd = &cobra.Command{
	Use:    "run",
	Short:  "Run the daemon in the foreground (internal use)",
	Hidden: true,
	RunE:   runDaemonForeground,
}

func init() {
	rootCmd.AddCommand(daemonCmd)
	daemonCmd.AddCommand(daemonStartCmd)
	daemonCmd.AddCommand(daemonStopCmd)
	daemonCmd.AddCommand(daemonStatusCmd)
	daemonCmd.AddCommand(daemonRestartCmd)
	daemonCmd.AddCommand(daemonRunCmd)
}

func runDaemonStart(cmd *cobra.Command, args []string) error {
	pid, err := startDaemon()
	if err != nil {
		return err
	}
	if cfg.HasCredentials() {
		if err := waitForTrade(cmd.Context()); err != nil {
			return err
		}
	}
	if pid == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), `{"status":"already_running"}`)
	} else {
		fmt.Fprintf(cmd.OutOrStdout(), `{"status":"started","pid":%d,"log":%q}`+"\n", pid, config.LogPath())
	}
	return nil
}

func startDaemon() (int, error) {
	if daemonIsRunning() {
		return 0, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("finding executable: %w", err)
	}

	logFile, err := openDaemonLog(config.LogPath())
	if err != nil {
		return 0, fmt.Errorf("opening log file: %w", err)
	}
	defer logFile.Close()

	proc := exec.Command(exe, "daemon", "run")
	proc.Stdin = nil
	proc.Stdout = logFile
	proc.Stderr = logFile
	proc.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := proc.Start(); err != nil {
		return 0, fmt.Errorf("starting daemon: %w", err)
	}

	// Wait for the daemon socket to be ready
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		if cli.IsRunning() {
			break
		}
	}
	if !cli.IsRunning() {
		return 0, fmt.Errorf("daemon did not start in time; check %s", config.LogPath())
	}

	return proc.Process.Pid, nil
}

func daemonStatus(ctx context.Context) (protocol.Status, error) {
	var status protocol.Status
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	resp, err := cli.Send(ctx, protocol.CmdStatus, nil)
	if err != nil {
		return status, err
	}
	if !resp.OK {
		return status, fmt.Errorf("daemon status failed: %s", resp.Error)
	}
	err = json.Unmarshal(resp.Data, &status)
	return status, err
}

func sameSession(status protocol.Status) bool {
	return status.Env == cfg.Environment() && status.Account == cfg.Account() && status.LoginID == cfg.LoginID
}

func waitForTrade(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for {
		status, err := daemonStatus(ctx)
		if err != nil {
			return err
		}
		if !sameSession(status) {
			return fmt.Errorf("daemon does not match the current login or account, run 'qfex daemon restart'")
		}
		if status.TradeAuthed {
			return nil
		}
		if status.AuthRejected {
			return fmt.Errorf("trade authentication rejected, check your account and run 'qfex login'")
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("trade authentication timed out, check 'qfex auth status' and %s", config.LogPath())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func runDaemonStop(cmd *cobra.Command, args []string) error {
	pid, err := stopDaemon(cmd.Context())
	if err != nil {
		return err
	}
	if pid == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), `{"status":"not_running"}`)
	} else {
		fmt.Fprintf(cmd.OutOrStdout(), `{"status":"stopped","pid":%d}`+"\n", pid)
	}
	return nil
}

func stopDaemon(ctx context.Context) (int, error) {
	if !daemonIsRunning() {
		return 0, nil
	}
	status, err := daemonStatus(ctx)
	if err != nil {
		return 0, err
	}
	pid := status.PID
	if pid == 0 {
		// Daemons from earlier releases only published their PID on disk.
		data, err := os.ReadFile(config.PIDPath())
		if err != nil {
			return 0, fmt.Errorf("reading daemon PID: %w", err)
		}
		pid, err = strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			return 0, fmt.Errorf("invalid daemon PID: %w", err)
		}
	}
	if pid <= 1 || pid == os.Getpid() {
		return 0, fmt.Errorf("invalid daemon PID")
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return 0, err
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil {
		return 0, err
	}
	for range 30 {
		time.Sleep(100 * time.Millisecond)
		if !daemonIsRunning() {
			return pid, nil
		}
	}
	return 0, fmt.Errorf("daemon (pid %d) still running after shutdown request", pid)
}

func runDaemonStatus(cmd *cobra.Command, args []string) error {
	if !cli.IsRunning() {
		fmt.Println(`{"running": false}`)
		return nil
	}
	sendAndPrint("status", nil)
	return nil
}

func runDaemonRestart(cmd *cobra.Command, args []string) error {
	if _, err := stopDaemon(cmd.Context()); err != nil {
		return err
	}
	return runDaemonStart(cmd, args)
}

func restartDaemonIfRunning(cmd *cobra.Command) error {
	if !daemonIsRunning() {
		return nil
	}
	quiet := &cobra.Command{}
	quiet.SetContext(cmd.Context())
	quiet.SetOut(io.Discard)
	return daemonRestart(quiet, nil)
}

func runDaemonForeground(cmd *cobra.Command, args []string) error {
	d := daemon.New(cfg, config.SocketPath())
	ctx := context.Background()
	return d.Run(ctx)
}

func openDaemonLog(path string) (*os.File, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Chmod(0600); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}
