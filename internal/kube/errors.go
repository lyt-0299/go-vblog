package kube

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

// IdentityMode 说明 Kubernetes API Server 看到的是平台机器身份，还是经过平台
// 严格控制的最终用户模拟身份。两种模式下的 Forbidden 不能映射成同一种平台错误。
type IdentityMode uint8

const (
	SharedMachineIdentity IdentityMode = iota
	ImpersonatedUserIdentity
)

type FailureKind string

const (
	FailureCanceled           FailureKind = "canceled"
	FailureTimeout            FailureKind = "timeout"
	FailureCredentialRejected FailureKind = "credential_rejected"
	FailureForbidden          FailureKind = "forbidden"
	FailureNotFound           FailureKind = "not_found"
	FailureConflict           FailureKind = "conflict"
	FailureRateLimited        FailureKind = "rate_limited"
	FailureInvalid            FailureKind = "invalid"
	FailureDependency         FailureKind = "dependency_failure"
)

// Failure 保存从 client-go 错误中提炼出的平台语义。
// HTTPStatus=0 表示请求已取消，HTTP 层通常不应再尝试写 JSON 响应。
type Failure struct {
	Kind       FailureKind
	HTTPStatus int
	RetryAfter time.Duration
	Cause      error
}

func (f *Failure) Error() string {
	if f == nil {
		return "<nil>"
	}
	return fmt.Sprintf("Kubernetes %s: %v", f.Kind, f.Cause)
}

func (f *Failure) Unwrap() error {
	if f == nil {
		return nil
	}
	return f.Cause
}

func (f *Failure) ShouldWriteResponse() bool {
	return f != nil && f.HTTPStatus != 0
}

// ClassifyError 只完成稳定的错误分类，不直接写 HTTP 响应。
// 本课程约定 Kubernetes 侧 429 是依赖限流，因此平台返回 503 并保留 Retry-After；
// 如果产品选择透传 429，应在 HTTP 适配层统一改变合同并补充测试。
func ClassifyError(err error, mode IdentityMode) *Failure {
	if err == nil {
		return nil
	}

	failure := &Failure{Cause: err}
	switch {
	case errors.Is(err, context.Canceled):
		failure.Kind = FailureCanceled
		failure.HTTPStatus = 0
	case errors.Is(err, context.DeadlineExceeded), apierrors.IsTimeout(err), apierrors.IsServerTimeout(err):
		failure.Kind = FailureTimeout
		failure.HTTPStatus = http.StatusGatewayTimeout
	case apierrors.IsUnauthorized(err):
		failure.Kind = FailureCredentialRejected
		failure.HTTPStatus = http.StatusBadGateway
	case apierrors.IsForbidden(err) && mode == ImpersonatedUserIdentity:
		failure.Kind = FailureForbidden
		failure.HTTPStatus = http.StatusForbidden
	case apierrors.IsForbidden(err):
		failure.Kind = FailureDependency
		failure.HTTPStatus = http.StatusBadGateway
	case apierrors.IsNotFound(err):
		failure.Kind = FailureNotFound
		failure.HTTPStatus = http.StatusNotFound
	case apierrors.IsConflict(err):
		failure.Kind = FailureConflict
		failure.HTTPStatus = http.StatusConflict
	case apierrors.IsTooManyRequests(err):
		failure.Kind = FailureRateLimited
		failure.HTTPStatus = http.StatusServiceUnavailable
		if seconds, ok := apierrors.SuggestsClientDelay(err); ok {
			failure.RetryAfter = time.Duration(seconds) * time.Second
		}
	case apierrors.IsInvalid(err):
		failure.Kind = FailureInvalid
		failure.HTTPStatus = http.StatusUnprocessableEntity
	default:
		failure.Kind = FailureDependency
		failure.HTTPStatus = http.StatusBadGateway
	}
	return failure
}
