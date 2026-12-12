// Build the shared Go UI for browsers first. One standalone Go binary embeds it.
package main

import (
	"compress/gzip"
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func build(target, arch, out, pkg, ld string) {
	cmd := exec.Command("go", "build", "-trimpath", "-tags=mygo_noinspector", "-ldflags=-s -w "+ld, "-o", out, pkg)
	cmd.Env = append(os.Environ(), "GOOS="+target, "GOARCH="+arch, "CGO_ENABLED=0")
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	check(cmd.Run())
}
func main() {
	run := flag.Bool("run", false, "start the built app with flags after --")
	target := flag.String("os", runtime.GOOS, "target OS")
	arch := flag.String("arch", runtime.GOARCH, "target architecture")
	out := flag.String("o", "dist/codex-usage-dashboard", "output path")
	flag.Parse()
	if *target == "windows" && !strings.HasSuffix(*out, ".exe") {
		*out += ".exe"
	}
	check(os.MkdirAll(filepath.Dir(*out), 0755))
	dir, e := os.MkdirTemp("", "cud-")
	check(e)
	defer os.RemoveAll(dir)
	wasm := filepath.Join(dir, "app.wasm")
	build("js", "wasm", wasm, "./cmd/browser", "")
	loader, e := os.ReadFile(filepath.Join(runtime.GOROOT(), "lib", "wasm", "wasm_exec.js"))
	check(e)
	check(os.WriteFile("webassets/wasm_exec.js", loader, 0644))
	f, e := os.Open(wasm)
	check(e)
	defer f.Close()
	dest, e := os.Create("webassets/app.wasm.gz")
	check(e)
	z, e := gzip.NewWriterLevel(dest, 6)
	check(e)
	_, e = io.Copy(z, f)
	check(e)
	check(z.Close())
	check(dest.Close())
	h := sha256.New()
	fmt.Fprint(h, *target, *arch, runtime.Version())
	for _, path := range []string{"main.go", "tools/gobuild", "cmd/browser", "internal", "go.mod", "go.sum", "assets/icons/32x32.png", "webassets"} {
		check(filepath.Walk(path, func(name string, st os.FileInfo, e error) error {
			if e != nil || st.IsDir() || strings.HasSuffix(name, "_test.go") {
				return e
			}
			b, e := os.ReadFile(name)
			if e != nil {
				return e
			}
			h.Write([]byte(filepath.ToSlash(name)))
			h.Write(b)
			return nil
		}))
	}
	id := fmt.Sprintf("%x", h.Sum(nil))
	ld := "-X main.buildID=" + id + " -X github.com/egoist/mygo.production=1"
	if *target == "windows" {
		// Link the same sources twice. Command shells must wait for the CLI,
		// while Explorer and the installer must never allocate a console.
		build(*target, *arch, strings.TrimSuffix(*out, ".exe")+"-cli.exe", ".", ld)
		ld += " -H=windowsgui"
	}
	build(*target, *arch, *out, ".", ld)
	fmt.Println(*out, id)
	if *run {
		path, e := filepath.Abs(*out)
		check(e)
		cmd := exec.Command(path, flag.Args()...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		check(cmd.Run())
	}
}
