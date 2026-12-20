package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	etsdb "github.com/iotopo/etsdb-clients/go"
)

type UserManagementCapability struct {
	Builtin bool `json:"builtin"`
}
type AuthenticationCapability struct {
	Provider string `json:"provider"`
	Required *bool  `json:"required,omitempty"`
}
type ServerCapabilities struct {
	UserManagement UserManagementCapability `json:"user_management"`
	Authentication AuthenticationCapability `json:"authentication"`
}
type UserGrant struct {
	Role     string `json:"role"`
	Database string `json:"database,omitempty"`
}
type IdentityUser struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Disabled    bool        `json:"disabled"`
	Grants      []UserGrant `json:"grants"`
	Version     uint64      `json:"version"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}
type IdentityToken struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id"`
	Name      string     `json:"name"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}
type IdentityUserPage struct {
	Users []IdentityUser `json:"users"`
	Next  string         `json:"next"`
}
type IdentityTokenPage struct {
	Tokens []IdentityToken `json:"tokens"`
}
type CreatedIdentityToken struct {
	Token  IdentityToken `json:"token"`
	Secret string        `json:"secret"`
}

type InitializedIdentity struct {
	User   IdentityUser  `json:"user"`
	Token  IdentityToken `json:"token"`
	Secret string        `json:"secret"`
}
type CurrentIdentity struct {
	User  IdentityUser  `json:"user"`
	Token IdentityToken `json:"token"`
}

// callIdentity uses the shared Go client and preserves the Studio binding types.
func callIdentity[T any](baseURL, username, password, token string, call func(*etsdb.Client) (any, error)) (T, error) {
	return callClient(baseURL, username, password, token, func(c *etsdb.Client) (T, error) {
		var result T
		value, err := call(c)
		if err != nil {
			return result, err
		}
		data, err := json.Marshal(value)
		if err != nil {
			return result, err
		}
		err = json.Unmarshal(data, &result)
		return result, err
	})
}

func (Service) Capabilities(baseURL, username, password, token string) (ServerCapabilities, error) {
	result, err := callIdentity[ServerCapabilities](baseURL, username, password, token, func(c *etsdb.Client) (any, error) {
		return c.GetCapabilities(context.Background())
	})
	var apiError *etsdb.APIError
	if errors.As(err, &apiError) && apiError.StatusCode == http.StatusNotFound {
		return ServerCapabilities{}, nil
	}
	return result, err
}
func (Service) CurrentIdentity(baseURL, username, password, token string) (CurrentIdentity, error) {
	return callIdentity[CurrentIdentity](baseURL, username, password, token, func(c *etsdb.Client) (any, error) {
		return c.GetCurrentIdentity(context.Background())
	})
}
func (Service) InitializeAuth(baseURL, username, password, token, name string) (InitializedIdentity, error) {
	return callIdentity[InitializedIdentity](baseURL, username, password, token, func(c *etsdb.Client) (any, error) {
		return c.InitializeAuth(context.Background(), name)
	})
}
func (Service) Users(baseURL, username, password, token, after string) (IdentityUserPage, error) {
	return callIdentity[IdentityUserPage](baseURL, username, password, token, func(c *etsdb.Client) (any, error) {
		return c.ListUsers(context.Background(), etsdb.ListUsersOptions{Limit: 100, After: after})
	})
}
func (Service) User(baseURL, username, password, token, id string) (IdentityUser, error) {
	return callIdentity[IdentityUser](baseURL, username, password, token, func(c *etsdb.Client) (any, error) {
		return c.GetUser(context.Background(), id)
	})
}
func (Service) CreateUser(baseURL, username, password, token, name, description string, grants []UserGrant) (IdentityUser, error) {
	return callIdentity[IdentityUser](baseURL, username, password, token, func(c *etsdb.Client) (any, error) {
		return c.CreateUser(context.Background(), etsdb.CreateUserRequest{Name: name, Description: description, Grants: clientGrants(grants)})
	})
}
func (Service) UpdateUser(baseURL, username, password, token, id, name, description string, disabled bool, version uint64) (IdentityUser, error) {
	return callIdentity[IdentityUser](baseURL, username, password, token, func(c *etsdb.Client) (any, error) {
		return c.UpdateUser(context.Background(), id, etsdb.UpdateUserRequest{Version: version, Name: &name, Description: &description, Disabled: &disabled})
	})
}
func (Service) SetUserGrants(baseURL, username, password, token, id string, version uint64, grants []UserGrant) (IdentityUser, error) {
	return callIdentity[IdentityUser](baseURL, username, password, token, func(c *etsdb.Client) (any, error) {
		return c.SetUserGrants(context.Background(), id, etsdb.SetUserGrantsRequest{Version: version, Grants: clientGrants(grants)})
	})
}
func (Service) DeleteUser(baseURL, username, password, token, id string, version uint64) error {
	_, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (bool, error) {
		return true, c.DeleteUser(context.Background(), id, version)
	})
	return err
}
func (Service) UserTokens(baseURL, username, password, token, id string) (IdentityTokenPage, error) {
	tokens, err := callIdentity[[]IdentityToken](baseURL, username, password, token, func(c *etsdb.Client) (any, error) {
		return c.ListUserTokens(context.Background(), id)
	})
	return IdentityTokenPage{Tokens: tokens}, err
}
func (Service) CreateUserToken(baseURL, username, password, token, id, name, expires string) (CreatedIdentityToken, error) {
	var expiration *time.Time
	if expires != "" {
		parsed, err := time.Parse(time.RFC3339, expires)
		if err != nil {
			return CreatedIdentityToken{}, fmt.Errorf("到期时间需为 RFC3339 格式")
		}
		expiration = &parsed
	}
	return callIdentity[CreatedIdentityToken](baseURL, username, password, token, func(c *etsdb.Client) (any, error) {
		return c.CreateUserToken(context.Background(), id, etsdb.CreateUserTokenRequest{Name: name, ExpiresAt: expiration})
	})
}
func (Service) RevokeUserToken(baseURL, username, password, token, user, id string) error {
	_, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (bool, error) {
		return true, c.RevokeUserToken(context.Background(), user, id)
	})
	return err
}
func clientGrants(grants []UserGrant) []etsdb.UserGrant {
	result := make([]etsdb.UserGrant, len(grants))
	for i, grant := range grants {
		result[i] = etsdb.UserGrant{Role: grant.Role, Database: grant.Database}
	}
	return result
}
