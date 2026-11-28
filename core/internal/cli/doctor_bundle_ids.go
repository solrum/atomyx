package cli

import (
	"encoding/json"
	"path"
	"regexp"
	"sort"
	"strings"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/runfolder"
)

// bundleDevicesFileName is the bundle file that lists the connected
// devices.
const bundleDevicesFileName = "devices.json"

// minDeviceIDLen is the shortest device id the bundle masks by value.
// A shorter value would also match ordinary words in a log.
const minDeviceIDLen = 6

// emulatorIDPrefix starts the serial of an Android emulator, which names
// no physical device, so a bundle keeps it readable.
const emulatorIDPrefix = "emulator-"

// physicalUDID matches the hardware id of a physical iPhone, eight hex
// digits, a hyphen and sixteen hex digits. The legacy forty digit form
// is already caught by the hex token scrub.
var physicalUDID = regexp.MustCompile(`\b[0-9A-Fa-f]{8}-[0-9A-Fa-f]{16}\b`)

// bundleDeviceIDs returns the ids of the devices the bundle names: the
// ones listed in its devices file and the ones recorded in the meta of
// each included run. Emulator serials are left out.
func bundleDeviceIDs(files []bundleFile) []string {
	seen := map[string]bool{}
	var ids []string
	add := func(id string) {
		id = strings.TrimSpace(id)
		if len(id) < minDeviceIDLen || strings.HasPrefix(id, emulatorIDPrefix) || seen[id] {
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	for _, f := range files {
		if f.name == bundleDevicesFileName {
			var devices []bundleDeviceJSON
			if err := json.Unmarshal(f.body, &devices); err == nil {
				for _, d := range devices {
					add(d.ID)
				}
			}
			continue
		}
		if path.Base(f.name) != runfolder.MetaFileName {
			continue
		}
		var meta runfolder.Meta
		if err := json.Unmarshal(f.body, &meta); err != nil {
			continue
		}
		add(meta.DeviceID)
		if meta.Device != nil {
			add(meta.Device.HardwareID)
		}
	}
	return ids
}

// deviceIDMasker hides device serials and UDIDs in bundle text, keeping
// the last four characters of each.
type deviceIDMasker struct {
	replacer *strings.Replacer
}

// newDeviceIDMasker masks every occurrence of the given ids, longest
// first so an id that contains another is replaced whole, and every
// physical iPhone UDID by its shape.
func newDeviceIDMasker(ids []string) deviceIDMasker {
	sorted := append([]string(nil), ids...)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i]) > len(sorted[j]) })
	pairs := make([]string, 0, len(sorted)*2)
	for _, id := range sorted {
		pairs = append(pairs, id, diag.MaskTail(id))
	}
	return deviceIDMasker{replacer: strings.NewReplacer(pairs...)}
}

// Bytes returns body with every device id masked.
func (m deviceIDMasker) Bytes(body []byte) []byte {
	out := m.replacer.Replace(string(body))
	out = physicalUDID.ReplaceAllStringFunc(out, diag.MaskTail)
	return []byte(out)
}
