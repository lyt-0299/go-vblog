package kube

import (
	"fmt"
	"net"
	"strings"
)

// RouteRequest is the safe subset an operations platform accepts before building an Ingress/Gateway object.
type RouteRequest struct {
	Host        string
	PathPrefix  string
	ServiceName string
	ServicePort int32
	TLSSecret   string
}

// RoutePolicy prevents callers from submitting arbitrary gateway configuration.
type RoutePolicy struct {
	AllowedHostSuffix string
}

func (p RoutePolicy) Validate(request RouteRequest) error {
	host := strings.ToLower(strings.TrimSpace(request.Host))
	suffix := strings.ToLower(strings.TrimSpace(p.AllowedHostSuffix))
	if host == "" || suffix == "" || (!strings.HasSuffix(host, suffix) || host == suffix) {
		return fmt.Errorf("host is outside the allowed suffix")
	}
	if net.ParseIP(host) != nil {
		return fmt.Errorf("host must be a DNS name")
	}
	if !strings.HasPrefix(request.PathPrefix, "/") || strings.Contains(request.PathPrefix, "..") {
		return fmt.Errorf("invalid path prefix")
	}
	if request.ServiceName == "" || request.ServicePort < 1 || request.ServicePort > 65535 {
		return fmt.Errorf("invalid backend service")
	}
	if strings.TrimSpace(request.TLSSecret) == "" {
		return fmt.Errorf("TLS secret is required")
	}
	return nil
}
