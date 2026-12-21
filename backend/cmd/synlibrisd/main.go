// Command synlibrisd is the SynLibris server: one binary run by DSM as the
// package user. Subcommands: serve, set-owner, backup, restore, health, version.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/app"
	bkp "github.com/jkijewski/synlibris/backend/internal/backup"
	"github.com/jkijewski/synlibris/backend/internal/httpapi"
	"github.com/jkijewski/synlibris/backend/internal/web"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "serve":
		err = serve(args)
	case "set-owner":
		err = setOwner(args, os.Stdin)
	case "backup":
		err = backup(args)
	case "restore":
		err = restore(args)
	case "health":
		err = health(args)
	case "version", "--version", "-v":
		fmt.Printf("synlibrisd %s (API %s, oldest compatible %s)\n", app.Version, app.APIVersion, app.OldestAPIVersion)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "synlibrisd:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: synlibrisd <command> [flags]
  serve       run the server
  set-owner   create the owner account (password read from standard input)
  backup      write a checked database snapshot to <data>/backups
  restore     list snapshots, or restore one (SynLibris must be stopped)
  health      print the health of a running server
  version     print versions`)
}

type common struct {
	data, vars string
	debug      bool
}

func commonFlags(fs *flag.FlagSet) *common {
	c := &common{}
	fs.StringVar(&c.data, "data", envOr("SYNLIBRIS_DATA", "./data"), "shared folder for the database, covers and backups")
	fs.StringVar(&c.vars, "var", envOr("SYNLIBRIS_VAR", "./var"), "package var folder (key file)")
	fs.BoolVar(&c.debug, "debug", os.Getenv("SYNLIBRIS_DEBUG") == "1", "log every request (paths only)")
	return c
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func (c *common) logger(w io.Writer) *slog.Logger {
	lvl := slog.LevelInfo
	if c.debug {
		lvl = slog.LevelDebug
	}
	l := slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lvl}))
	slog.SetDefault(l) // for best-effort warnings deep in the modules
	return l
}

func (c *common) open(ctx context.Context, log *slog.Logger) (*app.App, error) {
	return app.New(ctx, app.Config{DataDir: c.data, VarDir: c.vars}, log)
}

func serve(args []string) error {
	// a soft heap limit keeps text recognition near the NFR memory target
	// on small NASes (GC works harder instead of growing); GOMEMLIMIT wins
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(160 << 20)
	}
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	c := commonFlags(fs)
	appAddr := fs.String("app", envOr("SYNLIBRIS_APP_LISTEN", "127.0.0.1:8787"), "app API listener (behind the app's HTTPS port)")
	webAddr := fs.String("web", envOr("SYNLIBRIS_WEB_LISTEN", "127.0.0.1:8789"), "web UI and owner API listener (behind DSM)")
	shareAddr := fs.String("share", envOr("SYNLIBRIS_SHARE_LISTEN", "127.0.0.1:8788"), "shared-list listener (behind the share port)")
	fs.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	log := c.logger(os.Stderr)
	// a restore.txt placed in the shared folder restores a snapshot before
	// the database is opened (EXP-090)
	if done, err := bkp.RestoreFromRequest(ctx, c.data, app.Version, time.Now()); err != nil {
		log.Error("restore failed; the database was not changed", "err", err.Error())
	} else if done {
		log.Info("database restored from a snapshot (see restore-result.txt)")
	}
	a, err := c.open(ctx, log)
	if err != nil {
		return err
	}
	defer a.Close()
	if reset, err := a.ResetOwnerFromFile(ctx); err != nil {
		log.Error("owner password reset failed", "err", err.Error())
	} else if reset {
		log.Info("owner password was reset from the reset file")
	}

	srv := &httpapi.Server{App: a, Log: log, WebFS: web.FS()}
	type lst struct{ kind, addr string }
	var servers []*http.Server
	errc := make(chan error, 3)
	for _, l := range []lst{{httpapi.KindApp, *appAddr}, {httpapi.KindWeb, *webAddr}, {httpapi.KindShare, *shareAddr}} {
		ln, err := net.Listen("tcp", l.addr)
		if err != nil {
			return fmt.Errorf("listen %s (%s): %w", l.addr, l.kind, err)
		}
		hs := &http.Server{Handler: srv.Handler(l.kind), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 2 * time.Minute,
			WriteTimeout: 2 * time.Minute, IdleTimeout: 2 * time.Minute, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn)}
		servers = append(servers, hs)
		go func() {
			if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errc <- err
			}
		}()
		log.Info("listening", "listener", l.kind, "addr", ln.Addr().String())
	}
	go a.Jobs.Run(ctx)
	go a.Maintain(ctx)
	log.Info("SynLibris started", "version", app.Version, "api", app.APIVersion)

	select {
	case <-ctx.Done():
	case err = <-errc:
		log.Error("listener failed", "err", err.Error())
	}
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, hs := range servers {
		_ = hs.Shutdown(sctx)
	}
	log.Info("SynLibris stopped")
	return err
}

// setOwner creates the owner (ACC-010). The DSM install wizard pipes the
// password on standard input so it never shows in the process list.
func setOwner(args []string, in io.Reader) error {
	fs := flag.NewFlagSet("set-owner", flag.ExitOnError)
	c := commonFlags(fs)
	name := fs.String("name", "", "owner's display name")
	keep := fs.Bool("keep-existing", false, "do nothing if the library already has an owner (install over a restored shared folder)")
	fs.Parse(args)
	pw, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	pw = strings.TrimRight(pw, "\r\n")
	ctx := context.Background()
	a, err := c.open(ctx, c.logger(os.Stderr))
	if err != nil {
		return err
	}
	defer a.Close()
	if *keep {
		if has, err := a.Identity.HasOwner(ctx); err != nil {
			return err
		} else if has {
			fmt.Println("existing library found: its owner and password are kept")
			return nil
		}
		if pw == "" {
			return errors.New("no existing library was found: enter the owner's name and password")
		}
	}
	return a.Identity.SetOwner(ctx, *name, pw)
}

func backup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	c := commonFlags(fs)
	reason := fs.String("reason", "manual", "word added to the file name, e.g. preupgrade")
	fs.Parse(args)
	ctx := context.Background()
	a, err := c.open(ctx, c.logger(os.Stderr))
	if err != nil {
		return err
	}
	defer a.Close()
	p, err := a.Backup(ctx, *reason)
	if err == nil {
		fmt.Println(p)
	}
	return err
}

// restore lists the snapshots, or restores one while the server is stopped.
func restore(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	c := commonFlags(fs)
	web := fs.String("web", envOr("SYNLIBRIS_WEB_LISTEN", "127.0.0.1:8789"), "web listener address (to check the server is stopped)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: synlibrisd restore [flags] [snapshot file name]\nWithout a name, lists the snapshots in <data>/backups.")
		fs.PrintDefaults()
	}
	fs.Parse(args)
	if fs.NArg() == 0 {
		list, err := (&bkp.Service{DataDir: c.data}).List()
		if err != nil {
			return err
		}
		for _, b := range list {
			check := b.Integrity
			if check == "" {
				check = "not checked"
			}
			fmt.Printf("%-55s %s  %-14s %6d items  %8d KB  %s\n", b.Name, b.CreatedAt.Local().Format("2006-01-02 15:04"), b.Reason, b.Items, b.Size/1024, check)
		}
		return nil
	}
	if conn, err := net.DialTimeout("tcp", *web, time.Second); err == nil {
		conn.Close()
		return errors.New("SynLibris is running: stop it in Package Center first")
	}
	saved, info, err := bkp.Restore(context.Background(), c.data, fs.Arg(0), app.Version, time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("restored %s (%d items, schema %d)\n", fs.Arg(0), info.Items, info.SchemaVersion)
	if saved != "" {
		fmt.Printf("the previous database is saved as backups/%s\n", saved)
	}
	return nil
}

// health asks the running server; exit code 0 means running (start-stop-status).
func health(args []string) error {
	fs := flag.NewFlagSet("health", flag.ExitOnError)
	addr := fs.String("web", envOr("SYNLIBRIS_WEB_LISTEN", "127.0.0.1:8789"), "web listener address")
	fs.Parse(args)
	cl := &http.Client{Timeout: 3 * time.Second}
	resp, err := cl.Get("http://" + *addr + "/api/v1/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var h app.Health
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil {
		return err
	}
	out, _ := json.MarshalIndent(h, "", "  ")
	fmt.Println(string(out))
	if h.Status == "error" {
		return errors.New("server reports an error")
	}
	return nil
}
