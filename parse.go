package main

import (
	"encoding/base64"
	"fmt"
	"path"
	"strconv"
	"strings"
)

type buildSum struct {
	Sum [20]byte
}

func (s buildSum) String() string {
	return "0" + base64.RawURLEncoding.EncodeToString(s.Sum[:])
}

func parseBuildSum(s string) (buildSum, error) {
	if !strings.HasPrefix(s, "0") {
		return buildSum{}, fmt.Errorf("sum must start with 0")
	}
	buf, err := base64.RawURLEncoding.DecodeString(s[1:])
	if err != nil {
		return buildSum{}, fmt.Errorf("parsing base64 sum: %v", err)
	}
	if len(buf) != 20 {
		return buildSum{}, fmt.Errorf("sum must be 20 bytes, not %d", len(buf))
	}
	return buildSum{[20]byte(buf)}, nil
}

type buildSpec struct {
	Mod       string // E.g. code.gobuilds.org/gobuild. Never starts or ends with slash, and is never empty.
	Version   string
	Dir       string // Always starts with slash. Never ends with slash unless "/".
	Goos      string
	Goarch    string
	Goversion string
	Stripped  bool
}

func (bs buildSpec) result() Result {
	return Result{
		Mod:       bs.Mod,
		Version:   bs.Version,
		Dir:       bs.Dir,
		Goos:      bs.Goos,
		Goarch:    bs.Goarch,
		Goversion: bs.Goversion,
		Stripped:  bs.Stripped,
	}
}

// filename to store the binary as. With .exe for windows.
func (bs buildSpec) filename() string {
	var name string
	if bs.Dir != "/" {
		name = path.Base(bs.Dir)
	} else {
		name = path.Base(bs.Mod)
	}
	if bs.Goos == "windows" {
		name += ".exe"
	}
	return name
}

// Variant of Dir that is either empty or otherwise has no leading but does have a
// trailing slash. Makes it easier to make some clean path by simple concatenation.
// Returns eg "" or "cmd/x/".
func (bs buildSpec) appendDir() string {
	if bs.Dir == "/" {
		return ""
	}
	return bs.Dir[1:] + "/"
}

// Used in transparency log lookups, and used to calculate directory where build results are stored.
// Can be parsed with parseBuildSpec.
func (bs buildSpec) String() string {
	var variant string
	if bs.Stripped {
		variant = "-stripped"
	}
	return fmt.Sprintf("%s@%s/%s%s-%s-%s%s/", bs.Mod, bs.Version, bs.appendDir(), bs.Goos, bs.Goarch, bs.Goversion, variant)
}

type Record struct {
	buildSpec
	Filesize int64
	Sum      buildSum
}

// Parse string of the form: module@version/dir/goos-goarch-goversion[-stripped]/.
// String generates strings that parseBuildSpec parses.
func parseBuildSpec(s string) (buildSpec, error) {
	bs := buildSpec{}

	// First peel off goos-goarch-goversion[-stripped]/ from end.
	if !strings.HasSuffix(s, "/") {
		return bs, fmt.Errorf("missing trailing slash")
	}
	s = s[:len(s)-1]
	t := strings.Split(s, "/")
	last := t[len(t)-1]
	s = s[:len(s)-len(last)]

	t = strings.Split(last, "-")
	if len(t) != 3 && len(t) != 4 {
		return bs, fmt.Errorf("bad goos-goarch-goversion[-stripped] %q", last)
	}
	bs.Goos = t[0]
	bs.Goarch = t[1]
	if _, ok := targets.available[bs.Goos+"/"+bs.Goarch]; !ok {
		return bs, fmt.Errorf("unsupported target %s/%s", bs.Goos, bs.Goarch)
	}
	bs.Goversion = t[2]
	if len(t) == 4 {
		if t[3] != "stripped" {
			return bs, fmt.Errorf("unrecognized variant %s", t[3])
		}
		bs.Stripped = true
	}

	t = strings.SplitN(s, "@", 2)
	if len(t) != 2 {
		return bs, fmt.Errorf("missing @ version")
	}
	bs.Mod = t[0]
	if bs.Mod == "" {
		return bs, fmt.Errorf("empty module")
	}
	if !strings.Contains(bs.Mod, ".") {
		return bs, fmt.Errorf("module must contain dot")
	}
	s = t[1]

	t = strings.SplitN(s, "/", 2)
	if len(t) != 2 {
		return bs, fmt.Errorf("missing slash for package dir")
	}
	bs.Version = t[0]
	if bs.Version == "" {
		return bs, fmt.Errorf("empty version")
	}
	bs.Dir = "/" + t[1]
	if bs.Dir != "/" {
		if !strings.HasSuffix(bs.Dir, "/") {
			return bs, fmt.Errorf("missing slash at end of package dir")
		} else {
			bs.Dir = bs.Dir[:len(bs.Dir)-1]
		}
	}
	if path.Clean(bs.Mod) != bs.Mod {
		return bs, fmt.Errorf("non-canonical module name %q", bs.Mod)
	}
	if path.Clean(bs.Dir) != bs.Dir {
		return bs, fmt.Errorf("non-canonical package dir %q", bs.Dir)
	}

	return bs, nil
}

