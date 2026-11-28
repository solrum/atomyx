package cli

import "io"

// PrintMcpConfigHelp writes the usage of the mcp-config command to w.
// This text is user-facing help output, so its wording and layout are a
// stable contract that must not change without deliberate intent.
func PrintMcpConfigHelp(w io.Writer) {
	_, _ = io.WriteString(w, `atomyx mcp-config [--devices auto|<ios|android>:<id>,...] [--client claude-code|cursor] [--dir <path>] [--print]
  Write one MCP server entry per device into an MCP client's
  configuration file. Each entry starts atomyx-mcp bound to one device,
  so several agents can drive several devices at once. Entries are
  named atomyx-<platform>-<short id>. Servers of other names and keys
  outside the server table are kept, and an entry for the same device
  is replaced. The command only writes configuration. It starts
  nothing.

  --devices <list>   auto (default) uses the ready devices that
                     atomyx devices lists. Otherwise a comma separated
                     list of <ios|android>:<id>
  --client <name>    claude-code (default) writes .mcp.json,
                     cursor writes .cursor/mcp.json
  --dir <path>       Project directory that holds the client file
                     (defaults to the current directory)
  --print            Write the entries as a JSON document to standard
                     output instead of changing a file
  --help, -h         Show this message

The file holds the full device ids, so keep it out of version control.
`)
}
