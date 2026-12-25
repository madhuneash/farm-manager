package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"
)

// Desktop mode is what the Windows installer's shortcut starts: no window and no settings to fill in. The farm's data
// sits in the user's own folder, only this computer is answered, and the web app opens in the browser. Starting it
// again opens the browser on the copy that is running.

// version is set when a release is built (scripts/release.ps1).
var version = "dev"

const runningFile = "running.json"

// running says where the copy that is running answers, and the secret that may stop it.
type running struct {
	Addr string `json:"addr"`
	Key  string `json:"key"`
}

// desktopArg reports whether name ("desktop" or "stop") is among the arguments.
func desktopArg(name string) bool {
	return slices.Contains(os.Args[1:], "-"+name) || slices.Contains(os.Args[1:], "--"+name)
}

// desktopHome is the folder with the farm's data: %LOCALAPPDATA%\Farm Manager on Windows. FARM_HOME moves it.
func desktopHome() (string, error) {
	if dir := os.Getenv("FARM_HOME"); dir != "" {
		return dir, nil
	}
	if dir := os.Getenv("LOCALAPPDATA"); runtime.GOOS == "windows" && dir != "" {
		return filepath.Join(dir, "Farm Manager"), nil
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "farm-manager"), err
}

// enterDesktop moves to the data folder and sends the log to a file there. done is true when there is nothing more to do.
func enterDesktop() (done bool, err error) {
	dir, err := desktopHome()
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) && desktopArg("stop") {
		return true, nil // never started, so nothing to stop
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	if err := os.Chdir(dir); err != nil {
		return false, err
	}
	if r, ok := findRunning(); ok {
		if desktopArg("stop") {
			if err := r.call(http.MethodPost, "stop"); err != nil {
				return true, err
			}
			// An installer replaces the program next, so wait until it has closed.
			for i := 0; i < 60 && r.call(http.MethodGet, "ping") == nil; i++ {
				time.Sleep(200 * time.Millisecond)
			}
			time.Sleep(time.Second)
			return true, nil
		}
		openBrowser("http://" + r.Addr)
		return true, nil
	}
	if desktopArg("stop") {
		return true, nil
	}
	if st, err := os.Stat("server.log"); err == nil && st.Size() > 5<<20 {
		_ = os.Rename("server.log", "server-old.log")
	}
	log, err := os.OpenFile("server.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err
	}
	os.Stdout, os.Stderr = log, log
	return false, nil
}

// findRunning returns the copy that is running with this data folder, if there is one.
func findRunning() (running, bool) {
	var r running
	b, err := os.ReadFile(runningFile)
	if err != nil || json.Unmarshal(b, &r) != nil || r.Key == "" {
		return r, false
	}
	if host, _, err := net.SplitHostPort(r.Addr); err != nil || host != "127.0.0.1" {
		return r, false
	}
	return r, r.call(http.MethodGet, "ping") == nil
}

func (r running) call(method, what string) error {
	req, err := http.NewRequest(method, "http://"+r.Addr+"/desktop/"+what, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Desktop-Key", r.Key)
	res, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("another program answers at %s", r.Addr)
	}
	return nil
}

// freeAddr is the first port from 8080 that nothing else uses, on this computer only.
func freeAddr() (string, error) {
	for port := 8080; port < 8100; port++ {
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		l, err := net.Listen("tcp", addr)
		if err == nil {
			l.Close()
			return addr, nil
		}
	}
	return "", errors.New("no free port from 8080 to 8099")
}

// desktopHandler adds the two answers the shortcuts need, each only for whoever can read the data folder.
func desktopHandler(next http.Handler, addr string, stop func()) (http.Handler, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	r := running{Addr: addr, Key: hex.EncodeToString(raw)}
	b, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(runningFile, b, 0o600); err != nil {
		return nil, err
	}
	allowed := func(req *http.Request) bool {
		return subtle.ConstantTimeCompare([]byte(req.Header.Get("X-Desktop-Key")), []byte(r.Key)) == 1
	}
	mux := http.NewServeMux()
	mux.Handle("/", next)
	mux.HandleFunc("GET /desktop/ping", func(w http.ResponseWriter, req *http.Request) {
		if !allowed(req) {
			http.NotFound(w, req)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /desktop/stop", func(w http.ResponseWriter, req *http.Request) {
		if !allowed(req) {
			http.NotFound(w, req)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		stop()
	})
	return mux, nil
}

func openBrowser(url string) {
	if os.Getenv("FARM_NO_BROWSER") != "" {
		return
	}
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}

// besideProgram finds a file shipped with the program: in the working folder, else next to the program itself.
func besideProgram(parts ...string) string {
	rel := filepath.Join(parts...)
	if _, err := os.Stat(rel); err == nil {
		return rel
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), rel)
	}
	return rel
}
