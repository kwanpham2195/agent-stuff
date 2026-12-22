package main

import (
	"runtime/debug"
	"testing"
)

func TestRevisionOf(t *testing.T) {
	t.Parallel()
	for version, want := range map[string]string{
		"v0.0.0-20261222010203-abcdefabcdef":         "abcdefabcdef",
		"v1.2.4-0.20261222010203-abcdefabcdef+dirty": "abcdefabcdef",
		"v1.2.3":  "",
		"(devel)": "",
	} {
		if got := revisionOf(&debug.BuildInfo{Main: debug.Module{Version: version}}); got != want {
			t.Errorf("revisionOf(%s) = %q, want %q", version, got, want)
		}
	}
	info := &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}}}
	if got := revisionOf(info); got != "abc" {
		t.Errorf("vcs.revision = %q", got)
	}
}
