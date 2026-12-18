package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func Discover(ctx context.Context) ([]string, error) {
	processes, err := exec.CommandContext(ctx, "/usr/bin/pgrep", "-u", strconv.Itoa(os.Geteuid()), "-x", "Joria").Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return []string{}, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("find Joria process: %w", err)
	}

	pids := strings.Fields(string(processes))
	if len(pids) == 0 {
		return []string{}, nil
	}
	files, err := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-p", strings.Join(pids, ","), "-Fn0").Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 && len(exit.Stderr) == 0 {
			return parseOpenFiles(string(files)), nil
		}
		return nil, fmt.Errorf("inspect files opened by Joria: %w", err)
	}

	return parseOpenFiles(string(files)), nil
}
