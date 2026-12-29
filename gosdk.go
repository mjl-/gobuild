package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"xmjl.nl/goreleases"
)

type goVersion struct {
	major, minor, patch int    // go1.19 would be {1,19,0}.
	more                string // "rc1" for go1.19rc1.
}

func (v goVersion) String() string {
	s := fmt.Sprintf("go%d.%d", v.major, v.minor)
	// Per go1.21, the first release is go1.21.0.
	if v.patch > 0 || v.major == 1 && v.minor >= 21 {
		s += fmt.Sprintf(".%d", v.patch)
	}
	s += v.more
	return s
}

// simple number for comparison. 8 bits should be fine.
// we disregard "more" for comparisons.
func (v goVersion) num() int {
	return v.major<<16 | v.minor<<8 | v.patch<<0
}

// If not nil, we don't allow using any Go toolchain older than this.
var sdkVersionOldest *goVersion

// If not nil, we don't allow using this or newer Go toolchains.
var sdkVersionStop *goVersion

type target struct {
	Goos   string
	Goarch string
}

func (t target) osarch() string {
	return t.Goos + "/" + t.Goarch
}

// List of targets from "go tool dist list", bound to be out of date here; should probably generate on startup, or when we get the first sdk installed.
// Android and darwin/arm* cannot build on my linux/amd64 machine.
// Note: list will be sorted after startup by readRecentBuilds, most used first.
type xtargets struct {
	sync.Mutex
	use      map[string]int // Used for popularity, and for validating build requests.
	totalUse int
	list     []target

	// Targets available for buildling. Use without lock.
	available map[string]struct{}
}

var targets = &xtargets{
	sync.Mutex{},
	map[string]int{},
	0,
	[]target{
		{"aix", "ppc64"},
		{"android", "386"},
		{"android", "amd64"},
		{"android", "arm"},
		{"android", "arm64"},
		{"darwin", "amd64"},
		{"darwin", "arm64"},
		{"dragonfly", "amd64"},
		{"freebsd", "386"},
		{"freebsd", "amd64"},
		{"freebsd", "arm"},
		{"freebsd", "arm64"},
		{"illumos", "amd64"},
		{"ios", "amd64"},
		{"ios", "arm64"},
		{"js", "wasm"},
		{"linux", "386"},
		{"linux", "amd64"},
		{"linux", "arm"},
		{"linux", "arm64"},
		{"linux", "loong64"},
		{"linux", "mips"},
		{"linux", "mips64"},
		{"linux", "mips64le"},
		{"linux", "mipsle"},
		{"linux", "ppc64"},
		{"linux", "ppc64le"},
		{"linux", "riscv64"},
		{"linux", "s390x"},
		{"netbsd", "386"},
		{"netbsd", "amd64"},
		{"netbsd", "arm"},
		{"netbsd", "arm64"},
		{"openbsd", "386"},
		{"openbsd", "amd64"},
		{"openbsd", "arm"},
		{"openbsd", "arm64"},
		{"openbsd", "ppc64"},
		{"openbsd", "riscv64"},
		{"plan9", "386"},
		{"plan9", "amd64"},
		{"plan9", "arm"},
		{"solaris", "amd64"},
		// {"wasip1", "wasm"},
		{"windows", "386"},
		{"windows", "amd64"},
		{"windows", "arm64"},
	},
	map[string]struct{}{},
}

func init() {
	for _, t := range targets.list {
		targets.use[t.osarch()] = 0
		targets.available[t.osarch()] = struct{}{}
	}
}

func (t *xtargets) get() []target {
	t.Lock()
	defer t.Unlock()
	return t.list
}

func (t *xtargets) valid(target string) bool {
	t.Lock()
	defer t.Unlock()
	_, ok := t.use[target]
	return ok
}

// must be called with lock held.
func (t *xtargets) sort() {
	n := make([]target, len(t.list))
	copy(n, t.list)
	sort.SliceStable(n, func(i, j int) bool {
		return t.use[n[i].osarch()] > t.use[n[j].osarch()]
	})
	t.list = n
}

func (t *xtargets) increase(target string) {
	t.Lock()
	defer t.Unlock()
	t.use[target]++
	t.totalUse++
	if t.totalUse <= 32 || t.totalUse%32 == 0 {
		t.sort()
	}
}

