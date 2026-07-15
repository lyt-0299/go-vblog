package auth

import (
	"context"
	"errors"
	"strings"
)

var ErrInvalidExternalPrincipal = errors.New("invalid external principal")

// ExternalCredential carries a one-time credential accepted by an identity provider.
// Code is used by OIDC-like providers; Username/Password are used by LDAP-like adapters.
type ExternalCredential struct {
	Code         string
	Nonce        string
	PKCEVerifier string
	Username     string
	Password     string
}

// ExternalPrincipal is the provider-verified identity that can be mapped to a local user.
// Provider+Subject is the stable key; username and email are mutable display attributes.
type ExternalPrincipal struct {
	Provider string
	Subject  string
	Username string
	Email    string
	Groups   []string
}

// IdentityProvider isolates LDAP/OIDC SDKs from the HTTP handler and token service.
// Production adapters perform network verification; tests can use a small fake.
type IdentityProvider interface {
	Exchange(context.Context, ExternalCredential) (ExternalPrincipal, error)
}

// NormalizeExternalPrincipal validates the stable identity and normalizes display fields.
func NormalizeExternalPrincipal(principal ExternalPrincipal) (ExternalPrincipal, error) {
	principal.Provider = strings.ToLower(strings.TrimSpace(principal.Provider))
	principal.Subject = strings.TrimSpace(principal.Subject)
	principal.Username = strings.TrimSpace(principal.Username)
	principal.Email = strings.ToLower(strings.TrimSpace(principal.Email))
	principal.Groups = normalizeExternalGroups(principal.Groups)
	if principal.Provider == "" || principal.Subject == "" {
		return ExternalPrincipal{}, ErrInvalidExternalPrincipal
	}
	return principal, nil
}

func normalizeExternalGroups(input []string) []string {
	seen := make(map[string]struct{}, len(input))
	result := make([]string, 0, len(input))
	for _, group := range input {
		group = strings.TrimSpace(group)
		if group == "" {
			continue
		}
		if _, exists := seen[group]; exists {
			continue
		}
		seen[group] = struct{}{}
		result = append(result, group)
	}
	return result
}
