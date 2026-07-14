package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/requestid"
)

// 审计表、日志关联字段和响应头共享同一上限；避免业务成功后异步审计因列超长而失败。
const maxIncomingRequestIDLength = 64

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 中间件只校验上游编号的语法，不能证明 Header 来自可信网关。
		// 生产入口还必须由网关删除外部同名 Header、写入自己的编号，并禁止绕过网关直连。
		// 空值、超长值和包含特殊字符的值由本服务重建，避免任意文本进入日志与响应头。
		id, ok := normalizeIncomingRequestID(c.GetHeader("X-Request-ID"))
		if !ok {
			id = requestid.New()
		}
		c.Set(requestid.ContextKey, id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

func normalizeIncomingRequestID(raw string) (string, bool) {
	id := strings.TrimSpace(raw)
	if id == "" || len(id) > maxIncomingRequestIDLength {
		return "", false
	}
	for i := 0; i < len(id); i++ {
		char := id[i]
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '-' || char == '_' || char == '.' || char == ':' {
			continue
		}
		return "", false
	}
	return id, true
}
