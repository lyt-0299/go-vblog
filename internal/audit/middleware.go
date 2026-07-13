package audit

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"strconv"
	"time"
	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/requestid"
)

func Middleware(recorder *Recorder) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if c.Request.URL.Path == "/healthz" || c.Request.Method == "GET" {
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
			// 审计只保存稳定错误码，不复制可能含 SQL、地址或用户输入的原始错误文本。
			if appErr, ok := apperror.From(c.Errors.Last().Err); ok {
				failure = strconv.Itoa(appErr.Code)
			} else {
				failure = "internal_error"
			}
		}
		event := Event{EventID: requestid.New(), ActorType: actorType, ActorID: actorID, ActorName: actorName, ResourceType: "http", Action: c.Request.Method + " " + c.FullPath(), Method: c.Request.Method, Path: c.Request.URL.Path, RequestID: c.GetString(requestid.ContextKey), IP: c.ClientIP(), Success: c.Writer.Status() < 400, StatusCode: c.Writer.Status(), Failure: failure, Payload: []byte(`{}`), OccurredAt: time.Now().UTC()}
		if !recorder.Emit(event) {
			recorder.log.Warn("audit queue full", "request_id", event.RequestID, "dropped", recorder.Dropped(), "event", fmt.Sprintf("%s %s", event.Method, event.Path))
		}
	}
}
