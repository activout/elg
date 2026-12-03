package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDatabaseCommandsUseSDKEndpoints(t *testing.T) {
	for _, tc := range []struct {
		args []string
		path string
		body map[string]any
	}{
		{[]string{"database", "list"}, "/database/list", nil},
		{[]string{"database", "plans"}, "/database/listplans", nil},
		{[]string{"dbaas", "engines"}, "/database/listengines", nil},
		{[]string{"database", "get", "db1"}, "/database/details/id/db1", nil},
		{[]string{"database", "connection", "db1", "--show-secrets"}, "/database/connectiondetails/id/db1", nil},
		{[]string{"database", "cost", "--plan", "p1"}, "/database/estimatedcost", map[string]any{"plankey": "p1"}},
		{[]string{"database", "cost", "--plan", "p1", "--instance", "db1"}, "/database/estimatedcost", map[string]any{"plankey": "p1", "databaseid": "db1"}},
		{[]string{"database", "create", "--name", "main", "--engine", "mysql", "--engine-version", "8.0", "--plan", "p1", "--datacenter", "dc-fbg1", "--allow", "192.0.2.1"}, "/database/create", map[string]any{"name": "main", "engine": "mysql", "engineversion": "8.0", "plankey": "p1", "datacenterkey": "dc-fbg1"}},
		{[]string{"database", "allowlist", "db1", "--allow", "192.0.2.1,192.0.2.0/24"}, "/database/updateallowlist", map[string]any{"id": "db1"}},
		{[]string{"database", "delete", "db1", "--yes"}, "/database/delete", map[string]any{"id": "db1"}},
		{[]string{"database", "db", "create", "db1", "--name", "app"}, "/database/createdatabase", map[string]any{"instanceid": "db1", "name": "app"}},
		{[]string{"database", "db", "delete", "d1", "--yes"}, "/database/deletedatabase", map[string]any{"databaseid": "d1"}},
		{[]string{"database", "user", "create", "db1", "--name", "app", "--show-secrets"}, "/database/createuser", map[string]any{"instanceid": "db1", "username": "app"}},
		{[]string{"database", "user", "permissions", "u1", "--grant", "d1=read", "--grant", "d2=WRITE"}, "/database/setuserpermissions", map[string]any{"userid": "u1"}},
		{[]string{"database", "user", "reset-password", "u1", "--yes", "--show-secrets"}, "/database/resetuserpassword", map[string]any{"userid": "u1"}},
		{[]string{"database", "user", "delete", "u1", "--yes"}, "/database/deleteuser", map[string]any{"userid": "u1"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			f := newFixture(t, nil)
			f.success(f.run(tc.args...))
			ex := f.exchanges()
			if len(ex) != 1 || ex[0].path != tc.path {
				t.Fatalf("exchanges %+v, want one to %s", ex, tc.path)
			}
			for k, v := range tc.body {
				if ex[0].body[k] != v {
					t.Fatalf("body[%s] = %v, want %v (body %v)", k, ex[0].body[k], v, ex[0].body)
				}
			}
		})
	}
}

func TestDatabaseShapes(t *testing.T) {
	f := newFixture(t, nil)
	if p := f.success(f.run("database", "plans"))["data"].([]any)[0].(map[string]any); p["plankey"] != "plan-a" {
		t.Fatalf("plan key must be visible as plankey: %v", p)
	}
	if p := f.success(f.run("database", "get", "db1"))["data"].(map[string]any)["plan"].(map[string]any); p["plankey"] != "plan-a" {
		t.Fatalf("instance plan key must be visible as plankey: %v", p)
	}
	f = newFixture(t, nil)
	rows := f.success(f.run("database", "list"))["data"].([]any)
	if rows[0].(map[string]any)["id"] != "db1" {
		t.Fatalf("not sorted by ID: %v", rows)
	}
	f.success(f.run("database", "allowlist", "db1", "--allow", "192.0.2.1,192.0.2.0/24"))
	if got := f.exchanges()[1].body["allowlist"].([]any); len(got) != 2 {
		t.Fatalf("allowlist body %v", got)
	}
	f.success(f.run("database", "allowlist", "db1", "--allow="))
	if got, ok := f.exchanges()[2].body["allowlist"].([]any); !ok || len(got) != 0 {
		t.Fatalf("--allow= must send an empty list, got %v", f.exchanges()[2].body)
	}
	f.success(f.run("database", "user", "permissions", "u1", "--grant", "d1=read"))
	perm := f.exchanges()[3].body["permissions"].([]any)[0].(map[string]any)
	if perm["databaseid"] != "d1" || perm["permission"] != "READ" {
		t.Fatalf("permissions body %v", perm)
	}
}

