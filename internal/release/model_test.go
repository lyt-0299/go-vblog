package release

import "testing"

func TestReleaseStateMachine(t *testing.T) {
	if err := ValidateTransition(StatusPendingApproval, StatusApproved); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTransition(StatusSuccess, StatusDeploying); err == nil {
		t.Fatal("successful release moved backwards")
	}
}
