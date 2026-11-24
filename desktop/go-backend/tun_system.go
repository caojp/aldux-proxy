package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const systemCommandTimeout = 15 * time.Second

func tunHelperEnvironment() []string {
	environment := os.Environ()
	filtered := environment[:0]
	for _, entry := range environment {
		key, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(key, "ALDUX_PROXY_TOKEN") {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

type tunCleanup struct {
	mu    sync.Mutex
	funcs []func() error
	once  sync.Once
	err   error
}

func (c *tunCleanup) add(fn func() error) {
	c.mu.Lock()
	c.funcs = append(c.funcs, fn)
	c.mu.Unlock()
}

func (c *tunCleanup) Close() error {
	c.once.Do(func() {
		c.mu.Lock()
		funcs := append([]func() error(nil), c.funcs...)
		c.mu.Unlock()
		for i := len(funcs) - 1; i >= 0; i-- {
			if err := funcs[i](); err != nil {
				c.err = errors.Join(c.err, err)
			}
		}
	})
	return c.err
}

func (c *tunCleanup) rollback(err error) error {
	return errors.Join(err, c.Close())
}

func runSystemCommand(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), systemCommandTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if ctx.Err() != nil {
		return fmt.Errorf("%s timed out", name)
	}
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if detail != "" {
			return fmt.Errorf("%s failed: %w: %s", name, err, detail)
		}
		return fmt.Errorf("%s failed: %w", name, err)
	}
	return nil
}

func systemCommandOutput(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), systemCommandTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s timed out", name)
	}
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if detail != "" {
			return "", fmt.Errorf("%s failed: %w: %s", name, err, detail)
		}
		return "", fmt.Errorf("%s failed: %w", name, err)
	}
	return string(output), nil
}
