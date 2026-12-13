package main

import (
	"bufio"
	"context"
	"fmt"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/composition"
	"infradesktop/internal/modules/foundation"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type cliOptions struct {
	runtimeDir      string
	sessionDir      string
	clientStateDir  string
	roleFilter      string
	groupFilter     string
	since           string
	kindFilter      string
	categoryFilter  string
	provider        string
	model           string
	mcpBinary       string
	problemsOnly    bool
	jsonOut         bool
	raw             bool
	golden          bool
	network         bool
	smokeOutput     string
	relayEvidence   string
	rawAllowed      bool
	followCollector bool
	args            []string
	passwordReader  func() (string, error)
	stdout          io.Writer
	stderr          io.Writer
}

func main() {
	if os.Getuid() == 0 {
		fmt.Fprintln(os.Stderr, "infranet-inspect requires a non-root technician UID")
		os.Exit(1)
	}
	opts, err := parseCLIArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(2)
	}
	opts.stdout = os.Stdout
	opts.stderr = os.Stderr
	opts.rawAllowed = isCharDevice(os.Stdout)
	code := runCLI(context.Background(), uint32(os.Getuid()), opts)
	if code != 0 {
		os.Exit(code)
	}
}

func isCharDevice(f *os.File) bool {
	if f == nil {
		return false
	}
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeCharDevice != 0
}

func parseCLIArgs(rawArgs []string) (cliOptions, error) {
	opts := cliOptions{
		runtimeDir:      composition.RuntimePath(),
		sessionDir:      os.Getenv("XDG_RUNTIME_DIR"),
		clientStateDir:  composition.ClientStatePath(),
		since:           "",
		followCollector: true,
	}
	for i := 0; i < len(rawArgs); i++ {
		arg := rawArgs[i]
		if !strings.HasPrefix(arg, "-") {
			opts.args = append(opts.args, arg)
			continue
		}
		next, err := consumeCLIFlag(&opts, rawArgs, i)
		if err != nil {
			return opts, err
		}
		i = next
	}
	return opts, nil
}

func consumeCLIFlag(opts *cliOptions, args []string, i int) (int, error) {
	flag := args[i]
	val := ""
	hasEq := false
	if k, v, ok := strings.Cut(flag, "="); ok {
		flag, val, hasEq = k, v, true
	}
	needVal := func() (string, int, error) {
		if hasEq {
			return val, i, nil
		}
		if i+1 >= len(args) {
			return "", i, fmt.Errorf("missing value for %s", flag)
		}
		return args[i+1], i + 1, nil
	}
	switch flag {
	case "--local":
		opts.followCollector = false
		return i, nil
	case "--json", "-json":
		opts.jsonOut = true
		return i, nil
	case "--raw", "-raw":
		opts.raw = true
		return i, nil
	case "--golden", "-golden":
		opts.golden = true
		return i, nil
	case "--network":
		opts.network = true
		return i, nil
	case "--problems", "-problems":
		opts.problemsOnly = true
		return i, nil
	case "--password", "-password", "-p":
		return i, fmt.Errorf("password flag is forbidden; use interactive terminal prompt")
	default:
		return consumeCLIValueFlag(opts, flag, needVal)
	}
}

func consumeCLIValueFlag(
	opts *cliOptions, flag string, needVal func() (string, int, error),
) (int, error) {
	v, next, err := needVal()
	if err != nil {
		return next, err
	}
	switch flag {
	case "--runtime", "-runtime":
		opts.runtimeDir = v
	case "--session-dir", "-session-dir":
		opts.sessionDir = v
	case "--client-state", "-client-state":
		opts.clientStateDir = v
	case "--role", "-role":
		opts.roleFilter = v
	case "--group", "-group":
		opts.groupFilter = v
	case "--since", "-since":
		opts.since = v
	case "--kind", "-kind":
		opts.kindFilter = v
	case "--category", "-category":
		opts.categoryFilter = v
	case "--output":
		opts.smokeOutput = v
	case "--relay-evidence":
		opts.relayEvidence = v
	case "--provider":
		opts.provider = v
	case "--model":
		opts.model = v
	case "--mcp-bin":
		opts.mcpBinary = v
	default:
		return next, fmt.Errorf("unknown flag: %s", flag)
	}
	return next, nil
}

