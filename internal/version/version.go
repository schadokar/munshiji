// Package version holds the app version (C-10).
package version

import "runtime/debug"

// Version is set at build time: -ldflags "-X .../internal/version.Version=v1.2.3".
var Version = "dev"

// Info returns the version plus the VCS commit and time recorded by the Go toolchain.
func Info() string {
	s := Version
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return s
	}
	for _, kv := range bi.Settings {
		switch kv.Key {
		case "vcs.revision":
			if len(kv.Value) > 12 {
				kv.Value = kv.Value[:12]
			}
			s += " commit=" + kv.Value
		case "vcs.time":
			s += " built=" + kv.Value
		}
	}
	return s
}
