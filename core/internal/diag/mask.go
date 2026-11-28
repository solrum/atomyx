package diag

import "strings"

const (
	// maskedTailLen is how many trailing characters of an identifier
	// MaskTail keeps, enough to tell two of the user's own devices or
	// teams apart without revealing the identifier.
	maskedTailLen = 4

	// maskFill replaces the hidden part of a masked identifier.
	maskFill = "****"
)

// MaskTail hides an identifier that must not appear in shared output,
// such as a device serial, a device UDID or a signing team id. It keeps
// the last four characters so the user can still recognize which one is
// meant. An identifier of four characters or fewer is hidden entirely,
// because showing its tail would show all of it.
func MaskTail(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if len(id) <= maskedTailLen {
		return maskFill
	}
	return maskFill + id[len(id)-maskedTailLen:]
}
