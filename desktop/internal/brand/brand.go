// Package brand is the one place the desktop side takes its product names from.
package brand

const (
	// Name is what people read.
	Name = "Tether Utility"
	// ID is used for directories, the binary and the QR payload type.
	ID = "tether-utility"
	// EnvPrefix starts every environment variable the CLI reads.
	EnvPrefix = "TETHER_"
	// TUNName is the tunnel interface on Linux and Windows. macOS only accepts
	// utunN, so the engine picks the name there.
	TUNName = "tether0"
	// LinuxTable and LinuxRules number the engine's routing table and rules on
	// Linux: LinuxRules is the first of LinuxRuleCount. sing-box has defaults,
	// but with numbers of our own we can tell what is ours to clean up.
	LinuxTable     = 7265
	LinuxRules     = 7265
	LinuxRuleCount = 20
)
