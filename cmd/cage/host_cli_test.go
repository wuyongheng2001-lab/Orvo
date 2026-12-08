package main

import (
	"slices"
	"testing"
)

func TestAgentArgumentRouting(t *testing.T) {
	for _, args := range [][]string{{"codex", "resume"}, {"codex", "--", "login", ""}, {"opencode"}, {"vibe"}, {"pi"}, {"start"}, {"agent", "call", "status"}, {"--debug", "hostagent", "--pidfile", "x"}} {
		got, named, err := cageArgs(args)
		if err != nil || named || !slices.Equal(got, args) {
			t.Fatalf("%q: %q %v %v", args, got, named, err)
		}
	}
	for _, args := range [][]string{{"sarah", "-p", "hi"}, {"工作", "mcp"}, {"-p", "hi"}, {"review my changes"}, {"", "hello"}, {"auto", "--help"}} {
		if _, named, err := cageArgs(args); err == nil || named {
			t.Fatalf("unknown command entered account router: %q", args)
		}
	}
}
