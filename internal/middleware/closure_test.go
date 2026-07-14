package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/go-cmp/cmp"
)

func makePermission(required string, trace *[]string) gin.HandlerFunc {
	// 调用 makePermission 注册路由时立即执行，先记录 factory。
	*trace = append(*trace, "factory:"+required)
	return func(c *gin.Context) {
		// 返回的闭包在真实 HTTP 请求到来时才执行。
		*trace = append(*trace, "request:"+required)
		c.Next()
	}
}

func TestPermissionClosureExecutionTime(t *testing.T) {
	gin.SetMode(gin.TestMode)
	trace := make([]string, 0)
	engine := gin.New()
	permission := makePermission("cmdb:host:list", &trace)
	engine.GET("/assets", permission, func(c *gin.Context) {
		trace = append(trace, "handler")
		c.Status(http.StatusNoContent)
	})

	// 注册完成但尚未发请求：只有工厂函数运行过。
	if diff := cmp.Diff([]string{"factory:cmdb:host:list"}, trace); diff != "" {
		t.Fatalf("before request (-want +got):\n%s", diff)
	}
	request := httptest.NewRequest(http.MethodGet, "/assets", nil)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	want := []string{"factory:cmdb:host:list", "request:cmdb:host:list", "handler"}
	if diff := cmp.Diff(want, trace); diff != "" {
		t.Fatalf("trace (-want +got):\n%s", diff)
	}
}
