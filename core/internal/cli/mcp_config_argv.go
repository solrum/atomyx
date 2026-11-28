package cli

import (
	"strings"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/mcpconfig"
)

// mcpConfigFlags lists every flag the mcp-config command accepts, in
// the order shown in the "Valid flags: ..." error message.
var mcpConfigFlags = []flagDef{
	{"--devices", flagValue},
	{"--client", flagValue},
	{"--dir", flagValue},
	{"--print", flagBoolean},
	{"--help", flagBoolean},
	{"-h", flagBoolean},
}

// devicesAuto is the --devices value that selects every ready device
// the device scan finds.
const devicesAuto = "auto"

// mcpConfigOptions is the validated argv of the mcp-config command.
type mcpConfigOptions struct {
	Client mcpconfig.Client
	// Auto is set when --devices is "auto", and Targets is then empty.
	Auto    bool
	Targets []mcpconfig.Target
	// Dir is the project directory the client file lives under. Empty
	// means the current directory.
	Dir   string
	Print bool
	Help  bool
}

// parseMcpConfigArgv parses the tokens after "mcp-config". --devices
// defaults to auto and --client to claude-code. An explicit device list
// is comma separated, each item written <platform>:<id>. It returns a
// non-nil *ArgvError for an unknown flag, a client that is not
// supported, or a device item that does not name an ios or android
// platform and an id.
func parseMcpConfigArgv(args []string) (mcpConfigOptions, error) {
	flags, help, err := parseModuleFlags(args, "mcp-config", mcpConfigFlags)
	if err != nil {
		return mcpConfigOptions{}, err
	}
	opts := mcpConfigOptions{Client: mcpconfig.ClientClaudeCode, Auto: true, Help: help}
	if help {
		return opts, nil
	}
	if v, ok := flagString(flags, "--client"); ok {
		opts.Client = mcpconfig.Client(v)
		if !opts.Client.Valid() {
			return mcpConfigOptions{}, newArgvError("Flag %q takes claude-code or cursor, got %q.", "--client", v)
		}
	}
	if v, ok := flagString(flags, "--devices"); ok && v != devicesAuto {
		targets, err := parseDeviceTargets(v)
		if err != nil {
			return mcpConfigOptions{}, err
		}
		opts.Auto, opts.Targets = false, targets
	}
	opts.Dir, _ = flagString(flags, "--dir")
	opts.Print = flagBool(flags, "--print")
	return opts, nil
}

func parseDeviceTargets(list string) ([]mcpconfig.Target, error) {
	var targets []mcpconfig.Target
	for _, item := range strings.Split(list, ",") {
		platform, id, ok := strings.Cut(item, ":")
		if !ok || id == "" || (platform != string(device.PlatformIOS) && platform != string(device.PlatformAndroid)) {
			return nil, newArgvError("Flag %q takes auto or a comma separated list of <ios|android>:<id>, got %q.", "--devices", item)
		}
		targets = append(targets, mcpconfig.Target{Platform: platform, ID: id})
	}
	return targets, nil
}
