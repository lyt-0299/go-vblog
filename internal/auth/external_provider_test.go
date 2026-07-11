package auth

import (
	"context"
	"errors"
	"testing"
)

type fakeIdentityProvider struct {
	principal ExternalPrincipal
	err       error
}

func (f fakeIdentityProvider) Exchange(context.Context, ExternalCredential) (ExternalPrincipal, error) {
	return f.principal, f.err
}

func TestExternalProviderBoundary(t *testing.T) {
	provider := fakeIdentityProvider{principal: ExternalPrincipal{
		Provider: " OIDC ", Subject: " user-42 ", Username: " nanchu ", Email: "OPS@EXAMPLE.COM ",
	}}
	principal, err := provider.Exchange(context.Background(), ExternalCredential{Code: "one-time-code"})
	if err != nil {
		t.Fatal(err)
	}
	principal, err = NormalizeExternalPrincipal(principal)
	if err != nil {
		t.Fatal(err)
	}
	if principal.Provider != "oidc" || principal.Subject != "user-42" || principal.Email != "ops@example.com" {
		t.Fatalf("unexpected principal: %#v", principal)
	}
}

func TestNormalizeExternalPrincipalRejectsMissingStableIdentity(t *testing.T) {
	_, err := NormalizeExternalPrincipal(ExternalPrincipal{Provider: "oidc"})
	if !errors.Is(err, ErrInvalidExternalPrincipal) {
		t.Fatalf("want ErrInvalidExternalPrincipal, got %v", err)
	}
}