func runCLI(ctx context.Context, uid uint32, opts cliOptions) int {
	if !validateCLIOptions(opts) {
		return 2
	}
	open := ipc.NewInspectClient
	if opts.followCollector {
		open = ipc.NewDesktopInspectClient
	}
	client := open(opts.runtimeDir, opts.sessionDir, opts.clientStateDir, uid)
	defer client.Close()
	cmd := opts.args[0]
	rest := opts.args[1:]
	switch cmd {
	case "db-stats":
		return runDBStatsCmd(ctx, client, rest, opts)
	case "status":
		return runStatusCmd(ctx, client, opts)
	case "login":
		if client.UsesCollector() {
			fmt.Fprintln(opts.stderr, "No modo coletor, use Manter sessão ao entrar no aplicativo.")
			return 1
		}
		return runLoginCmd(ctx, client, rest, opts)
	case "logout":
		return runLogoutCmd(ctx, client, opts)
	case "devices":
		return runDevicesCmd(ctx, client, opts)
	case "device":
		return runDeviceCmd(ctx, client, rest, opts)
	case "conns":
		return runConnsCmd(ctx, client, opts)
	case "events":
		return runEventsCmd(ctx, client, rest, opts)
	case "log":
		return runLogCmd(ctx, client, rest, opts)
	case "read":
		return runReadCmd(ctx, client, rest, opts)
	case "ask":
		return runAskCmd(ctx, client, rest, opts)
	default:
		return runDiagnosticCmd(ctx, client, cmd, rest, opts)
	}
}

func validateCLIOptions(opts cliOptions) bool {
	if opts.raw && !opts.rawAllowed {
		fmt.Fprintln(opts.stderr, "--raw is only allowed on an interactive terminal, never to a log file")
		return false
	}
	if len(opts.args) == 0 {
		fmt.Fprintln(opts.stderr, "usage: infranet-inspect <status|login|logout|devices|device|conns|events|log|read|db-stats|"+
			"probe|exec|ssh|view|smoke|atlas-preview> [flags]")
		return false
	}
	if opts.raw && opts.args[0] == "log" {
		fmt.Fprintln(opts.stderr, "--raw is not allowed with 'log'; log output is always masked")
		return false
	}
	if opts.golden && opts.args[0] != "read" && opts.args[0] != "probe" {
		fmt.Fprintln(opts.stderr, "--golden is supported with read <AP> radio and probe <eq> <sonda>")
		return false
	}
	return validateDiagnosticOptions(opts)
}

func runStatusCmd(ctx context.Context, client *ipc.InspectClient, opts cliOptions) int {
	st, code := client.Status(ctx)
	if code != foundation.OK {
		return printError(opts, code, "status failed")
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, st)
	}
	fmt.Fprintf(opts.stdout, "service=%s version=%s company=%s (%s) vault=%t authenticated=%t\n",
		st.Service, st.Version, emptyDash(st.CompanyName), emptyDash(st.CompanyID), st.VaultAvailable, st.Authenticated)
	return 0
}

func runLoginCmd(ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions) int {
	if len(args) > 0 {
		fmt.Fprintln(opts.stderr, "login does not accept password arguments; type password at the prompt")
		return 2
	}
	for _, env := range []string{"INFRANET_PASSWORD", "INFRADESKTOP_PASSWORD", "INSPECT_PASSWORD"} {
		if os.Getenv(env) != "" {
			fmt.Fprintf(opts.stderr, "password environment variable %s is forbidden\n", env)
			return 2
		}
	}
	reader := opts.passwordReader
	if reader == nil {
		reader = func() (string, error) { return readTerminalPassword(opts.stderr) }
	}
	pw, err := reader()
	if err != nil {
		fmt.Fprintf(opts.stderr, "cannot read terminal password: %v\n", err)
		return 1
	}
	code := client.Login(ctx, pw)
	pw = ""
	if code != foundation.OK {
		return printError(opts, code, "login failed")
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, map[string]any{"code": foundation.OK, "authenticated": true})
	}
	fmt.Fprintln(opts.stdout, "login OK")
	return 0
}

func readTerminalPassword(promptOut io.Writer) (string, error) {
	fd := int(os.Stdin.Fd())
	old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return "", fmt.Errorf("stdin is not a terminal")
	}
	fmt.Fprint(promptOut, "Password: ")
	noEcho := *old
	noEcho.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &noEcho); err != nil {
		return "", err
	}
	defer func() {
		// ignored: best-effort restore of terminal echo.
		_ = unix.IoctlSetTermios(fd, unix.TCSETS, old)
		fmt.Fprintln(promptOut)
	}()
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func runLogoutCmd(ctx context.Context, client *ipc.InspectClient, opts cliOptions) int {
	code := client.Logout(ctx)
	if code != foundation.OK {
		return printError(opts, code, "logout failed")
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, map[string]any{"code": foundation.OK, "authenticated": false})
	}
	fmt.Fprintln(opts.stdout, "logout OK")
	return 0
}

func parseSinceDuration(raw string) (time.Duration, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 24 * time.Hour, nil
	}
	if strings.HasSuffix(s, "d") {
		days, err := strconv.Atoi(strings.TrimSuffix(s, "d"))
		if err != nil || days <= 0 {
			return 0, fmt.Errorf("invalid duration: %s", raw)
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid duration: %s", raw)
	}
	return d, nil
}