// Parse module[@version/dir].
func parseGetSpec(s string) (buildSpec, error) {
	bs := buildSpec{}

	t := strings.SplitN(s, "@", 2)
	if len(t) != 2 {
		bs.Mod = s
		if path.Clean(bs.Mod) != bs.Mod {
			return bs, fmt.Errorf("non-canonical module directory")
		}
		bs.Version = "latest"
		bs.Dir = "/"
		return bs, nil
	}
	bs.Mod = t[0]
	if bs.Mod == "" {
		return bs, fmt.Errorf("empty module")
	}
	s = t[1]

	t = strings.SplitN(s, "/", 2)
	bs.Version = t[0]
	if bs.Version == "" {
		return bs, fmt.Errorf("empty version")
	}
	bs.Dir = "/"
	if len(t) == 2 {
		bs.Dir += strings.TrimRight(t[1], "/")
	}
	if path.Clean(bs.Mod) != bs.Mod {
		return bs, fmt.Errorf("non-canonical module name %q", bs.Mod)
	}
	if path.Clean(bs.Dir) != bs.Dir {
		return bs, fmt.Errorf("non-canonical package dir %q", bs.Dir)
	}
	return bs, nil
}

func parseRecord(data []byte) (*Record, error) {
	msg := string(data)
	if !strings.HasSuffix(msg, "\n") {
		return nil, fmt.Errorf("does not end in newline")
	}
	msg = msg[:len(msg)-1]
	t := strings.Split(msg, " ")
	if len(t) != 8 && len(t) != 9 {
		return nil, fmt.Errorf("bad record, got %d records, expected 8 or 9", len(t))
	}
	size, err := strconv.ParseInt(t[6], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("bad filesize %s: %v", t[6], err)
	}
	var stripped bool
	if len(t) == 9 {
		switch t[8] {
		case "":
		case "stripped":
			stripped = true
		default:
			return nil, fmt.Errorf("bad variant %s", t[8])
		}
	}
	sum, err := parseBuildSum(t[7])
	if err != nil {
		return nil, fmt.Errorf("parsing build sum: %v", err)
	}
	br := &Record{buildSpec{t[0], t[1], t[2], t[3], t[4], t[5], stripped}, size, sum}
	return br, nil
}

func (br Record) Pack() ([]byte, error) {
	var variant string
	if br.Stripped {
		variant = "stripped"
	}
	fields := []string{
		br.Mod,
		br.Version,
		br.Dir,
		br.Goos,
		br.Goarch,
		br.Goversion,
		fmt.Sprintf("%d", br.Filesize),
		br.Sum.String(),
		variant,
	}
	for i, f := range fields {
		if f == "" && i != 8 {
			return nil, fmt.Errorf("bad empty field %d", i)
		}
		for _, c := range f {
			if c <= ' ' {
				return nil, fmt.Errorf("bad field %d in record: %q", i, f)
			}
		}
	}
	if br.Filesize == 0 {
		return nil, fmt.Errorf("bad filesize 0")
	}
	return []byte(strings.Join(fields, " ") + "\n"), nil
}
