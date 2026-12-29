package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type modVersion struct {
	Version string
	Time    time.Time
}

func resolveModuleVersion(ctx context.Context, mod, version string) (mv *modVersion, goversion goVersion, rerr error) {
	t0 := time.Now()
	defer func() {
		metricGoproxyResolveVersionDuration.Observe(time.Since(t0).Seconds())
	}()

	gv, gobin, err := ensureMostRecentSDK(ctx)
	if err != nil {
		return nil, goVersion{}, fmt.Errorf("ensuring most recent toolchain while resolving module version: %v (%w)", err, errTempFailure)
	}

	cmdDir, err := newCommandDir(ctx, "resolvemodversion")
	if err != nil {
		return nil, goVersion{}, fmt.Errorf("making temp dir %v (%w)", err, errTempFailure)
	}
	defer removeCommandDir(ctx, cmdDir)

	defer func() {
		if rerr != nil {
			metricResolveVersionErrors.Inc()
		}
	}()

	if release, err := commandAcquire(ctx); err != nil {
		return nil, goVersion{}, err
	} else {
		defer release()
	}

	cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	const goproxy = true
	const cgo = false
	cmd := makeCommand(cmdCtx, cmdDir, cmdDir, gv.String(), goproxy, cgo, nil, gobin, "list", "-x", "-m", "-json", "--", mod+"@"+version)
	stderr := &strings.Builder{}
	cmd.Stderr = stderr
	output, err := cmd.Output()
	if err != nil {
		return nil, goVersion{}, fmt.Errorf("resolving module version: %v (error output: %q)", err, stderr.String())
	}

	var info modVersion
	if err := json.Unmarshal(output, &info); err != nil {
		return nil, goVersion{}, fmt.Errorf("%w: parsing json returned by go list: %v", errRemote, err)
	} else if info.Version == "" {
		return nil, goVersion{}, fmt.Errorf("%w: empty version from go list", errRemote)
	}
	return &info, gv, nil
}
