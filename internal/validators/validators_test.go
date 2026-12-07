package validators

import (
	"errors"
	"testing"

	"github.com/urfave/cli/v3"
)

func TestValidateYear(t *testing.T) {
	t.Parallel()

	tests := []struct {
		year    int
		wantErr bool
	}{
		{1850, false},
		{1000, false},
		{2999, false},
		{999, true},
		{3000, true},
		{0, true},
		{-1, true},
	}

	for _, tt := range tests {
		if err := ValidateYear(tt.year); (err != nil) != tt.wantErr {
			t.Errorf("ValidateYear(%d) error = %v, wantErr %v", tt.year, err, tt.wantErr)
		}
	}
}

func TestValidateURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		url     string
		wantErr bool
	}{
		{"https://example.com/path", false},
		{"http://localhost:8080/", false},
		{"", true},
		{"not a url", true},
		{"://bad", true},
	}

	for _, tt := range tests {
		if err := ValidateURL(tt.url); (err != nil) != tt.wantErr {
			t.Errorf("ValidateURL(%q) error = %v, wantErr %v", tt.url, err, tt.wantErr)
		}
	}
}

func TestValidateSTDIN(t *testing.T) {
	t.Parallel()

	if err := ValidateSTDIN("-"); err != nil {
		t.Errorf("ValidateSTDIN(\"-\") = %v, want nil", err)
	}
	for _, s := range []string{"", "x", "--"} {
		if err := ValidateSTDIN(s); err == nil {
			t.Errorf("ValidateSTDIN(%q) = nil, want error", s)
		}
	}
}

func TestValidateFilepath(t *testing.T) {
	t.Parallel()

	if err := ValidateFilepath("/tmp/out"); err != nil {
		t.Errorf("ValidateFilepath() = %v, want nil", err)
	}
	for _, s := range []string{"", "-"} {
		if err := ValidateFilepath(s); err == nil {
			t.Errorf("ValidateFilepath(%q) = nil, want error", s)
		}
	}
}

func TestWrapExit(t *testing.T) {
	t.Parallel()

	if err := WrapExit(ValidateYear, 7)(1850); err != nil {
		t.Errorf("WrapExit() for a valid value = %v, want nil", err)
	}

	err := WrapExit(ValidateYear, 7)(0)
	ec, ok := errors.AsType[cli.ExitCoder](err)
	if !ok {
		t.Fatalf("error %v is not a cli.ExitCoder", err)
	}
	if ec.ExitCode() != 7 {
		t.Errorf("ExitCode() = %d, want 7", ec.ExitCode())
	}
}

func TestAnd(t *testing.T) {
	t.Parallel()

	pass := func(int) error { return nil }
	fail := func(int) error { return errors.New("boom") }

	if err := And(pass, pass)(0); err != nil {
		t.Errorf("And(pass, pass) = %v, want nil", err)
	}
	if err := And(fail, pass)(0); err == nil {
		t.Error("And(fail, pass) = nil, want error")
	}
	if err := And(pass, fail)(0); err == nil {
		t.Error("And(pass, fail) = nil, want error")
	}
}

func TestOr(t *testing.T) {
	t.Parallel()

	pass := func(int) error { return nil }
	fail := func(int) error { return errors.New("boom") }

	if err := Or(fail, pass)(0); err != nil {
		t.Errorf("Or(fail, pass) = %v, want nil", err)
	}
	if err := Or(pass, fail)(0); err != nil {
		t.Errorf("Or(pass, fail) = %v, want nil", err)
	}
	if err := Or(fail, fail)(0); err == nil {
		t.Error("Or(fail, fail) = nil, want error")
	}
}

func TestRange(t *testing.T) {
	t.Parallel()

	v := Range(ValidateYear)
	if err := v([]int{1850, 1900}); err != nil {
		t.Errorf("Range() = %v, want nil", err)
	}
	if err := v([]int{1850, 0}); err == nil {
		t.Error("Range() = nil, want error")
	}
	if err := v(nil); err != nil {
		t.Errorf("Range(nil) = %v, want nil", err)
	}
}

func TestRangeFor(t *testing.T) {
	t.Parallel()

	type years []int
	v := RangeFor[years, int](ValidateYear)

	if err := v(years{1850, 1900}); err != nil {
		t.Errorf("RangeFor() = %v, want nil", err)
	}
	if err := v(years{0}); err == nil {
		t.Error("RangeFor() = nil, want error")
	}
}
