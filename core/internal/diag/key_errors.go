package diag

import "fmt"

// NewKeyUnsupported builds the CodeKeyUnsupported error for a key the
// device cannot perform. supported describes what the device accepts
// and is included in the remedy.
func NewKeyUnsupported(key, supported string) error {
	return New(
		CodeKeyUnsupported,
		fmt.Sprintf("the key %q is not supported on this device", key),
		fmt.Sprintf("Press one of: %s. For any other control, tap it on screen.", supported),
		nil,
	)
}
