package kube

import (
	"testing"
	"time"
)

func TestExecPolicyAllowsNarrowCommandAndCapsTimeout(t *testing.T) {
	policy, _ := NewExecPolicy([]string{"env", "cat"}, 30*time.Second)
	request, err := policy.Validate(ExecRequest{Namespace: "prod", Pod: "web-0", Container: "app", Command: []string{"env"}, Timeout: time.Minute})
	if err != nil || request.Timeout != 30*time.Second {
		t.Fatalf("request=%+v err=%v", request, err)
	}
}

func TestExecPolicyRejectsShell(t *testing.T) {
	policy, _ := NewExecPolicy([]string{"env", "cat"}, 30*time.Second)
	_, err := policy.Validate(ExecRequest{Namespace: "prod", Pod: "web-0", Container: "app", Command: []string{"sh", "-c", "cat /etc/passwd"}})
	if err == nil {
		t.Fatal("expected shell rejection")
	}
}
