// Package version reports which build of inktrace is running.
package version

import "runtime/debug"

// String returns the version Go stamped into the binary, or "dev" without one.
func String() string {
	return from(debug.ReadBuildInfo())
}

func from(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return info.Main.Version
}
