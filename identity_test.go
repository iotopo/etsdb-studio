package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	etsdb "github.com/iotopo/etsdb-clients/go"
)

func TestCapabilitiesFallbackAndErrors(t *testing.T) {
	for _, status := range []int{200, 401, 403, 404, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != apiPrefix+"/capabilities" || r.Header.Get("Authorization") != "Bearer admin" {
					t.Error("incorrect capability request")
				}
				w.WriteHeader(status)
				if status == 200 {
					fmt.Fprint(w, `{"user_management":{"builtin":true},"authentication":{"provider":"builtin","required":true}}`)
				} else {
					fmt.Fprint(w, `{"error":{"message":"unavailable"}}`)
				}
			}))
			defer server.Close()
			result, err := (Service{}).Capabilities(server.URL+apiPrefix, "", "", "admin")
			if status == 200 {
				if err != nil || !result.UserManagement.Builtin {
					t.Fatal(result, err)
				}
			} else if status == 404 {
				if err != nil || result.UserManagement.Builtin {
					t.Fatal(result, err)
				}
			} else if err == nil {
				t.Fatal("capability error was hidden")
			}
		})
	}
}

func TestCapabilitiesAuthenticationState(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response string
		builtin  bool
		provider string
		required *bool
	}{
		{"uninitialized", `{"user_management":{"builtin":true},"authentication":{"provider":"builtin","required":false}}`, true, "builtin", new(false)},
		{"initialized", `{"user_management":{"builtin":true},"authentication":{"provider":"builtin","required":true}}`, true, "builtin", new(true)},
		{"external", `{"user_management":{"builtin":false},"authentication":{"provider":"custom"}}`, false, "custom", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					t.Error("expected anonymous capability request")
				}
				fmt.Fprint(w, tc.response)
			}))
			defer server.Close()
			result, err := (Service{}).Capabilities(server.URL, "", "", "")
			if err != nil || result.UserManagement.Builtin != tc.builtin || result.Authentication.Provider != tc.provider {
				t.Fatal(result, err)
			}
			if tc.required == nil {
				if result.Authentication.Required != nil {
					t.Fatal("external authentication must preserve unknown required state")
				}
			} else if result.Authentication.Required == nil || *result.Authentication.Required != *tc.required {
				t.Fatal("authentication state was lost", result)
			}
		})
	}
}

func TestIdentityClientMigrationRequests(t *testing.T) {
	step := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		step++
		if r.Header.Get("Authorization") != "Bearer admin" {
			t.Error("missing authentication")
		}
		paths := []string{"/auth/me", "/auth/users", "/auth/users/user%2F1", "/auth/users/user%2F1", "/auth/users/user%2F1/grants", "/auth/users/user%2F1/tokens", "/auth/users/user%2F1/tokens", "/auth/users/user%2F1"}
		methods := []string{"GET", "GET", "GET", "PATCH", "PUT", "GET", "POST", "DELETE"}
		if step > len(paths) {
			t.Error("unexpected extra request")
			w.WriteHeader(500)
			return
		}
		if r.URL.EscapedPath() != "/proxy"+apiPrefix+paths[step-1] || r.Method != methods[step-1] {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		switch step {
		case 1:
			fmt.Fprint(w, `{"user":{"id":"user/1","name":"admin"},"token":{"id":"t1","name":"initial"}}`)
		case 2:
			if r.URL.Query().Get("after") != "cursor&next" || r.URL.Query().Get("limit") != "100" {
				t.Error("incorrect pagination")
			}
			fmt.Fprint(w, `{"users":[{"id":"user/1","version":7}],"next":"cursor2"}`)
		case 3:
			fmt.Fprint(w, `{"id":"user/1","version":7}`)
		case 4:
			var body etsdb.UpdateUserRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Version != 7 || body.Disabled == nil || *body.Disabled || body.Description == nil || *body.Description != "" {
				t.Error("lost explicit update fields", err)
			}
			fmt.Fprint(w, `{"id":"user/1","version":8}`)
		case 5:
			var body etsdb.SetUserGrantsRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Version != 8 || len(body.Grants) != 1 || body.Grants[0].Role != "admin" {
				t.Error("invalid grants", err)
			}
			fmt.Fprint(w, `{"id":"user/1","version":9,"grants":[{"role":"admin"}]}`)
		case 6:
			fmt.Fprint(w, `{"tokens":[{"id":"t1","revoked_at":null,"expires_at":null}]}`)
		case 7:
			var body etsdb.CreateUserTokenRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ExpiresAt == nil || body.ExpiresAt.Format("2006-01-02T15:04:05Z07:00") != "2030-01-02T03:04:05+08:00" {
				t.Error("lost expiry", err)
			}
			w.WriteHeader(201)
			fmt.Fprint(w, `{"token":{"id":"t2"},"secret":"one-time"}`)
		case 8:
			var body struct{ Version uint64 }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Version != 9 {
				t.Error("missing deletion version", err)
			}
			w.WriteHeader(204)
		}
	}))
	defer server.Close()
	s := Service{}
	base := " " + server.URL + "/proxy" + apiPrefix + "/ "
	me, err := s.CurrentIdentity(base, "", "", "admin")
	if err != nil || me.User.Name != "admin" || me.Token.Name != "initial" {
		t.Fatal(me, err)
	}
	page, err := s.Users(base, "", "", "admin", "cursor&next")
	if err != nil || len(page.Users) != 1 || page.Next != "cursor2" {
		t.Fatal(page, err)
	}
	user, err := s.User(base, "", "", "admin", "user/1")
	if err != nil || user.Version != 7 {
		t.Fatal(user, err)
	}
	user, err = s.UpdateUser(base, "", "", "admin", user.ID, "admin", "", false, user.Version)
	if err != nil || user.Version != 8 {
		t.Fatal(user, err)
	}
	user, err = s.SetUserGrants(base, "", "", "admin", user.ID, user.Version, []UserGrant{{Role: "admin"}})
	if err != nil || user.Version != 9 {
		t.Fatal(user, err)
	}
	tokens, err := s.UserTokens(base, "", "", "admin", user.ID)
	if err != nil || len(tokens.Tokens) != 1 || tokens.Tokens[0].ExpiresAt != nil {
		t.Fatal(tokens, err)
	}
	created, err := s.CreateUserToken(base, "", "", "admin", user.ID, "app", "2030-01-02T03:04:05+08:00")
	if err != nil || created.Secret != "one-time" {
		t.Fatal("invalid creation result", err)
	}
	if err := s.DeleteUser(base, "", "", "admin", user.ID, user.Version); err != nil {
		t.Fatal(err)
	}
	if step != 8 {
		t.Fatal("missing requests")
	}
}

