//go:build !darwin

package platform

import (
	"context"
	"errors"
)

func Discover(context.Context) ([]string, error) {
	return nil, errors.New("automatic database discovery is available on macOS")
}
