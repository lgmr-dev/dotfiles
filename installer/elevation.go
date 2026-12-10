package installer

import (
	"context"
	"os/exec"
	"time"
)

type ElevationDriver interface {
	Elevate(context.Context, Plan) (func() error, error)
}

func noElevation() error { return nil }

func KeepSudoAlive(ctx context.Context, sudo string, authenticate func(context.Context) error) (func() error, error) {
	return keepSudoAlive(ctx, sudo, authenticate, time.Minute)
}

func keepSudoAlive(ctx context.Context, sudo string, authenticate func(context.Context) error, interval time.Duration) (func() error, error) {
	if err := authenticate(ctx); err != nil {
		return nil, err
	}
	refresh, cancel := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-refresh.Done():
				return
			case <-ticker.C:
			}
			output, err := exec.CommandContext(refresh, sudo, "-n", "-v").CombinedOutput()
			if err != nil && refresh.Err() == nil {
				reportDetail(ctx, "Administrator credential refresh stopped (%v%s); a later privileged step asks again if needed.", err, nativeDiagnostic(output))
				return
			}
		}
	}()
	return func() error {
		cancel()
		<-stopped
		return nil
	}, nil
}

func (d *NativeDriver) Elevate(ctx context.Context, plan Plan) (func() error, error) {
	if d.Elevation == nil {
		return noElevation, nil
	}
	for _, op := range plan.Operations {
		if !mutating(op.Action) && plan.ResourceResume == nil {
			continue
		}
		r, ok := d.Catalog.Resource(op.Resource)
		if !ok {
			continue
		}
		provider, err := d.provider(r)
		if err != nil {
			continue
		}
		needed := false
		switch p := provider.(type) {
		case *LinuxAPTDriver:
			needed = p.Authenticate != nil
		case *HomebrewBootstrapDriver:
			needed = p.Authenticate != nil
		case *AppleCLTDriver:
			needed = p.Authenticate != nil
		case *KeyboardAccessDriver:
			needed = p.Authenticate != nil
		}
		if needed {
			return d.Elevation(ctx)
		}
	}
	return noElevation, nil
}
