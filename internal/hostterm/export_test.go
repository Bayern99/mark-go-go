package hostterm

import (
	"context"
	"os"
)

func SetCreateTempForTest(fn func(pattern string) (*os.File, error)) func() {
	previous := createTemp
	createTemp = fn
	return func() { createTemp = previous }
}

func OpenForTest(ctx context.Context, goos string, getenv func(string) string, commandLine string, Command Command) error {
	return open(ctx, goos, getenv, commandLine, Command)
}
