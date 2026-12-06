package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

// Never touch the developer's real keychain.
func TestMain(m *testing.M) {
	keyring.MockInit()
	os.Exit(m.Run())
}

func TestAuthLoginKeychainAndPrecedence(t *testing.T) {
	f := newFixture(t, nil)
	path := filepath.Join(t.TempDir(), "config.json")
	run := func(env map[string]string, input string, args ...string) (int, string, string) {
		var out, err bytes.Buffer
		a := newApp(strings.NewReader(input), &out, &err, BuildInfo{Version: "test"})
		a.testBaseURL = f.server.URL
		a.getenv = func(k string) string { return env[k] }
		return a.execute(context.Background(), append(args, "--config", path, "--json")), out.String(), err.String()
	}
	ok := func(exit int, out, err string) map[string]any { return success(t, exit, out, err) }
	none := map[string]string{}
	exit, out, err := run(none, "", "server", "list")
	errorCode(t, exit, out, err, 2, "invalid_input")
	if !strings.Contains(err, "elg auth login") {
		t.Fatal("missing login hint: " + err)
	}
	exit, out, err = run(none, "fixture-secret\n", "auth", "login")
	errorCode(t, exit, out, err, 2, "invalid_input") // piped login needs --project
	ok(run(none, "fixture-secret\n", "auth", "login", "--project", "CLkey"))
	if v, _ := keyring.Get("elg", "default"); v != "fixture-secret" {
		t.Fatal("key not stored")
	}
	v := ok(run(none, "", "server", "list"))
	if v["meta"].(map[string]any)["project"] != "CLkey" {
		t.Fatal("login did not save a default profile")
	}
	v = ok(run(none, "", "auth", "status"))
	if v["data"].(map[string]any)["key_source"] != "os keychain" {
		t.Fatal("wrong source")
	}
	v = ok(run(map[string]string{"ELG_API_KEY": "fixture-secret"}, "", "auth", "status"))
	if v["data"].(map[string]any)["key_source"] != "environment ELG_API_KEY" {
		t.Fatal("environment must win")
	}
	ok(run(none, "", "auth", "logout"))
	exit, out, err = run(none, "", "server", "list")
	errorCode(t, exit, out, err, 2, "invalid_input")
}
