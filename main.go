package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/netip"
	"os"
	"os/user"
	"runtime"
	"strings"
	"time"

	_ "embed"

	"golang.org/x/mod/sumdb/note"

	"xmjl.nl/sconf"

	"code.gobuilds.org/gobuild/internal/goproxy"
	"code.gobuilds.org/gobuild/internal/httpsproxy"
)

//go:embed gobuild.service
var gobuildService []byte

func usage() {
	log.Println("usage: gobuild config")
	log.Println("       gobuild testconfig gobuild.conf")
	log.Println("       gobuild setup hostname [module ...]")
	log.Println("       gobuild serve [flags] [gobuild.conf]")
	log.Println("       gobuild genkey name")
	log.Println("       gobuild get [flags] module[@version/package]")
	log.Println("       gobuild sum < file")
	log.Println("       gobuild httpsproxy [flags]")
	log.Println("       gobuild goproxy [flags] cachedir")
	flag.PrintDefaults()
	os.Exit(2)
}

func main() {
	log.SetFlags(0)
	flag.Usage = usage
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		usage()
	}
	cmd, args := args[0], args[1:]
	switch cmd {
	default:
		usage()

	case "config":
		if len(args) != 0 {
			usage()
		}
		if err := sconf.Describe(os.Stdout, &config); err != nil {
			log.Fatalf("describing config: %v", err)
		}
	case "testconfig":
		if len(args) != 1 {
			usage()
		}
		if err := parseConfig(args[0], &config); err != nil {
			log.Fatalf("parsing config file: %v", err)
		}
		log.Printf("config OK")
	case "setup":
		if len(args) < 1 {
			usage()
		}

		if runtime.GOOS == "linux" {
			u, err := user.Current()
			if err != nil {
				log.Fatalf("looking up current user: %v", err)
			}
			if u.Uid == "0" {
				log.Fatalf("call this with a non-root user, e.g. gobuild")
			}
			if u.HomeDir == "" {
				log.Fatalf("cannot find user homedir")
			}
			g, err := user.LookupGroupId(u.Gid)
			if err != nil {
				log.Fatalf("looking up group of current user: %v", err)
			}

			svc := gobuildService
			svc = bytes.ReplaceAll(svc, []byte("/home/gobuild"), []byte(u.HomeDir))
			svc = bytes.ReplaceAll(svc, []byte("User=gobuild"), []byte("User="+u.Username))
			svc = bytes.ReplaceAll(svc, []byte("Group=gobuild"), []byte("Group="+g.Name))
			if err := os.WriteFile("gobuild.service", svc, 0o644); err != nil {
				log.Fatalf("writing gobuild.service: %v", err)
			}
			log.Printf("wrote gobuild.service")
		}

		hostname := args[0]

		skey, vkey, err := note.GenerateKey(rand.Reader, args[0])
		if err != nil {
			log.Fatalf("generating key: %v", err)
		}
		skeyPath := fmt.Sprintf("%s.skey", hostname)
		if err := os.WriteFile(skeyPath, []byte(skey), 0o600); err != nil {
			log.Fatalf("writing skey file: %v", err)
		}
		log.Printf("wrote %s", skeyPath)

		if err := os.WriteFile("notes.txt", []byte{}, 0o644); err != nil {
			log.Fatalf("writing notes.txt: %v", err)
		}
		log.Printf("wrote notes.txt")

		cfg := Config{
			"info",
			"https://proxy.golang.org/",
			"data",
			"sdk",
			"home",
			0,
			nil,
			[]string{"/usr/bin/nice"},
			false,
			[]Verifier{{Key: "beta.gobuilds.org+3979319f+AReBl47t6/Zl24/pmarcKhJtsfAU2c1F5Wtu4hrOgOQQ"}}, // For now.
			nil,
			nil,
			skeyPath,
			vkey,
			"",
			args[1:],
			"",
			"",
			&SDKVersionsNewBuild{Supported: true, Next: true},
			true,
			"notes.txt",
			nil,
			"",
			0,
			Ratelimit{true},
			0,
			5 * time.Second,
			true,
			0,
			&slog.LevelVar{},
		}
		var buf bytes.Buffer
		if err := sconf.WriteDocs(&buf, cfg); err != nil {
			log.Fatalf("generating gobuild.conf: %v", err)
		}
		if err := os.WriteFile("gobuild.conf", buf.Bytes(), 0o600); err != nil {
			log.Fatalf("writing gobuild.conf: %v", err)
		}
		log.Printf("wrote gobuild.conf")

		for _, s := range []string{"data", "sdk", "home"} {
			if err := os.Mkdir(s, 0o750); err != nil {
				log.Fatalf("mkdir %s: %v", s, err)
			}
			log.Printf("mkdir %s", s)
		}

		log.Printf("run: ./gobuild serve gobuild.conf")
		log.Printf("or: sudo systemctl enable $PWD/gobuild.service && sudo systemctl restart gobuild")

	case "serve":
		serve(args)
	case "genkey":
		if len(args) != 1 {
			usage()
		}

		if skey, vkey, err := note.GenerateKey(rand.Reader, args[0]); err != nil {
			log.Fatalf("generating key: %v", err)
		} else {
			log.Printf("Signer key: %s", skey)
			log.Printf("Verifier key: %s", vkey)
			log.Printf(`Configure the signer key in your server config file, and use the verifier key with the "get" subcommand.`)
		}
	case "get":
		get(args)
	case "sum":
		if len(args) != 0 {
			usage()
		}
		sha := sha256.New()
		if _, err := io.Copy(sha, os.Stdin); err != nil {
			log.Fatalf("read: %v", err)
		} else if _, err := fmt.Println("0" + base64.RawURLEncoding.EncodeToString(sha.Sum(nil)[:20])); err != nil {
			log.Fatalf("write: %v", err)
		}
	case "httpsproxy":
		httpsproxy.HTTPSProxy(args)
	case "goproxy":
		goproxy.Goproxy(args)
	}
}

func parseConfig(p string, c *Config) error {
	if err := sconf.ParseFile(p, c); err != nil {
		return err
	}

	if c.BuildGobin {
		slog.Warn(`"BuildGobin: true" is deprecated since builds are now executed in their own temporary directory`)
	}

	c.loglevel = &slog.LevelVar{}
	if err := c.loglevel.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return fmt.Errorf("parsing loglevel %q: %v", c.LogLevel, err)
	}

	for i, cp := range c.BadClients {
		cp.UserAgent = strings.ToLower(cp.UserAgent)
		cp.HostnameSuffix = strings.ToLower(cp.HostnameSuffix)
		for _, str := range cp.Networks {
			if prefix, err := netip.ParsePrefix(str); err != nil {
				return fmt.Errorf("parsing network prefix %q: %v", str, err)
			} else {
				cp.prefixes = append(cp.prefixes, prefix)
			}
		}
		c.BadClients[i] = cp
	}
	return nil
}