var sdk struct {
	sync.Mutex
	installed     map[string]struct{}
	lastSupported time.Time // When last supported list was fetched. We normally fetch at most once per hour.
	lastList      time.Time // When last full list of all toolchains was fetched. We allow once per minute.
	supportedList []string  // List of latest supported releases, from https://go.dev/dl/?mode=json.
	installedList []string  // List of all other installed releases.
	lastUse       map[string]time.Time

	fetch struct {
		sync.Mutex
		status map[string]error
	}
}

func initSDK() {
	sdk.installed = map[string]struct{}{}
	sdk.lastUse = map[string]time.Time{}
	l, err := os.ReadDir(config.SDKDir)
	if err != nil {
		log.Fatalf("readdir sdk: %v", err)
	}
	for _, e := range l {
		if strings.HasPrefix(e.Name(), "go") {
			sdk.installed[e.Name()] = struct{}{}
		}
	}
	sdkUpdateInstalledList()

	sdk.fetch.status = map[string]error{}
}

func allowedNewBuildGoVersion(goversion string) bool {
	if config.SDKVersionsNewBuild == nil {
		return true
	}
	sdk.Lock()
	defer sdk.Unlock()
	if config.SDKVersionsNewBuild.Supported && sdkIsSupported(goversion) {
		return true
	}
	if !config.SDKVersionsNewBuild.Next {
		return false
	}
	if len(sdk.supportedList) == 0 {
		return false
	}
	v, err := parseGoVersion(sdk.supportedList[0])
	if err != nil {
		return true
	}
	rv, err := parseGoVersion(goversion)
	if err != nil {
		return false
	}
	return rv.num() > v.num()
}

// Lock must be held by caller.
func sdkIsSupported(goversion string) bool {
	return slices.Contains(sdk.supportedList, goversion)
}

// Lock must be held by caller.
func sdkUpdateList(ctx context.Context, supported []goreleases.Release) (newestAllowed string) {
	sdk.supportedList = []string{}
	for _, rel := range supported {
		sdk.supportedList = append(sdk.supportedList, rel.Version)
		if newestAllowed != "" {
			continue
		}
		if sdkVersionStop == nil {
			newestAllowed = rel.Version
		} else if gv, err := parseGoVersion(rel.Version); err != nil {
			logger(ctx).Error("parsing go version from listing released go toolchain", "goversion", rel.Version, "err", err)
		} else if gv.num() < sdkVersionStop.num() {
			newestAllowed = gv.String()
		}
	}
	return
}

// Lock must be held by calling.
func sdkUpdateInstalledList() {
	l := []string{}
	for goversion := range sdk.installed {
		if !sdkIsSupported(goversion) {
			l = append(l, goversion)
		}
	}
	sort.Slice(l, func(i, j int) bool {
		return l[j] < l[i]
	})
	sdk.installedList = l
}

func ensureMostRecentSDK(ctx context.Context) (goVersion, string, error) {
	newestAllowed, _, _ := listSDK(context.WithoutCancel(ctx))
	if newestAllowed == "" {
		return goVersion{}, "", fmt.Errorf("%w: no supported go versions", errServer)
	}
	if gv, gobin, err := ensureSDK(ctx, newestAllowed); err != nil {
		return goVersion{}, "", err
	} else {
		return gv, gobin, nil
	}
}

func listSDK(ctx context.Context) (newestAllowed string, supported []string, remainingAvailable []string) {
	now := time.Now()
	sdk.Lock()
	if now.Sub(sdk.lastSupported) <= time.Hour {
		defer sdk.Unlock()
	} else {
		// Don't hold lock while requesting. Don't let others make the same request.
		sdk.lastSupported = now
		sdk.Unlock()

		// todo: set a (low) timeout on the request
		supported, err := goreleases.ListSupported()
		sdk.Lock()
		defer sdk.Unlock()
		if err != nil {
			logger(ctx).Error("listing supported go releases", "err", err)
		} else {
			newestAllowed = sdkUpdateList(ctx, supported)
			sdkUpdateInstalledList()
		}
	}
	supported = sdk.supportedList
	remainingAvailable = sdk.installedList
	// Better to return a toolchain that will result in later ensure failure, than to claim there is no toolchain.
	if newestAllowed == "" && len(supported) > 0 {
		newestAllowed = supported[0]
	}
	return
}

var errBadGoversion = errors.New("bad goversion")

