package runner

import (
	"errors"
	"fmt"
	"testing"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/orchestra"
)

func TestPollFailure_NamesTheLastReadFailureWithoutItsWrapperText(t *testing.T) {
	read := diag.New(diag.CodeAgentNotReady, "the agent could not read the screen yet", "", errors.New("snapshot failed"))
	err := &orchestra.FindTimeoutError{ElapsedMs: 100, PollCount: 3, LastReadErr: fmt.Errorf("GET /tree on 127.0.0.1:8765: %w", read)}

	result := pollFailure(err, "not visible")

	const want = "not visible (last screen read failed: the agent could not read the screen yet)"
	if got := detailOrEmpty(result.Detail); got != want {
		t.Fatalf("detail = %q, want %q", got, want)
	}
	if result.Code != diag.CodeToolTimeout {
		t.Fatalf("code = %q, want %q", result.Code, diag.CodeToolTimeout)
	}
}
