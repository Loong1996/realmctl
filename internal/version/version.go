package version

import (
	"runtime/debug"
	"strings"
)

// Version is the release tag. Release builds replace it with -ldflags.
var Version = "dev"

func Current() string {
	v := strings.TrimSpace(Version)
	if v != "" && v != "dev" {
		return v
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		mod := strings.TrimSpace(info.Main.Version)
		if mod != "" && mod != "(devel)" {
			return mod
		}
	}
	if v == "" {
		return "dev"
	}
	return v
}
