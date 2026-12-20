package main

import "testing"

func TestCredentialKeyIsolation(t *testing.T) {
	base, err := credentialKey("local", " http://localhost:8381/etsdb/api/v1/ ", "token", "")
	if err != nil {
		t.Fatal(err)
	}
	normalized, _ := credentialKey("local", "http://localhost:8381", "token", "unused")
	if base != normalized {
		t.Fatal("equivalent token connections must use the same credential")
	}
	for _, args := range [][4]string{
		{"other", "http://localhost:8381", "token", ""},
		{"local", "http://localhost:8382", "token", ""},
		{"local", "https://localhost:8381", "token", ""},
		{"local", "http://localhost:8381", "basic", ""},
	} {
		key, err := credentialKey(args[0], args[1], args[2], args[3])
		if err != nil || key == base {
			t.Fatal("different connections share credentials", args, err)
		}
	}
	one, _ := credentialKey("local", "http://localhost:8381", "basic", "one")
	two, _ := credentialKey("local", "http://localhost:8381", "basic", "two")
	if one == two {
		t.Fatal("different basic accounts share credentials")
	}
	if _, err := credentialKey("local", "http://localhost:8381", "anonymous", ""); err == nil {
		t.Fatal("anonymous connections must not store credentials")
	}
}