func TestIdentityClientMigrationErrors(t *testing.T) {
	for _, status := range []int{401, 403, 409, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				fmt.Fprint(w, `{"error":{"code":"identity_error","message":"request denied"}}`)
			}))
			defer server.Close()
			_, err := (Service{}).User(server.URL, "", "", "admin", "u1")
			var apiError *etsdb.APIError
			if !errors.As(err, &apiError) || apiError.StatusCode != status || apiError.Code != "identity_error" || !strings.Contains(err.Error(), "ETSDB API 请求失败") {
				t.Fatal(err)
			}
		})
	}
}
func TestAnonymousInitializationRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != apiPrefix+"/auth/initialize" || r.Header.Get("Authorization") != "" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("incorrect anonymous initialization request")
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["name"] != "studio-admin" || len(body) != 1 {
			t.Error("incorrect initialization body", err)
		}
		w.WriteHeader(201)
		fmt.Fprint(w, `{"user":{"id":"user_1","name":"studio-admin"},"token":{"id":"token_1","user_id":"user_1"},"secret":"one-time"}`)
	}))
	defer server.Close()
	result, err := (Service{}).InitializeAuth(server.URL, "", "", "", "studio-admin")
	if err != nil || result.User.Name != "studio-admin" || result.Token.UserID != result.User.ID || result.Secret != "one-time" {
		t.Fatal("invalid initialization result", err)
	}
}

func TestUserManagementRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer admin" {
			t.Error("missing bearer token")
		}
		if r.URL.Path == apiPrefix+"/auth/users" && r.Method == "POST" {
			var body struct {
				Name   string
				Grants []UserGrant
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name != "collector" || len(body.Grants) != 1 || body.Grants[0].Database != "factory" {
				t.Fatal(body, err)
			}
			w.WriteHeader(201)
			fmt.Fprint(w, `{"id":"user_1","name":"collector","version":1,"grants":[{"role":"writer","database":"factory"}]}`)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/tokens") && r.Method == "POST" {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["name"] != "desktop" || body["expires_at"] != nil {
				t.Fatal(body, err)
			}
			w.WriteHeader(201)
			fmt.Fprint(w, `{"token":{"id":"token_1","name":"desktop"},"secret":"one-time"}`)
			return
		}
		if r.Method == "DELETE" {
			w.WriteHeader(204)
			return
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
		w.WriteHeader(404)
	}))
	defer server.Close()
	s := Service{}
	user, err := s.CreateUser(server.URL, "", "", "admin", "collector", "", []UserGrant{{Role: "writer", Database: "factory"}})
	if err != nil || user.ID != "user_1" {
		t.Fatal(user, err)
	}
	created, err := s.CreateUserToken(server.URL, "", "", "admin", user.ID, "desktop", "")
	if err != nil || created.Secret != "one-time" {
		t.Fatal(created, err)
	}
	if err := s.RevokeUserToken(server.URL, "", "", "admin", user.ID, created.Token.ID); err != nil {
		t.Fatal(err)
	}
}
