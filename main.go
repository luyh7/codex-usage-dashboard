// The shared native and browser entry point. All runtime assets are embedded.
package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/egoist/mygo"
	brand "github.com/luyh7/codex-usage-dashboard/internal/assets"
	"github.com/luyh7/codex-usage-dashboard/internal/engine"
	"github.com/luyh7/codex-usage-dashboard/internal/frontend"

	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed webassets/*
var assets embed.FS
var buildID string

//go:embed assets/icons/32x32.png
var trayIcon []byte

func trayMenu(base, language, dir string) func(*mygo.Window) {
	return func(win *mygo.Window) {
		show, open, quit := "显示面板", "在浏览器中打开", "退出"
		if language == "en" {
			show, open, quit = "Show dashboard", "Open in browser", "Quit"
		}
		menu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: show, Click: func(*mygo.MenuItem, *mygo.Window) { win.Show(); win.Restore(); win.Focus() }},
			{Label: open, Click: func(*mygo.MenuItem, *mygo.Window) { _ = mygo.Shell.OpenExternal(base) }},
			{Label: quit, Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		})
		tray, err := mygo.NewTray(mygo.TrayOptions{ID: "codex-usage-dashboard", Icon: trayIcon, ToolTip: "Codex Usage Dashboard", Menu: menu})
		if err == nil {
			frontend.EnableTrayClose(win, dir)
			win.OnClosed(tray.Destroy)
		}
	}
}

func identity() string {
	if buildID != "" {
		return buildID
	}
	file, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	f, err := os.Open(file)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		log.Fatal(err)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
func static(app *engine.Engine, id string) http.Handler {
	index, err := assets.ReadFile("webassets/index.html")
	if err != nil {
		panic(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" {
			path = "/index.html"
		}
		switch path {
		case "/index.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			data := app.Preview(r.Context(), r.URL.Query())
			page := frontend.Initial(app.Preferences().Language, data)
			io.WriteString(w, page.HTML(string(index)))
			return
		case "/mark.svg", "/wordmark.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
		case "/app.wasm":
			w.Header().Set("Content-Type", "application/wasm")
			w.Header().Set("Content-Encoding", "gzip")
			path += ".gz"
		case "/wasm_exec.js", "/boot.js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, no-cache")
		etag := `"` + id + `"`
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(304)
			return
		}
		switch path {
		case "/mark.svg":
			w.Write(brand.Mark)
			return
		case "/wordmark.svg":
			w.Write(brand.Wordmark)
			return
		}
		f, err := assets.Open("webassets" + path)
		if err != nil {
			http.Error(w, "Build browser assets with go run ./tools/gobuild", 503)
			return
		}
		defer f.Close()
		io.Copy(w, f)
	})
}
func main() {
	info := flag.Bool("build-info", false, "print the build identity")
	host := flag.String("host", "127.0.0.1", "loopback address")
	port := flag.Int("port", 0, "HTTP port (0 chooses an available port)")
	serve := flag.Bool("serve", false, "only serve the browser dashboard")
	launch := flag.Bool("open", false, "open the dashboard in the browser")
	flag.BoolVar(launch, "launch", false, "serve in foreground and open the browser")
	noBrowser := flag.Bool("no-browser", false, "do not open a browser")
	flag.Bool("no-auto-windows", false, "only use configured sources")
	once := flag.Bool("once", false, "print one reading")
	asJSON := flag.Bool("json", false, "emit JSON for --once")
	export := flag.String("export-snapshot", "", "write the local snapshot to a new file")
	redact := flag.Bool("redact", false, "redact the exported snapshot")
	zone := flag.String("timezone", "", "override display timezone")
	var homes []string
	flag.Func("codex-home", "Codex log directory (repeatable)", func(v string) error { homes = append(homes, v); return nil })
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("unexpected argument: ", flag.Arg(0))
	}
	id := identity()
	if *info {
		json.NewEncoder(os.Stdout).Encode(map[string]string{"build_id": id, "ui": "mygo", "implementation": "go", "version": engine.Version})
		return
	}
	if !net.ParseIP(*host).IsLoopback() {
		log.Fatal("use a loopback address")
	}
	price, err := engine.DefaultPrices()
	if err != nil {
		log.Fatal(err)
	}
	app, err := engine.New(engine.ConfigDir(), price, homes, *zone)
	if err != nil {
		log.Fatal(err)
	}
	if *redact && *export == "" {
		log.Fatal("--redact requires --export-snapshot")
	}
	if *once || *export != "" {
		if err = app.Refresh(false); err != nil {
			log.Fatal(err)
		}
		if *export != "" {
			file, e := os.OpenFile(*export, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if e != nil {
				log.Fatal(e)
			}
			err = app.Export(file, strings.HasSuffix(*export, ".gz"), *redact)
			if ce := file.Close(); err == nil {
				err = ce
			}
			if err != nil {
				os.Remove(*export)
				log.Fatal(err)
			}
			fmt.Println(*export)
			return
		}
		if *asJSON {
			if err := app.Once(os.Stdout); err != nil {
				log.Fatal(err)
			}
		} else {
			app.PrintSummary(os.Stdout)
		}
		return
	}
	// Between refreshes the index stays live, but parsing buffers are garbage.
	// Target 50% heap growth between collections unless the user chose GOGC.
	if _, configured := os.LookupEnv("GOGC"); !configured {
		debug.SetGCPercent(50)
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(*host, strconv.Itoa(*port)))
	if err != nil {
		log.Fatal(err)
	}
	addr := listener.Addr().String()
	server := http.Server{Handler: app.Handler(addr, id, static(app, id)), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 45 * time.Second}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go app.Run(ctx)
	go func() {
		if e := server.Serve(listener); e != nil && e != http.ErrServerClosed {
			log.Print(e)
			cancel()
		}
	}()
	base := "http://" + addr
	fmt.Println("Codex Usage Dashboard:", base+"/")
	if *launch && !*noBrowser {
		cmd := exec.Command("xdg-open", base)
		switch runtime.GOOS {
		case "darwin":
			cmd = exec.Command("open", base)
		case "windows":
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", base)
		}
		if err := cmd.Start(); err != nil {
			log.Print(err)
		}
	}
	if *serve || *launch || *noBrowser {
		<-ctx.Done()
	} else {
		if err := frontend.Run(ctx, base, "", app.Root, trayMenu(base, app.Preferences().Language, app.Root)); err != nil {
			log.Print(err)
		}
	}
	server.Close()
}
