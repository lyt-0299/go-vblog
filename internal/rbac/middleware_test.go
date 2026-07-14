package rbac

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/auth"
	appmiddleware "vblog-stage1-book-api/internal/middleware"
	"vblog-stage1-book-api/internal/user"
)

type permissionCheckerFunc func(context.Context, uint, string) (bool, error)

func (f permissionCheckerFunc) HasPermission(ctx context.Context, userID uint, code string) (bool, error) {
	return f(ctx, userID, code)
}

func TestRequireStopsOrContinuesTheHandlerChain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dependencyErr := errors.New("authorization store unavailable")

	tests := []struct {
		name         string
		withIdentity bool
		allowed      bool
		checkerErr   error
		wantStatus   int
		wantBusiness bool
	}{
		{name: "missing identity is unauthorized", wantStatus: http.StatusUnauthorized},
		{name: "explicit denial is forbidden", withIdentity: true, wantStatus: http.StatusForbidden},
		{name: "dependency failure is not disguised as forbidden", withIdentity: true, checkerErr: dependencyErr, wantStatus: http.StatusInternalServerError},
		{name: "allowed request reaches business handler", withIdentity: true, allowed: true, wantStatus: http.StatusNoContent, wantBusiness: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			businessCalled := false
			checker := permissionCheckerFunc(func(_ context.Context, userID uint, code string) (bool, error) {
				if userID != 7 || code != PermissionK8sPodExec {
					t.Fatalf("checker received userID=%d code=%q", userID, code)
				}
				return tt.allowed, tt.checkerErr
			})

			engine := gin.New()
			// ErrorHandler 必须注册在外层，Require 写入 c.Errors 后由它统一生成 401/403/500。
			engine.Use(appmiddleware.ErrorHandler(slog.New(slog.NewTextHandler(io.Discard, nil))))
			if tt.withIdentity {
				engine.Use(func(c *gin.Context) {
					// 测试直接写入认证结果，避免把 Token 校验和 RBAC 决策混成一个用例。
					auth.SetIdentity(c, auth.Identity{User: user.UserResponse{ID: 7}})
					c.Next()
				})
			}
			engine.GET("/pods/:name/exec", Require(checker, PermissionK8sPodExec), func(c *gin.Context) {
				businessCalled = true
				c.Status(http.StatusNoContent)
			})

			request := httptest.NewRequest(http.MethodGet, "/pods/demo/exec", nil)
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)

			if response.Code != tt.wantStatus || businessCalled != tt.wantBusiness {
				t.Fatalf("status=%d businessCalled=%v", response.Code, businessCalled)
			}
		})
	}
}