func TestDatabaseSecrets(t *testing.T) {
	f := newFixture(t, nil)
	// Without a destination, non-interactive secret commands refuse before any request.
	for _, args := range [][]string{
		{"database", "connection", "db1", "--non-interactive"},
		{"database", "user", "create", "db1", "--name", "app", "--non-interactive"},
		{"database", "user", "reset-password", "u1", "--yes", "--non-interactive"},
	} {
		exit, out, err := f.run(args...)
		errorCode(t, exit, out, err, 2, "invalid_input")
	}
	if n := len(f.exchanges()); n != 0 {
		t.Fatalf("%d requests sent without a secret destination", n)
	}
	dir := t.TempDir()
	for i, args := range [][]string{
		{"database", "connection", "db1"},
		{"database", "user", "create", "db1", "--name", "app"},
		{"database", "user", "reset-password", "u1", "--yes"},
	} {
		path := filepath.Join(dir, strings.Repeat("s", i+1))
		_, out, _ := f.run(append(args, "--secret-output-file", path)...)
		if strings.Contains(out, "pw@") || strings.Contains(out, "user secret") {
			t.Fatalf("%v: secret on stdout: %s", args, out)
		}
		b, err := os.ReadFile(path)
		if err != nil || len(b) == 0 {
			t.Fatalf("%v: secret file not written: %v", args, err)
		}
	}
}

func TestDatabaseValidationConfirmationAndDryRun(t *testing.T) {
	f := newFixture(t, nil)
	for _, args := range [][]string{
		{"database", "get", "../x"},
		{"database", "create", "--name", " ", "--engine", "mysql", "--engine-version", "8.0", "--plan", "p1", "--datacenter", "dc-fbg1"},
		{"database", "create", "--name", "main"},
		{"database", "cost", "--plan", " "},
		{"database", "cost", "--plan", "p1", "--instance", "a/b"},
		{"database", "allowlist", "db1"},
		{"database", "db", "create", "db1", "--name", ""},
		{"database", "user", "create", "db1", "--name", " ", "--show-secrets"},
		{"database", "user", "permissions", "u1", "--grant", "d1"},
		{"database", "user", "permissions", "u1", "--grant", "d/1=READ"},
	} {
		exit, out, err := f.run(args...)
		errorCode(t, exit, out, err, 2, "invalid_input")
	}
	for _, args := range [][]string{
		{"database", "delete", "db1"},
		{"database", "db", "delete", "d1"},
		{"database", "user", "delete", "u1"},
		{"database", "user", "reset-password", "u1", "--show-secrets"},
	} {
		exit, out, err := f.run(append(args, "--non-interactive")...)
		errorCode(t, exit, out, err, 8, "confirmation_required")
	}
	for _, args := range [][]string{
		{"database", "create", "--name", "main", "--engine", "mysql", "--engine-version", "8.0", "--plan", "p1", "--datacenter", "dc-fbg1", "--dry-run"},
		{"database", "allowlist", "db1", "--allow", "192.0.2.1", "--dry-run"},
		{"database", "delete", "db1", "--dry-run"},
		{"database", "db", "create", "db1", "--name", "app", "--dry-run"},
		{"database", "db", "delete", "d1", "--dry-run"},
		{"database", "user", "create", "db1", "--name", "app", "--dry-run"},
		{"database", "user", "permissions", "u1", "--grant", "d1=READ", "--dry-run"},
		{"database", "user", "reset-password", "u1", "--dry-run"},
		{"database", "user", "delete", "u1", "--dry-run"},
	} {
		v := f.success(f.run(args...))
		if v["data"].(map[string]any)["dry_run"] != true {
			t.Fatalf("%v: not a dry-run plan", args)
		}
	}
	if n := len(f.exchanges()); n != 0 {
		t.Fatalf("%d requests sent; validation, confirmation and dry-run must not reach the API", n)
	}
}
