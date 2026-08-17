package validators

import (
	"errors"

	"github.com/urfave/cli/v3"
)

type Validator[T any] func(T) error

// WrapExit wraps a validator function to return cli.ExitCoder errors.
// If the original validator returns a non-cli.ExitCoder error, it is wrapped
// in a cli.Exit with the specified exit code.
func WrapExit[T any](validator Validator[T], code int) Validator[T] {
	return func(v T) error {
		err := validator(v)
		if err != nil {
			if _, ok := errors.AsType[cli.ExitCoder](err); !ok {
				return cli.Exit(err, code)
			}
		}
		return err
	}
}

// And combines two validators with a logical AND. The combined validator
// returns nil if both validators return nil, otherwise returns the error
// from the first validator that fails.
func And[T any](validator1 Validator[T], validator2 Validator[T]) Validator[T] {
	return func(v T) error {
		if err := validator1(v); err != nil {
			return err
		}
		return validator2(v)
	}
}

// Or combines two validators with a logical OR. The combined validator
// returns nil if at least one validator returns nil, otherwise returns the
// error from the second validator.
func Or[T any](validator1 Validator[T], validator2 Validator[T]) Validator[T] {
	return func(v T) error {
		if err := validator1(v); err == nil {
			return nil
		}
		return validator2(v)
	}
}

// Range turns an element validator into a slice validator by applying it
// to every element of a slice. It returns the first error encountered.
//
// Example:
//
//	Range(ValidateURL) => func([]string) error
func Range[E any](elementValidator Validator[E]) Validator[[]E] {
	return func(v []E) error {
		for _, item := range v {
			if err := elementValidator(item); err != nil {
				return err
			}
		}
		return nil
	}
}

// RangeFor is a variant of [Range] that supports custom slice types that have
// an underlying type of []E (e.g., type MyStrings []string).
func RangeFor[S ~[]E, E any](validator Validator[E]) Validator[S] {
	return func(v S) error {
		for _, item := range v {
			if err := validator(item); err != nil {
				return err
			}
		}
		return nil
	}
}
