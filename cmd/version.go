package cmd

import "runtime/debug"

// version is set at release time with -ldflags "-X .../cmd.version=v1.2.3".
// Builds from `go install module@version` fall back to the module version.
var version = ""

func resolveVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "dev"
}
