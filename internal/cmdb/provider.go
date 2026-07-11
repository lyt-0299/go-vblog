package cmdb

import (
	"context"
	"fmt"
	"time"
)

type PageRequest struct {
	Region string
	Token  string
	Limit  int
}

type DiscoveredHost struct {
	Provider   string
	Account    string
	Region     string
	ExternalID string
	Hostname   string
	PrivateIP  string
	PublicIP   string
	OS         string
	SeenAt     time.Time
}

type HostPage struct {
	Items     []DiscoveredHost
	NextToken string
}

type Provider interface {
	Name() string
	Check(context.Context) error
	ListHosts(context.Context, PageRequest) (HostPage, error)
}

type ProviderFactory interface {
	Build(context.Context, string) (Provider, error)
}

var ErrRepeatedPageToken = fmt.Errorf("provider returned repeated page token")
