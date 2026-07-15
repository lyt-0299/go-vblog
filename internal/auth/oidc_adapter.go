package auth

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var (
	ErrExternalProviderUnavailable = errors.New("external identity provider unavailable")
	ErrExternalIdentityRejected    = errors.New("external identity rejected")
	ErrExternalUserDisabled        = errors.New("external user is disabled")
)

type OIDCConfig struct {
	Name         string
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	Scopes       []string
	CAFile       string
	Timeout      time.Duration

	// HTTPClient is only for tests or a centrally managed transport. Production
	// configuration normally builds the client from CAFile and Timeout.
	HTTPClient *http.Client
}

type OIDCAdapter struct {
	name       string
	oauth2     oauth2.Config
	verifier   *oidc.IDTokenVerifier
	httpClient *http.Client
	timeout    time.Duration
}

// NewOIDCAdapter performs discovery during startup. It pins one configured
// issuer; callback input is never allowed to choose a discovery endpoint.
func NewOIDCAdapter(ctx context.Context, config OIDCConfig) (*OIDCAdapter, error) {
	if err := validateOIDCConfig(config); err != nil {
		return nil, err
	}
	httpClient, err := externalHTTPClient(config.CAFile, config.Timeout, config.HTTPClient)
	if err != nil {
		return nil, fmt.Errorf("build OIDC TLS client: %w", err)
	}
	discoveryCtx, cancel := context.WithTimeout(oidc.ClientContext(ctx, httpClient), config.Timeout)
	defer cancel()
	provider, err := oidc.NewProvider(discoveryCtx, strings.TrimRight(config.Issuer, "/"))
	if err != nil {
		return nil, fmt.Errorf("%w: discover OIDC issuer: %v", ErrExternalProviderUnavailable, err)
	}
	scopes := normalizeOIDCScopes(config.Scopes)
	return &OIDCAdapter{
		name: strings.ToLower(strings.TrimSpace(config.Name)),
		oauth2: oauth2.Config{
			ClientID: config.ClientID, ClientSecret: config.ClientSecret,
			Endpoint: provider.Endpoint(), RedirectURL: config.RedirectURI, Scopes: scopes,
		},
		verifier:   provider.Verifier(&oidc.Config{ClientID: config.ClientID}),
		httpClient: httpClient,
		timeout:    config.Timeout,
	}, nil
}

func validateOIDCConfig(config OIDCConfig) error {
	if strings.TrimSpace(config.Name) == "" || strings.TrimSpace(config.ClientID) == "" ||
		strings.TrimSpace(config.ClientSecret) == "" || strings.TrimSpace(config.RedirectURI) == "" {
		return errors.New("OIDC name, client_id, client_secret and redirect_uri are required")
	}
	issuer, err := url.Parse(strings.TrimSpace(config.Issuer))
	if err != nil || issuer.Scheme != "https" || issuer.Host == "" || issuer.RawQuery != "" || issuer.Fragment != "" {
		return errors.New("OIDC issuer must be a fixed HTTPS URL without query or fragment")
	}
	redirect, err := url.Parse(strings.TrimSpace(config.RedirectURI))
	if err != nil || redirect.Scheme != "https" || redirect.Host == "" {
		return errors.New("OIDC redirect_uri must be an absolute HTTPS URL")
	}
	if config.Timeout <= 0 {
		return errors.New("positive OIDC request timeout is required")
	}
	return nil
}

func (a *OIDCAdapter) Exchange(ctx context.Context, credential ExternalCredential) (ExternalPrincipal, error) {
	if a == nil || a.verifier == nil || a.httpClient == nil {
		return ExternalPrincipal{}, errors.New("OIDC adapter is not initialized")
	}
	if strings.TrimSpace(credential.Code) == "" || strings.TrimSpace(credential.Nonce) == "" ||
		strings.TrimSpace(credential.PKCEVerifier) == "" {
		return ExternalPrincipal{}, fmt.Errorf("%w: code, nonce and PKCE verifier are required", ErrExternalIdentityRejected)
	}
	requestCtx, cancel := context.WithTimeout(oidc.ClientContext(ctx, a.httpClient), a.timeout)
	defer cancel()
	token, err := a.oauth2.Exchange(requestCtx, credential.Code, oauth2.SetAuthURLParam("code_verifier", credential.PKCEVerifier))
	if err != nil {
		return ExternalPrincipal{}, classifyExternalProviderError("exchange OIDC code", err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || strings.TrimSpace(rawIDToken) == "" {
		return ExternalPrincipal{}, fmt.Errorf("%w: OIDC token response has no id_token", ErrExternalIdentityRejected)
	}
	idToken, err := a.verifier.Verify(requestCtx, rawIDToken)
	if err != nil {
		return ExternalPrincipal{}, fmt.Errorf("%w: verify OIDC id_token: %v", ErrExternalIdentityRejected, err)
	}
	var claims struct {
		Nonce             string   `json:"nonce"`
		PreferredUsername string   `json:"preferred_username"`
		Email             string   `json:"email"`
		Groups            []string `json:"groups"`
		Active            *bool    `json:"active"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return ExternalPrincipal{}, fmt.Errorf("%w: decode OIDC claims: %v", ErrExternalIdentityRejected, err)
	}
	if claims.Nonce != credential.Nonce {
		return ExternalPrincipal{}, fmt.Errorf("%w: OIDC nonce mismatch", ErrExternalIdentityRejected)
	}
	if claims.Active != nil && !*claims.Active {
		return ExternalPrincipal{}, ErrExternalUserDisabled
	}
	return NormalizeExternalPrincipal(ExternalPrincipal{
		Provider: a.name, Subject: idToken.Subject,
		Username: claims.PreferredUsername, Email: claims.Email, Groups: claims.Groups,
	})
}

func classifyExternalProviderError(operation string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("%w: %s: %v", ErrExternalProviderUnavailable, operation, err)
	}
	return fmt.Errorf("%w: %s: %v", ErrExternalProviderUnavailable, operation, err)
}

func externalHTTPClient(caFile string, timeout time.Duration, existing *http.Client) (*http.Client, error) {
	if existing != nil {
		clone := *existing
		clone.Timeout = timeout
		return &clone, nil
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if strings.TrimSpace(caFile) != "" {
		roots, err := loadRootCAs(caFile)
		if err != nil {
			return nil, err
		}
		transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}
	}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}

func loadRootCAs(path string) (*x509.CertPool, error) {
	pemData, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read CA file: %w", err)
	}
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		roots = x509.NewCertPool()
	}
	if !roots.AppendCertsFromPEM(pemData) {
		return nil, errors.New("CA file contains no valid certificate")
	}
	return roots, nil
}

func normalizeOIDCScopes(scopes []string) []string {
	result := normalizeExternalGroups(scopes)
	for _, scope := range result {
		if scope == oidc.ScopeOpenID {
			return result
		}
	}
	return append([]string{oidc.ScopeOpenID}, result...)
}
