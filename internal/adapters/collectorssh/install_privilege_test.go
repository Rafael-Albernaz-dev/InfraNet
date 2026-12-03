package collectorssh

import (
	"bytes"
	"context"
	"io"
	"testing"
)

func TestSudoReceivesPasswordOnlyAfterItsCompletePrompt(t *testing.T) {
	const prompt = "InfraNet-sudo-fixture:"
	const secret = "synthetic-fixture-value"
	done := make(chan error, 1)
	input := &recordedSudoInput{done: done}
	signals := &collectorPrivilegeSignals{needle: prompt, signal: make(chan struct{}, 1), out: io.Discard}
	run := &privilegedSession{in: input, done: done, stderr: signals}
	// Some installations use a sudo rule that needs no password.
	done <- nil
	if _, err := run.wait(context.Background(), "update", []byte(secret)); err != nil || input.Len() != 0 {
		t.Fatal("password was sent without a sudo prompt")
	}
	if _, err := signals.Write([]byte("InfraNet-sudo-")); err != nil || len(signals.signal) != 0 {
		t.Fatal("partial prompt requested the password")
	}
	if _, err := signals.Write([]byte("fixture:")); err != nil || len(signals.signal) != 1 {
		t.Fatal("complete prompt did not request the password")
	}
	password := []byte(secret)
	if _, err := run.wait(context.Background(), "update", password); err != nil {
		t.Fatalf("prompt handling failed: %v", err)
	}
	if input.String() != secret+"\n" || !bytes.Equal(password, make([]byte, len(secret))) {
		t.Fatal("sudo input delivery or subsequent password clearing failed")
	}
}

type recordedSudoInput struct {
	bytes.Buffer
	done chan error
}

func (input *recordedSudoInput) Write(chunk []byte) (int, error) {
	n, err := input.Buffer.Write(chunk)
	input.done <- err
	return n, err
}

func (input *recordedSudoInput) Close() error { return nil }
