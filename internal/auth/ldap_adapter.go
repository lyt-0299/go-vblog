package auth

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"
)

var (
	ErrLDAPUserNotFound  = errors.New("LDAP user not found")
	ErrLDAPUserAmbiguous = errors.New("LDAP user search returned multiple entries")
	ErrLDAPBindRejected  = errors.New("LDAP credentials rejected")
)

type LDAPConfig struct {
	Name         string
	Address      string
	BaseDN       string
	BindDN       string
	BindPassword string
	UserFilter   string
	UsernameAttr string
	EmailAttr    string
	SubjectAttr  string
	GroupAttr    string
	CAFile       string
	ServerName   string
	Timeout      time.Duration
}

type ldapDialer interface {
	Dial(LDAPConfig, *tls.Config) (ldapConnection, error)
}

type ldapConnection interface {
	Bind(string, string) error
	Search(*ldap.SearchRequest) (*ldap.SearchResult, error)
	Close() error
}

type realLDAPDialer struct{}

func (realLDAPDialer) Dial(config LDAPConfig, tlsConfig *tls.Config) (ldapConnection, error) {
	conn, err := ldap.DialURL(config.Address,
		ldap.DialWithDialer(&net.Dialer{Timeout: config.Timeout}),
		ldap.DialWithTLSConfig(tlsConfig),
	)
	if err != nil {
		return nil, err
	}
	conn.SetTimeout(config.Timeout)
	return conn, nil
}

type LDAPAdapter struct {
	config    LDAPConfig
	tlsConfig *tls.Config
	dialer    ldapDialer
}

func NewLDAPAdapter(config LDAPConfig) (*LDAPAdapter, error) {
	return newLDAPAdapter(config, realLDAPDialer{})
}

func newLDAPAdapter(config LDAPConfig, dialer ldapDialer) (*LDAPAdapter, error) {
	if err := validateLDAPConfig(config); err != nil {
		return nil, err
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: config.ServerName}
	if strings.TrimSpace(config.CAFile) != "" {
		roots, err := loadRootCAs(config.CAFile)
		if err != nil {
			return nil, fmt.Errorf("build LDAP TLS config: %w", err)
		}
		tlsConfig.RootCAs = roots
	}
	return &LDAPAdapter{config: config, tlsConfig: tlsConfig, dialer: dialer}, nil
}

func validateLDAPConfig(config LDAPConfig) error {
	parsed, err := url.Parse(strings.TrimSpace(config.Address))
	if err != nil || (parsed.Scheme != "ldaps" && parsed.Scheme != "ldap") || parsed.Host == "" {
		return errors.New("LDAP address must use ldap:// or ldaps:// with a host")
	}
	if strings.TrimSpace(config.Name) == "" || strings.TrimSpace(config.BaseDN) == "" ||
		strings.TrimSpace(config.BindDN) == "" || strings.TrimSpace(config.BindPassword) == "" {
		return errors.New("LDAP name, base_dn, bind_dn and bind password are required")
	}
	if strings.Count(config.UserFilter, "{username}") != 1 {
		return errors.New("LDAP user filter must contain exactly one {username} placeholder")
	}
	if strings.TrimSpace(config.UsernameAttr) == "" || strings.TrimSpace(config.SubjectAttr) == "" {
		return errors.New("LDAP username and subject attributes are required")
	}
	if config.Timeout <= 0 {
		return errors.New("positive LDAP timeout is required")
	}
	if parsed.Scheme == "ldaps" && strings.TrimSpace(config.ServerName) == "" {
		return errors.New("LDAP ServerName is required for ldaps certificate verification")
	}
	return nil
}

func (a *LDAPAdapter) Exchange(ctx context.Context, credential ExternalCredential) (ExternalPrincipal, error) {
	if a == nil || a.dialer == nil {
		return ExternalPrincipal{}, errors.New("LDAP adapter is not initialized")
	}
	username, password := strings.TrimSpace(credential.Username), credential.Password
	if username == "" || password == "" {
		return ExternalPrincipal{}, ErrLDAPBindRejected
	}
	if err := ctx.Err(); err != nil {
		return ExternalPrincipal{}, err
	}
	conn, err := a.dialer.Dial(a.config, a.tlsConfig.Clone())
	if err != nil {
		return ExternalPrincipal{}, fmt.Errorf("%w: connect LDAP: %v", ErrExternalProviderUnavailable, err)
	}
	defer conn.Close()
	if err := conn.Bind(a.config.BindDN, a.config.BindPassword); err != nil {
		return ExternalPrincipal{}, fmt.Errorf("%w: service account bind: %v", ErrExternalProviderUnavailable, err)
	}
	filter := strings.Replace(a.config.UserFilter, "{username}", ldap.EscapeFilter(username), 1)
	attributes := normalizeExternalGroups([]string{
		a.config.SubjectAttr, a.config.UsernameAttr, a.config.EmailAttr, a.config.GroupAttr,
	})
	result, err := conn.Search(ldap.NewSearchRequest(
		a.config.BaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		2, int(a.config.Timeout/time.Second), false, filter, attributes, nil,
	))
	if err != nil {
		return ExternalPrincipal{}, fmt.Errorf("%w: search LDAP user: %v", ErrExternalProviderUnavailable, err)
	}
	if len(result.Entries) == 0 {
		return ExternalPrincipal{}, ErrLDAPUserNotFound
	}
	if len(result.Entries) != 1 {
		return ExternalPrincipal{}, ErrLDAPUserAmbiguous
	}
	entry := result.Entries[0]
	if err := conn.Bind(entry.DN, password); err != nil {
		return ExternalPrincipal{}, ErrLDAPBindRejected
	}
	subject := entry.GetAttributeValue(a.config.SubjectAttr)
	if subject == "" {
		subject = entry.DN
	}
	return NormalizeExternalPrincipal(ExternalPrincipal{
		Provider: a.config.Name, Subject: subject,
		Username: entry.GetAttributeValue(a.config.UsernameAttr),
		Email:    entry.GetAttributeValue(a.config.EmailAttr),
		Groups:   entry.GetAttributeValues(a.config.GroupAttr),
	})
}
