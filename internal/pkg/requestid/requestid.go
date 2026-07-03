package requestid

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

const ContextKey = "request_id"

func New() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err == nil {
		return hex.EncodeToString(buf)
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
