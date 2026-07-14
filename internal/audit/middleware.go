package audit

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/requestid"
)

func Middleware(recorder *Recorder, clientIPs *ClientIPResolver) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if !shouldRecord(c) {
			return
		}

		identity, _ := auth.CurrentIdentity(c)
		actorType := "anonymous"
		actorID := uint(0)
		actorName := ""
		if identity.User.ID > 0 {
			actorType = "user"
			actorID = identity.User.ID
			actorName = identity.User.Username
		}

		failure := ""
		if len(c.Errors) > 0 {
			// 只保存稳定错误码，不复制可能含 SQL、地址或用户输入的原始错误文本。
			if appErr, ok := apperror.From(c.Errors.Last().Err); ok {
				failure = strconv.Itoa(appErr.Code)
			} else {
				failure = "internal_error"
			}
		}
		if failure == "" && c.Writer.Status() >= http.StatusInternalServerError {
			failure = "internal_error"
		}
		clientIP, ipErr := resolveClientIP(c, clientIPs)
		if ipErr != nil {
			recorder.log.Warn("resolve audit client IP failed",
				"request_id", c.GetString(requestid.ContextKey), "error", ipErr)
		}

		event := Event{
			EventID:      requestid.New(),
			ActorType:    actorType,
			ActorID:      actorID,
			ActorName:    actorName,
			ResourceType: "http",
			Action:       truncateUTF8(routeAction(c), 128),
			Method:       truncateUTF8(c.Request.Method, 16),
			Path:         truncateUTF8(c.Request.URL.Path, 255),
			RequestID:    c.GetString(requestid.ContextKey),
			IP:           truncateUTF8(clientIP, 64),
			Success:      c.Writer.Status() < http.StatusBadRequest,
			StatusCode:   c.Writer.Status(),
			Failure:      failure,
			Payload:      json.RawMessage(`{}`),
			OccurredAt:   time.Now().UTC(),
		}
		if !recorder.Emit(event) {
			recorder.log.Warn("audit queue full",
				"request_id", event.RequestID,
				"dropped", recorder.Dropped(),
				"event", fmt.Sprintf("%s %s", event.Method, event.Path),
			)
		}
	}
}

func shouldRecord(c *gin.Context) bool {
	if c.Request.URL.Path == "/healthz" || c.Request.Method == http.MethodOptions {
		return false
	}
	return true
}

func routeAction(c *gin.Context) string {
	path := strings.TrimSpace(c.FullPath())
	if path == "" {
		path = c.Request.URL.Path
	}
	return c.Request.Method + " " + path
}

func resolveClientIP(c *gin.Context, resolver *ClientIPResolver) (string, error) {
	if resolver != nil {
		address, err := resolver.Resolve(c.Request.RemoteAddr, c.GetHeader("X-Forwarded-For"))
		if err == nil {
			return address.String(), nil
		}
		// Header 格式错误时只退回 TCP 对端，绝不退回 Gin 对转发头的宽松默认值。
		host, _, splitErr := net.SplitHostPort(c.Request.RemoteAddr)
		if splitErr == nil {
			return host, err
		}
		return c.Request.RemoteAddr, err
	}
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err == nil {
		return host, nil
	}
	return c.Request.RemoteAddr, err
}
