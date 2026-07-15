package auth

import (
	"context"
	"crypto/tls"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"
)

type fakeLDAPDialer struct {
	connection *fakeLDAPConnection
	err        error
	tlsConfig  *tls.Config
}

func (d *fakeLDAPDialer) Dial(_ LDAPConfig, tlsConfig *tls.Config) (ldapConnection, error) {
	d.tlsConfig = tlsConfig
	if d.err != nil {
		return nil, d.err
	}
	return d.connection, nil
}

type fakeLDAPConnection struct {
	binds       [][2]string
	search      *ldap.SearchRequest
	result      *ldap.SearchResult
	searchErr   error
	userBindErr error
	closed      bool
}

func (c *fakeLDAPConnection) Bind(username, password string) error {
	c.binds = append(c.binds, [2]string{username, password})
	if len(c.binds) == 2 {
		return c.userBindErr
	}
	return nil
}

func (c *fakeLDAPConnection) Search(request *ldap.SearchRequest) (*ldap.SearchResult, error) {
	c.search = request
	return c.result, c.searchErr
}

func (c *fakeLDAPConnection) Close() error { c.closed = true; return nil }

func testLDAPConfig() LDAPConfig {
	return LDAPConfig{
		Name: "corp-ldap", Address: "ldaps://ldap.example.com:636", BaseDN: "dc=example,dc=com",
		BindDN: "cn=vblog,ou=services,dc=example,dc=com", BindPassword: "test-only",
		UserFilter: "(&(objectClass=person)(uid={username}))", UsernameAttr: "uid", EmailAttr: "mail",
		SubjectAttr: "entryUUID", GroupAttr: "memberOf", ServerName: "ldap.example.com", Timeout: time.Second,
	}
}

func ldapEntry(dn, subject, username string) *ldap.Entry {
	return &ldap.Entry{DN: dn, Attributes: []*ldap.EntryAttribute{
		{Name: "entryUUID", Values: []string{subject}}, {Name: "uid", Values: []string{username}},
		{Name: "mail", Values: []string{"OPS@example.com"}}, {Name: "memberOf", Values: []string{"cn=ops,dc=example,dc=com"}},
	}}
}

func TestLDAPAdapterEscapesFilterAndPerformsTwoBinds(t *testing.T) {
	connection := &fakeLDAPConnection{result: &ldap.SearchResult{Entries: []*ldap.Entry{ldapEntry("uid=ops,dc=example,dc=com", "uuid-42", "ops*(admin)")}}}
	dialer := &fakeLDAPDialer{connection: connection}
	adapter, err := newLDAPAdapter(testLDAPConfig(), dialer)
	if err != nil {
		t.Fatal(err)
	}
	principal, err := adapter.Exchange(context.Background(), ExternalCredential{Username: "ops*(admin)", Password: "user-secret"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(connection.search.Filter, "ops*(admin)") || !strings.Contains(connection.search.Filter, `ops\2a\28admin\29`) {
		t.Fatalf("filter was not escaped: %s", connection.search.Filter)
	}
	if len(connection.binds) != 2 || connection.binds[1][0] != "uid=ops,dc=example,dc=com" {
		t.Fatalf("expected service bind then user DN bind: %#v", connection.binds)
	}
	if principal.Subject != "uuid-42" || principal.Email != "ops@example.com" || !connection.closed {
		t.Fatalf("unexpected result=%#v closed=%v", principal, connection.closed)
	}
}

func TestLDAPAdapterRejectsMissingAmbiguousAndBadPassword(t *testing.T) {
	tests := []struct {
		name    string
		entries []*ldap.Entry
		bindErr error
		want    error
	}{
		{name: "missing", want: ErrLDAPUserNotFound},
		{name: "ambiguous", entries: []*ldap.Entry{ldapEntry("uid=a", "a", "a"), ldapEntry("uid=b", "b", "b")}, want: ErrLDAPUserAmbiguous},
		{name: "bad password", entries: []*ldap.Entry{ldapEntry("uid=a", "a", "a")}, bindErr: errors.New("invalid credentials"), want: ErrLDAPBindRejected},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			connection := &fakeLDAPConnection{result: &ldap.SearchResult{Entries: test.entries}, userBindErr: test.bindErr}
			adapter, err := newLDAPAdapter(testLDAPConfig(), &fakeLDAPDialer{connection: connection})
			if err != nil {
				t.Fatal(err)
			}
			_, err = adapter.Exchange(context.Background(), ExternalCredential{Username: "a", Password: "secret"})
			if !errors.Is(err, test.want) {
				t.Fatalf("want %v, got %v", test.want, err)
			}
			if !connection.closed {
				t.Fatal("connection was not closed")
			}
		})
	}
}

func TestLDAPAdapterReportsTLSConfigurationErrors(t *testing.T) {
	config := testLDAPConfig()
	config.CAFile = t.TempDir() + "/bad-ca.pem"
	if err := os.WriteFile(config.CAFile, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := NewLDAPAdapter(config)
	if err == nil || !strings.Contains(err.Error(), "contains no valid certificate") {
		t.Fatalf("expected diagnostic CA error, got %v", err)
	}
	config = testLDAPConfig()
	config.ServerName = ""
	if err := validateLDAPConfig(config); err == nil || !strings.Contains(err.Error(), "ServerName") {
		t.Fatalf("expected ServerName validation, got %v", err)
	}
}

func TestLDAPAdapterReportsProviderConnectionFailure(t *testing.T) {
	adapter, err := newLDAPAdapter(testLDAPConfig(), &fakeLDAPDialer{err: errors.New("x509: unknown authority")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = adapter.Exchange(context.Background(), ExternalCredential{Username: "ops", Password: "secret"})
	if err == nil || !strings.Contains(err.Error(), ErrExternalProviderUnavailable.Error()) || !strings.Contains(err.Error(), "unknown authority") {
		t.Fatalf("expected diagnostic provider error, got %v", err)
	}
}
