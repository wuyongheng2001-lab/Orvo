package agents

import (
	"reflect"
	"testing"
)

func TestLaunchCommands(t *testing.T) {
	for _, a := range List() {
		if a.Command == "" {
			if _, err := Argv(a.ID, false); err == nil {
				t.Fatal("desktop app became a CLI", a.ID)
			}
			continue
		}
		args, err := Argv(a.ID, false)
		if err != nil || !reflect.DeepEqual(args, []string{a.Command}) {
			t.Fatalf("%s: %v %v", a.ID, args, err)
		}
	}
	args, err := Argv("", true)
	if err != nil || !reflect.DeepEqual(args, []string{"codex", "login", "--device-auth"}) {
		t.Fatalf("default login: %v %v", args, err)
	}
	for _, id := range []string{"unknown", "codex; touch /tmp/injected", "../codex", "CODEX"} {
		if _, err := Argv(id, false); err == nil {
			t.Fatalf("accepted %q", id)
		}
	}
	if _, err := Argv("pi", true); err == nil {
		t.Fatal("invented a login protocol")
	}
}
