package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/mcpconfig"
)

// mcpBinaryName is the MCP server binary that ships next to atomyx.
const mcpBinaryName = "atomyx-mcp"

// ExecuteMcpConfig runs the mcp-config command: it writes, or with
// --print prints, one MCP server entry per device, each starting
// atomyx-mcp bound to that device. It only writes configuration. It
// never starts a server or an agent.
func ExecuteMcpConfig(ctx context.Context, deps Deps, args []string) int {
	opts, err := parseMcpConfigArgv(args)
	if err != nil {
		var argvErr *ArgvError
		if !errors.As(err, &argvErr) {
			_, _ = fmt.Fprintf(deps.stderr(), "error: %s\n", err)
			return 2
		}
		_, _ = fmt.Fprintf(deps.stderr(), "error: %s\n\n", argvErr.Message)
		PrintMcpConfigHelp(deps.stderr())
		return 2
	}
	if opts.Help {
		PrintMcpConfigHelp(deps.stdout())
		return 0
	}
	if err := runMcpConfig(ctx, deps, opts); err != nil {
		return reportUncaught(ctx, deps.stderr(), deps.Debug, err)
	}
	return 0
}

func runMcpConfig(ctx context.Context, deps Deps, opts mcpConfigOptions) error {
	command, err := resolveMcpBinary(deps.Invoked, deps.PathEnv, deps.Executable)
	if err != nil {
		return err
	}
	targets := opts.Targets
	if opts.Auto {
		if targets, err = scanMcpTargets(ctx, deps); err != nil {
			return err
		}
	}
	servers, err := mcpconfig.Servers(opts.Client, command, targets)
	if err != nil {
		return err
	}
	if opts.Print {
		document, err := mcpconfig.Document(servers)
		if err != nil {
			return err
		}
		_, err = deps.stdout().Write(document)
		return err
	}
	dir := opts.Dir
	if dir == "" {
		if dir, err = os.Getwd(); err != nil {
			return err
		}
	}
	path := filepath.Join(dir, filepath.FromSlash(opts.Client.RelativePath()))
	if err := mergeMcpConfigFile(path, servers); err != nil {
		return err
	}
	printMcpConfigSummary(deps.stdout(), path, servers)
	return nil
}

// scanMcpTargets lists the ready devices of the same scan atomyx
// devices runs. An Android device that is offline or unauthorized is
// skipped, because a server bound to it could not drive anything.
// Scan warnings go to stderr so they never corrupt a --print document.
func scanMcpTargets(ctx context.Context, deps Deps) ([]mcpconfig.Target, error) {
	report := device.ScanWithReport(ctx, deps.Probe)
	for _, warning := range report.Warnings("") {
		_, _ = fmt.Fprintf(deps.stderr(), "warning: %s\n", warning)
	}
	var targets []mcpconfig.Target
	for _, d := range report.Devices {
		if d.State == device.StateOnline {
			targets = append(targets, mcpconfig.Target{Platform: string(d.Platform), ID: d.ID})
		}
	}
	if len(targets) == 0 {
		return nil, diag.New(
			diag.CodeDeviceNotFound,
			"no ready device was found",
			"Run `atomyx devices` to see what is reachable, boot a simulator or emulator or connect a device, or name devices with --devices <ios|android>:<id>.",
			nil,
		)
	}
	return targets, nil
}

// resolveMcpBinary returns the absolute path of the atomyx-mcp binary
// that sits next to the running atomyx binary. A client starts the
// server from its own working directory, so the path must be absolute.
//
// The directories are tried in this order, and the first one that holds
// atomyx-mcp wins:
//
//   - the directory the binary was invoked from, found without
//     resolving symlinks, because a package manager links both binaries
//     into one stable directory while the symlink target is a versioned
//     path that disappears on upgrade
//   - the directory the operating system reports for the running binary
//   - the directory of that binary after resolving symlinks
func resolveMcpBinary(invoked, pathEnv, executable string) (string, error) {
	var dirs []string
	if path := invokedPath(invoked, pathEnv); path != "" {
		dirs = append(dirs, filepath.Dir(path))
	}
	if executable != "" {
		dirs = append(dirs, filepath.Dir(executable))
		if real, err := filepath.EvalSymlinks(executable); err == nil {
			dirs = append(dirs, filepath.Dir(real))
		}
	}
	for _, dir := range dirs {
		candidate := filepath.Join(dir, mcpBinaryName)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return filepath.Abs(candidate)
		}
	}
	return "", diag.New(
		diag.CodeInvalidArgument,
		"the atomyx-mcp binary was not found next to the atomyx binary",
		"Build both binaries with `make -C core build`, or install them in the same directory, then run the command again.",
		nil,
	)
}

// invokedPath turns the name the process was started with into an
// absolute path without resolving symlinks. A bare name is searched in
// pathEnv, the way a shell would. It returns an empty string when the
// name cannot be located.
func invokedPath(invoked, pathEnv string) string {
	if invoked == "" {
		return ""
	}
	if strings.ContainsRune(invoked, filepath.Separator) {
		abs, err := filepath.Abs(invoked)
		if err != nil {
			return ""
		}
		return abs
	}
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, invoked)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode().Perm()&0o111 != 0 {
			abs, err := filepath.Abs(candidate)
			if err != nil {
				return ""
			}
			return abs
		}
	}
	return ""
}

// mergeMcpConfigFile merges servers into the client file at path and
// replaces it atomically, so a failure never leaves a half-written
// file. A missing file is created along with its parent directory. A
// file that cannot be merged is left untouched.
func mergeMcpConfigFile(path string, servers []mcpconfig.Server) error {
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	merged, err := mcpconfig.Merge(existing, servers)
	if err != nil {
		code, message, remedy := diag.Describe(err)
		return diag.New(code, path+": "+message, remedy, err)
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".atomyx-mcp-config-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(merged); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func printMcpConfigSummary(w io.Writer, path string, servers []mcpconfig.Server) {
	_, _ = fmt.Fprintf(w, "Atomyx: wrote %d MCP server entries to %s\n", len(servers), path)
	for _, s := range servers {
		_, _ = fmt.Fprintf(w, "  %s\n", s.Name)
	}
}
