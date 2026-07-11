package kube

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type ExecRequest struct {
	Namespace string
	Pod       string
	Container string
	Command   []string
	Timeout   time.Duration
}

type ExecPolicy struct {
	allowed    map[string]struct{}
	maxTimeout time.Duration
}

func NewExecPolicy(allowedCommands []string, maxTimeout time.Duration) (*ExecPolicy, error) {
	if maxTimeout <= 0 {
		return nil, errors.New("positive exec max timeout is required")
	}
	allowed := make(map[string]struct{}, len(allowedCommands))
	for _, command := range allowedCommands {
		command = strings.TrimSpace(command)
		if command != "" && !strings.Contains(command, "/") {
			allowed[command] = struct{}{}
		}
	}
	if len(allowed) == 0 {
		return nil, errors.New("at least one exec command is required")
	}
	return &ExecPolicy{allowed: allowed, maxTimeout: maxTimeout}, nil
}

func (p *ExecPolicy) Validate(request ExecRequest) (ExecRequest, error) {
	if strings.TrimSpace(request.Namespace) == "" || strings.TrimSpace(request.Pod) == "" || strings.TrimSpace(request.Container) == "" {
		return ExecRequest{}, errors.New("namespace, pod and container are required")
	}
	if len(request.Command) == 0 || len(request.Command) > 16 {
		return ExecRequest{}, errors.New("exec command must contain 1 to 16 arguments")
	}
	command := strings.TrimSpace(request.Command[0])
	if _, ok := p.allowed[command]; !ok {
		return ExecRequest{}, fmt.Errorf("exec command %q is not allowed", command)
	}
	for _, argument := range request.Command {
		if strings.ContainsRune(argument, '\x00') {
			return ExecRequest{}, errors.New("exec argument contains NUL")
		}
	}
	if request.Timeout <= 0 || request.Timeout > p.maxTimeout {
		request.Timeout = p.maxTimeout
	}
	request.Command[0] = command
	return request, nil
}
