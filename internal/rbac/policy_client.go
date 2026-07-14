package rbac

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// DecisionRequest 是业务服务发给中心化权限服务的稳定契约。
// Transport 可以是 gRPC 或 HTTP；业务中间件不依赖具体协议。
type DecisionRequest struct {
	SubjectID uint              `json:"subject_id"`
	Service   string            `json:"service"`
	Action    string            `json:"action"`
	Resource  map[string]string `json:"resource"`
	RequestID string            `json:"request_id"`
}

type Decision struct {
	Allowed       bool      `json:"allowed"`
	Reason        string    `json:"reason"`
	DecisionID    string    `json:"decision_id"`
	PolicyVersion string    `json:"policy_version"`
	ExpiresAt     time.Time `json:"expires_at"`
}

type PolicyClient interface {
	Decide(context.Context, DecisionRequest) (Decision, error)
}

// RemotePermissionChecker 把远程决策客户端适配成现有 Require 中间件需要的窄接口。
// 超时或网络失败会返回 error，Require 会终止请求，实现 fail-closed。
type RemotePermissionChecker struct {
	client  PolicyClient
	service string
	timeout time.Duration
}

func NewRemotePermissionChecker(client PolicyClient, service string, timeout time.Duration) *RemotePermissionChecker {
	if timeout <= 0 {
		timeout = 800 * time.Millisecond
	}
	return &RemotePermissionChecker{client: client, service: strings.TrimSpace(service), timeout: timeout}
}

func (c *RemotePermissionChecker) HasPermission(ctx context.Context, userID uint, action string) (bool, error) {
	if c == nil || c.client == nil {
		return false, fmt.Errorf("central authorization client is nil")
	}
	action = strings.TrimSpace(action)
	if userID == 0 || c.service == "" || action == "" {
		return false, fmt.Errorf("central authorization subject, service and action are required")
	}
	decisionCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	decision, err := c.client.Decide(decisionCtx, DecisionRequest{SubjectID: userID, Service: c.service, Action: action})
	if err != nil {
		return false, fmt.Errorf("central authorization unavailable: %w", err)
	}
	return decision.Allowed, nil
}
