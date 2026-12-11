package goimport

import (
	"os/exec"
	"testing"
)

func TestLoadStd(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	pkgs, err := Load(map[string]string{"strings": "", "crypto/sha256": ""})
	if err != nil {
		t.Fatal(err)
	}
	if pkgs.ByPath["strings"].Scope().Lookup("ToUpper") == nil {
		t.Fatal("no strings.ToUpper")
	}
	if pkgs.ByPath["crypto/sha256"].Scope().Lookup("Sum256") == nil {
		t.Fatal("no sha256.Sum256")
	}
	if len(pkgs.Requires) != 0 {
		t.Fatalf("std requires: %v", pkgs.Requires)
	}
}

func TestSplit(t *testing.T) {
	if p, v := Split("go:github.com/google/uuid@v1.6.0"); p != "github.com/google/uuid" || v != "v1.6.0" {
		t.Fatal(p, v)
	}
	if p, v := Split("go:strings"); p != "strings" || v != "" {
		t.Fatal(p, v)
	}
}