func parseGoVersion(s string) (goVersion, error) {
	r := goVersion{major: 1}

	// Reproducible builds work from go1.13 onwards. Refuse earlier versions.
	if !strings.HasPrefix(s, "go1.") {
		return r, fmt.Errorf(`must start with "go1."`)
	}
	s = strings.TrimPrefix(s, "go1.")

	// Handle "rc" and "beta" versions by stripping those parts.
	if t := strings.SplitN(s, "rc", 2); len(t) == 2 {
		r.more = "rc" + t[1]
		s = t[0]
	} else if t := strings.SplitN(s, "beta", 2); len(t) == 2 {
		r.more = "beta" + t[1]
		s = t[0]
	}
	t := strings.Split(s, ".")
	if len(t) != 1 && len(t) != 2 {
		return r, fmt.Errorf("need 0 or 1 dot")
	}
	minor, err := strconv.ParseInt(t[0], 10, 32)
	if err != nil {
		return r, fmt.Errorf(`invalid number after "go1."`)
	}
	r.minor = int(minor)
	if len(t) == 2 {
		patch, err := strconv.ParseInt(t[1], 10, 32)
		if err != nil {
			return r, fmt.Errorf("invalid last number")
		}
		r.patch = int(patch)
	}
	if r.minor < 13 {
		return r, fmt.Errorf("old version, must be >=go1.13")
	}

	return r, nil
}

func ensureGobin(goversion string) (string, error) {
	gobin := filepath.Join(config.SDKDir, goversion, "bin", "go"+goexe())
	if !filepath.IsAbs(gobin) {
		gobin = filepath.Join(workdir, gobin)
	}
	if _, err := os.Stat(gobin); err != nil {
		return "", fmt.Errorf("unknown toolchain %q: %v", goversion, err)
	}
	return gobin, nil
}

func ensureSDK(ctx context.Context, goversion string) (goVersion, string, error) {
	gv, err := parseGoVersion(goversion)
	if err != nil {
		return goVersion{}, "", fmt.Errorf("%w: %s", errBadGoversion, err)
	}
	if sdkVersionOldest != nil && gv.num() < sdkVersionOldest.num() {
		return goVersion{}, "", fmt.Errorf("%w: version older than %s not allowed by config", errBadGoversion, sdkVersionOldest.String())
	}
	if sdkVersionStop != nil && gv.num() >= sdkVersionStop.num() {
		return goVersion{}, "", fmt.Errorf("%w: version equal or newer than %s not allowed by config", errBadGoversion, sdkVersionStop.String())
	}

	// See if this is an SDK we know we have installed.
	sdk.Lock()
	if _, ok := sdk.installed[goversion]; ok {
		sdk.lastUse[goversion] = time.Now()
		sdk.Unlock()
		gobin, err := ensureGobin(goversion)
		return gv, gobin, err
	}
	sdk.Unlock()

	// Not installed yet. Let's see if we've fetched it before. If we tried and failed
	// before, we won't try again (during the lifetime of this process). If another
	// goroutine has installed it while we were waiting on the lock, we know this by
	// the presence of an entry in status, without an error.
	sdk.fetch.Lock()
	defer sdk.fetch.Unlock()
	if err, ok := sdk.fetch.status[goversion]; ok {
		return gv, "", err
	}

	sdk.Lock()
	var list bool
	if time.Since(sdk.lastList) > time.Minute {
		list = true
		sdk.lastList = time.Now()
	}
	sdk.Unlock()

	var rels []goreleases.Release
	if list {
		rels, err = goreleases.ListAll()
		if err != nil {
			err = fmt.Errorf("%w: listing known releases: %v", errRemote, err)
			sdk.fetch.status[goversion] = err
			return goVersion{}, "", err
		}
	}
	for _, rel := range rels {
		if rel.Version != goversion {
			continue
		}

		f, err := goreleases.FindFile(rel, runtime.GOOS, runtime.GOARCH, "archive")
		if err != nil {
			err = fmt.Errorf("%w: finding release file: %v", errServer, err)
			sdk.fetch.status[goversion] = err
			return goVersion{}, "", err
		}
		tmpdir, err := os.MkdirTemp(config.SDKDir, "tmpsdk")
		if err != nil {
			err = fmt.Errorf("%w: making tempdir for sdk: %v", errServer, err)
			sdk.fetch.status[goversion] = err
			return goVersion{}, "", err
		}
		defer func() {
			if err := os.RemoveAll(tmpdir); err != nil {
				logger(ctx).Error("removing tmpdir for new sdk", "err", err, "dir", tmpdir)
			}
		}()

		logger(ctx).Info("fetching sdk", "goversion", goversion)

		if err := goreleases.Fetch(f, tmpdir, nil); err != nil {
			err = fmt.Errorf("%w: installing sdk: %v", errServer, err)
			sdk.fetch.status[goversion] = err
			return goVersion{}, "", err
		}
		gobin := filepath.Join(tmpdir, "go", "bin", "go"+goexe())
		if !filepath.IsAbs(gobin) {
			gobin = filepath.Join(workdir, gobin)
		}
		ctx = context.WithoutCancel(ctx)
		if err := checkSDK(ctx, gobin, goversion); err != nil {
			err = fmt.Errorf("%w: checking if toolchain works: %v", errServer, err)
			sdk.fetch.status[goversion] = err
			return goVersion{}, "", err
		} else if err := os.Rename(filepath.Join(tmpdir, "go"), filepath.Join(config.SDKDir, goversion)); err != nil {
			err = fmt.Errorf("%w: putting sdk in place: %v", errServer, err)
			sdk.fetch.status[goversion] = err
			return goVersion{}, "", err
		} else {
			sdk.fetch.status[goversion] = nil

			sdk.Lock()
			defer sdk.Unlock()

			supported, err := goreleases.ListSupported()
			if err != nil {
				logger(ctx).Error("listing supported releases after installing sdk", "err", err)
			} else {
				sdkUpdateList(ctx, supported)
			}
			sdk.installed[goversion] = struct{}{}
			sdk.lastUse[goversion] = time.Now()
			sdkUpdateInstalledList()
		}
		return gv, gobin, err
	}

	// Release not found. It may be a future release. Don't mark it as
	// tried-and-failed.
	return goVersion{}, "", fmt.Errorf("%w: no such version", errBadGoversion)
}

