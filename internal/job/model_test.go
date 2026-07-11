package job

import "testing"

func TestValidateTransition(t *testing.T) {
	if err := ValidateTransition(StatusPending, StatusRunning); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTransition(StatusSuccess, StatusRunning); err == nil {
		t.Fatal("terminal state moved backwards")
	}
}
