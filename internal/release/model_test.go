package release

import (
	"errors"
	"testing"
)

func TestValidateTransition(t *testing.T) {
	tests := []struct {
		name    string
		from    string
		to      string
		wantErr bool
	}{
		{name: "approve", from: StatusPendingApproval, to: StatusApproved},
		{name: "reject", from: StatusPendingApproval, to: StatusRejected},
		{name: "bind run", from: StatusApproved, to: StatusSubmitted},
		{name: "cannot skip approval", from: StatusPendingApproval, to: StatusSubmitted, wantErr: true},
		{name: "cannot revive rejected release", from: StatusRejected, to: StatusApproved, wantErr: true},
		{name: "submitted is terminal", from: StatusSubmitted, to: StatusApproved, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateTransition(test.from, test.to)
			if test.wantErr && !errors.Is(err, ErrConflict) {
				t.Fatalf("ValidateTransition() error = %v, want conflict", err)
			}
			if !test.wantErr && err != nil {
				t.Fatalf("ValidateTransition() error = %v", err)
			}
		})
	}
}