func goexe() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func checkSDK(ctx context.Context, gobin, goversion string) error {
	cmdDir, err := newCommandDir(ctx, "checksdk")
	if err != nil {
		return err
	}
	defer removeCommandDir(ctx, cmdDir)

	cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	const goproxy = false
	const cgo = false
	cmd := makeCommand(cmdCtx, cmdDir, cmdDir, goversion, goproxy, cgo, nil, gobin, "version")
	if output, err := cmd.CombinedOutput(); err != nil {
		logger(ctx).Error("running go version to test toolchain", "err", err, "output", output)
		return err
	}
	return nil
}

func cleanupSDKs(ctx context.Context) {
	for {
		if !cleanupSDKSingle(ctx) {
			return
		}
		if ctx.Err() != nil {
			return
		}
	}
}

// cleanupSDKSingle attempts to remove a single old sdk. Returns true if a toolchain has been removed.
func cleanupSDKSingle(ctx context.Context) bool {
	sdk.Lock()
	var unlock func()
	unlock = func() {
		sdk.Unlock()
		unlock = func() {}
	}
	defer func() { unlock() }()

	for _, gv := range sdk.installedList {
		if slices.Contains(sdk.supportedList, gv) {
			continue // We don't cleanup supported toolchains.
		}
		if time.Since(sdk.lastUse[gv]) < time.Hour {
			continue // Used recently, keeping it.
		}
		if len(sdk.supportedList) == 0 {
			continue // Should not happen.
		}

		// See if this is a "next" (release candidate) release. We'll keep all rc's this
		// way, should be fine, will be cleaned up once the release candidate period is
		// over.
		if sv, err := parseGoVersion(sdk.supportedList[0]); err != nil {
			continue // Ignore.
		} else if v, err := parseGoVersion(gv); err != nil {
			continue // Ignore.
		} else if v.num() > sv.num() {
			continue // Release candidate, keep.
		}

		logger(ctx).Info("cleaning up old go toolchain", "goversion", gv)

		// We move away the sdk to a name so it won't be found again during startup ("go"
		// prefix). Then we update our sdk state and quickly unlock. Then we remove while
		// unlocked, that may take a while.
		dsttmp := filepath.Join(config.SDKDir, "rmsdk-"+gv)
		if err := os.Rename(filepath.Join(config.SDKDir, gv), dsttmp); err != nil {
			logger(ctx).Error("renaming installed go toolchain to temporary dir before removing", "err", err)
			return false
		}
		delete(sdk.installed, gv)
		delete(sdk.lastUse, gv)
		sdk.installedList = slices.DeleteFunc(sdk.installedList, func(s string) bool { return s == gv })
		unlock()

		if err := os.RemoveAll(dsttmp); err != nil {
			logger(ctx).Error("removing installed go toolchain from temporary dir", "err", err, "dir", dsttmp)
		} else {
			logger(ctx).Info("cleaned up old go toolchain", "goversion", gv)
		}
		return true
	}
	return false
}
