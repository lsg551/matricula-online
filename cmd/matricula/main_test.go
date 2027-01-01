package main

import (
	"bytes"
	"errors"
	"testing"
)

// Test_run tests the [run] function.
func Test_run(t *testing.T) {
	t.Parallel()

	args := []string{"matricula"}

	tests := []struct {
		name         string       // description of this test case
		args         []string     // command-line arguments to pass to main
		wantExitCode int          // expected exit code (0 for success, non-zero for failure)
		wantErr      errTestFn    // expected error
		wantUsageErr bool         // the error must be a [usageError], which main prints as "Incorrect usage: …"
		wantStdout   streamTestFn // expected standard output (if any)
		wantStderr   streamTestFn // expected standard error output (if any)
	}{
		{
			name:         "no arguments prints help",
			args:         args,
			wantExitCode: 0,
			wantErr:      noErr,
			wantStdout: chain(
				contains("NAME:", "USAGE:"),
				containsNot("error", "err", "invalid", "required", "unknown"),
			),
			wantStderr: isEmpty,
		},
		{
			name:         "unknown command errors",
			args:         append(args, "unknowncmd"),
			wantExitCode: 1,
			wantErr:      errContains(`unknown command "unknowncmd"`),
			wantUsageErr: true,
			wantStdout:   isEmpty,
			wantStderr:   isEmpty, // run returns an error, main prints it to stderr...
		},
		{
			name:         "unknown command suggests the closest one",
			args:         append(args, "gst"),
			wantExitCode: 1,
			wantErr:      errContains(`unknown command "gst". Did you mean "get"?`),
			wantUsageErr: true,
			wantStdout:   isEmpty,
			wantStderr:   isEmpty, // run returns an error, main prints it to stderr...
		},
		{
			name:         "unknown flag errors",
			args:         append(args, "--unknownflag"),
			wantExitCode: 1,
			wantErr:      errContains("flag provided but not defined: -unknownflag"),
			wantStdout:   isEmpty,
			wantStderr:   isEmpty, // run returns an error, main prints it to stderr...
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stdin, stdout, stderr bytes.Buffer

			exitCode, err := run(t.Context(), tt.args, &stdin, &stdout, &stderr)

			if exitCode != tt.wantExitCode {
				t.Errorf("run() exit code = %d, want %d", exitCode, tt.wantExitCode)
			}
			if err != nil && exitCode == 0 {
				t.Errorf("run() returned error: %v, but expected success", err)
			}
			if err := tt.wantErr(t, err); err != nil {
				t.Errorf("run() error check: %v", err)
			}
			if tt.wantUsageErr {
				if _, ok := errors.AsType[usageError](err); !ok {
					t.Errorf("run() error = %T, want a usageError", err)
				}
			}
			if err := tt.wantStdout(t, &stdout); err != nil {
				t.Errorf("stdout validation failed: %v", err)
			}
			if err := tt.wantStderr(t, &stderr); err != nil {
				t.Errorf("stderr validation failed: %v", err)
			}
		})
	}
}
