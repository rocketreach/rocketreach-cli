// Package build reports facts about how this binary was built.
package build

import "runtime/debug"

const devVersion = "dev"

// version is set at build time:
//
//	go build -ldflags "-X github.com/rocketreach/rocketreach-cli/internal/build.version=1.2.3"
//
// GoReleaser sets it for release and snapshot builds (see .goreleaser.yaml).
var version = devVersion

// Version reports the CLI's version: the build-time value if one was injected,
// else the module version Go recorded (set by `go install …@vX.Y.Z`), else "dev".
func Version() string {
	info, ok := debug.ReadBuildInfo()
	return resolveVersion(version, info, ok)
}

func resolveVersion(injected string, info *debug.BuildInfo, ok bool) string {
	if injected != devVersion {
		return injected
	}
	if !ok || info == nil {
		return devVersion
	}
	switch v := info.Main.Version; v {
	case "", "(devel)":
		return devVersion
	default:
		return v
	}
}
