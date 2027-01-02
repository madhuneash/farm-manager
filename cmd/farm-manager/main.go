// Command farm-manager runs the Farm Manager web app: one binary serving the API and the web app.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/api"
	"github.com/madhuneash/farm-manager/internal/assistant"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/farmsync"
	"github.com/madhuneash/farm-manager/internal/pictures"
	"github.com/madhuneash/farm-manager/internal/places"
	"github.com/madhuneash/farm-manager/internal/plantnet"
	"github.com/madhuneash/farm-manager/internal/recognise"
	"github.com/madhuneash/farm-manager/internal/shop"
	"github.com/madhuneash/farm-manager/internal/weather"
	"github.com/madhuneash/farm-manager/web"
)

func main() {
	// The installed app's shortcuts: open it, or stop it (desktop.go).
	desktop := desktopArg("desktop")
	if desktop || desktopArg("stop") {
		if done, err := enterDesktop(); err != nil {
			tellUser("Farm Manager could not start: " + err.Error())
			os.Exit(1)
		} else if done {
			return
		}
	}
	// Keys and settings may live in .env (git ignores it); real environment variables win over it.
	envFile := envOr("FARM_ENV_FILE", ".env")
	loaded, envErr := loadDotEnv(envFile)
	if desktop && os.Getenv("FARM_ADDR") == "" {
		free, err := freeAddr()
		if err != nil {
			tellUser("Farm Manager could not start: " + err.Error())
			os.Exit(1)
		}
		os.Setenv("FARM_ADDR", free)
	}
	addr := flag.String("addr", envOr("FARM_ADDR", "127.0.0.1:8080"), "address to listen on; only this computer unless you change it")
	dbPath := flag.String("db", envOr("FARM_DB", "farm.db"), "SQLite database file")
	secure := flag.Bool("secure-cookies", os.Getenv("FARM_SECURE_COOKIES") == "1", "mark cookies Secure (use behind HTTPS)")
	devWeb := flag.String("dev-web", "", "serve the web app from this folder instead of the built-in copy (for development)")
	agentURL := flag.String("agent-url", os.Getenv("FARM_AGENT_URL"), "agent program speaking the farm protocol, e.g. http://127.0.0.1:8090 (see docs/AGENT.md)")
	modelURL := flag.String("local-model", os.Getenv("FARM_LOCAL_MODEL_URL"), "your own model's OpenAI-compatible API, e.g. http://127.0.0.1:8642/v1 (see docs/AGENT.md)")
	watchAt := flag.String("nightly-check", envOr("FARM_NIGHTLY_CHECK", "02:00"),
		"when the agent checks each night for disease outbreaks, free camps and schemes near each farm, in this computer's time (off = only when asked)")
	noWeather := flag.Bool("no-weather", os.Getenv("FARM_WEATHER") == "off", "turn off local weather lookups (Open-Meteo)")
	assistantListen := flag.String("assistant-listen", envOr("FARM_ASSISTANT_LISTEN", defaultListen()),
		"where the personal-assistant tools listen when assistant-token.txt exists: wsl, local or off (see docs/ASSISTANT.md)")
	link := flag.String("link", envOr("FARM_LINK", fmt.Sprintf(":%d", farmsync.DefaultPort)),
		"where paired phones reach this computer to sync (TLS, home network and Tailscale only), or off")
	phoneMode := flag.Bool("phone", false, "run inside the phone app: one account, sync with a paired laptop, no phone link or assistant tools")
	localTokenFile := flag.String("local-token-file", "", "phone mode: file holding the token the app sends to its own engine")
	deviceName := flag.String("device-name", "Phone", "phone mode: the name the laptop shows for this phone")
	demoMode := flag.Bool("demo", os.Getenv("FARM_DEMO") == "1", "run a public showcase: every visitor gets a throwaway copy of a made-up farm (see docs/DEMO.md)")
	flag.Bool("desktop", false, "run as an installed app: data in the user's own folder, this computer only, opens the browser")
	readArchive := flag.String("read-shop-archive", "", "print an archive file of old shop orders and emails as readable text, and stop")
	flag.Bool("stop", false, "stop the copy that -desktop started")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Parse()
	if *showVersion {
		fmt.Println("Farm Manager", version)
		return
	}

	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if envErr != nil {
		log.Error("read the .env file", "file", envFile, "err", envErr)
	} else if loaded > 0 {
		log.Info("settings read from .env", "file", envFile, "count", loaded)
	}
	if useDNSServers(os.Getenv("FARM_DNS")) {
		log.Info("no /etc/resolv.conf: using the DNS servers the app passed", "servers", dnsServers(os.Getenv("FARM_DNS")))
	}
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	_ = mime.AddExtensionType(".js", "text/javascript; charset=utf-8") // Windows registry can map .js wrongly
	if *demoMode {
		if err := runDemo(log); err != nil {
			log.Error("demo", "err", err)
			os.Exit(1)
		}
		return
	}
	conn, err := db.Open(*dbPath)
	if err != nil {
		log.Error("open database", "err", err)
		if desktop {
			tellUser("Farm Manager could not open its data: " + err.Error())
		}
		os.Exit(1)
	}
	defer conn.Close()

	if *readArchive != "" {
		s := shop.New(farm.New(conn))
		err := s.OpenVault(context.Background(), filepath.Join(filepath.Dir(*dbPath), "shop-key.json"), readSecret("FARM_SHOP_KEY"))
		if err == nil {
			err = s.PrintArchive(context.Background(), *readArchive, os.Stdout)
		}
		if err != nil {
			log.Error("read the archive", "err", err)
			os.Exit(1)
		}
		return
	}

	static := web.Files()
	if *devWeb != "" {
		static = os.DirFS(*devWeb)
	}
	farms := farm.New(conn)
	if err := farms.LoadZones(context.Background()); err != nil {
		log.Warn("farm time zones", "err", err)
	}
	if !*noWeather {
		farms.Weather = weather.New()
	}
	var advisorAgent *agent.Client
	if provider, key, model := cloudChoice(); key != "" {
		// The farmer's own key for Claude, OpenAI or Gemini, billed to their account there.
		if *modelURL != "" || *agentURL != "" {
			log.Error("set one of a cloud AI key, a local model or an agent URL")
			os.Exit(1)
		}
		limit, _ := strconv.Atoi(envOr("FARM_AI_MONTHLY_LIMIT", os.Getenv("FARM_CLAUDE_MONTHLY_LIMIT")))
		advisorAgent, err = agent.NewCloud(agent.CloudConfig{Provider: provider, Key: key, Model: model, Timeout: envDuration("FARM_AI_TIMEOUT", envDuration("FARM_CLAUDE_TIMEOUT", 20*time.Minute)),
			UsageFile: usageFile(filepath.Dir(*dbPath)), Limit: limit})
	} else if *modelURL != "" {
		if *agentURL != "" {
			log.Error("set either a local model or an agent URL, not both")
			os.Exit(1)
		}
		advisorAgent, err = agent.NewChat(*modelURL, readSecret("FARM_LOCAL_MODEL_KEY"), os.Getenv("FARM_LOCAL_MODEL"), envDuration("FARM_LOCAL_MODEL_TIMEOUT", 45*time.Minute))
		if err == nil {
			err = advisorAgent.Search(os.Getenv("FARM_SEARCH_URL"))
		}
	} else {
		advisorAgent, err = agent.New(*agentURL, os.Getenv("FARM_AGENT_TOKEN"))
	}
	if err != nil {
		log.Error("agent", "err", err)
		os.Exit(1)
	}
	if advisorAgent != nil {
		log.Info("local advice agent enabled", "url", advisorAgent.URL, "local_model", advisorAgent.Local())
		// Work left half-done by a restart can't finish now. Only the device that runs the AI cleans up:
		// a phone without one hands the work to the laptop, and must not mark the laptop's work as failed.
		if err := farms.FailStaleAdvice(context.Background()); err != nil {
			log.Error("clean up advice", "err", err)
		}
		if err := farms.MergeFindings(context.Background()); err != nil {
			log.Warn("tidy findings", "err", err)
		}
		if err := farms.FailStaleWatch(context.Background()); err != nil {
			log.Error("clean up disease checks", "err", err)
		}
		if err := farms.FailStalePlantIDs(context.Background()); err != nil {
			log.Error("clean up plant identifications", "err", err)
		}
		if err := farms.FailStaleHelp(context.Background()); err != nil {
			log.Error("clean up questions", "err", err)
		}
		if err := farms.FailStaleMarketRuns(context.Background()); err != nil {
			log.Error("price checks", "err", err)
		}
		if err := farms.FailStaleFeedRuns(context.Background()); err != nil {
			log.Error("clean up feed price checks", "err", err)
		}
	}
	var plantNet *plantnet.Client
	if key := readSecret("FARM_PLANTNET_KEY"); key != "" {
		// A free Pl@ntNet key: photos are named by a plant-recognition service, not by the chat model.
		plantNet = plantnet.New(key, os.Getenv("FARM_PLANTNET_URL"))
		log.Info("Pl@ntNet plant identification enabled")
	}
	var recogniser *recognise.Client
	if python := os.Getenv("FARM_RECOGNISER_PYTHON"); python != "" {
		// Small models trained on photos of sick and healthy animals and crops (recogniser/README.md).
		if recogniser, err = recognise.New(python, besideProgram("recogniser", "recognise.py"), filepath.Join(filepath.Dir(*dbPath), "recogniser", "dinov2-base")); err != nil {
			log.Warn("photo recogniser off", "err", err)
		} else {
			log.Info("photo recogniser enabled")
		}
	}
	var cutter *recognise.Cutter
	if python := os.Getenv("FARM_RECOGNISER_PYTHON"); python != "" {
		if cutter, err = recognise.NewCutter(python, besideProgram("recogniser", "cutout.py"), filepath.Join(filepath.Dir(*dbPath), "recogniser", "cutout", "model.onnx")); err != nil {
			log.Info("products aren't cut out on this computer", "why", err)
		}
	}
	var mapsShops *places.Client
	if key := readSecret("FARM_GOOGLE_MAPS_KEY"); key != "" {
		// A Google Maps key: feed shops near the farm with their ratings, for the page and the price check.
		mapsShops = places.New(key, os.Getenv("FARM_GOOGLE_MAPS_URL"))
		log.Info("Google Maps feed shops enabled")
	}
	syncStore, err := farmsync.Open(context.Background(), conn)
	if err != nil {
		log.Error("sync", "err", err)
		os.Exit(1)
	}
	srv := &api.Server{
		Accounts:      account.New(conn),
		Farms:         farms,
		Agent:         advisorAgent,
		PlantNet:      plantNet,
		Places:        mapsShops,
		Recogniser:    recogniser,
		WatchAt:       nightlyAt(*watchAt),
		Static:        static,
		SecureCookies: *secure,
		Log:           log,
	}
	ctx, stopTools := context.WithCancel(context.Background())
	if farms.Weather != nil {
		// Keep every farm's forecast fresh, so watering plans and reminders follow the weather without anyone opening a page.
		go farms.KeepWeatherFresh(ctx, time.Hour, log)
	}
	defer stopTools()
	if *phoneMode && os.Getenv("FARM_NIGHTLY_CHECK") == "" {
		// On the phone the overnight check runs only when the app asks for it (with the farmer's own AI key).
		srv.WatchAt = ""
	}
	if advisorAgent != nil && srv.WatchAt != "" {
		// Each night: outbreaks near each farm, then free camps and government schemes; two agent requests per farm.
		go srv.KeepNightlyCheck(ctx)
		log.Info("nightly check on", "at", srv.WatchAt)
	}
	if *phoneMode {
		token, err := os.ReadFile(*localTokenFile)
		if err != nil || len(strings.TrimSpace(string(token))) < 32 {
			log.Error("phone mode needs -local-token-file with a token of 32 characters or more")
			os.Exit(1)
		}
		srv.LocalToken = strings.TrimSpace(string(token))
		srv.LinkClient = &farmsync.Client{Store: syncStore, Name: *deviceName, Weather: farms.Weather}
		srv.SingleUser = true
		*link, *assistantListen = "off", "off"
	}
	// Flocks and fish batches move on to their next growth stage by age (the laptop does it for a paired phone).
	go srv.KeepGrowth(ctx)
	if *link != "off" {
		if err := startLink(ctx, srv, syncStore, *dbPath, *link, log); err != nil {
			log.Error("phone link", "err", err)
			os.Exit(1)
		}
	}
	if shopAddr := envOr("FARM_SHOP_ADDR", "127.0.0.1:8090"); shopAddr != "off" && !*phoneMode {
		if err := startShop(ctx, srv, *dbPath, shopAddr, log); err != nil {
			log.Error("website shop", "err", err)
			os.Exit(1)
		}
	}
	// "Ask your farm" is answered by the cloud model, or by the bare local model the shop's assistant uses.
	if srv.Talker = srv.Agent.Bare("", 0); srv.Talker == nil {
		if srv.Talker, err = agent.NewBare(os.Getenv("FARM_SHOP_CHAT_URL"), readSecret("FARM_SHOP_CHAT_KEY"), os.Getenv("FARM_SHOP_CHAT_MODEL"), 2*time.Minute); err != nil {
			log.Error("farm questions", "err", err)
			os.Exit(1)
		}
	}
	stop := make(chan os.Signal, 1)
	srv.Pictures = pictures.NewFinder()
	if cutter != nil {
		srv.Cutter = cutter
	}
	if key := readSecret("FARM_PICTURE_KEY"); key != "" {
		// Beside the farm's own AI, and only for cutting products out when the farmer presses the paid button.
		limit, err := strconv.Atoi(envOr("FARM_PICTURE_MONTHLY_LIMIT", "50"))
		if err != nil {
			log.Error("FARM_PICTURE_MONTHLY_LIMIT must be a number")
			os.Exit(1)
		}
		if srv.Artist, err = agent.NewCloud(agent.CloudConfig{Provider: envOr("FARM_PICTURE_PROVIDER", "gemini"), Key: key, Timeout: 3 * time.Minute, UsageFile: filepath.Join(filepath.Dir(*dbPath), "picture-usage.json"), Limit: limit}); err != nil {
			log.Error("the cloud AI for pictures", "err", err)
			os.Exit(1)
		}
		if !srv.Artist.CanCutOut() {
			log.Error("FARM_PICTURE_PROVIDER must be openai or gemini: this one can't edit pictures")
			os.Exit(1)
		}
		log.Info("cutting products out with a cloud AI enabled", "service", srv.Artist.Cloud())
	}
	handler := srv.Handler()
	if !*phoneMode { // the phone gets what the laptop found by sync
		go srv.KeepProductsChecked(ctx)
		if srv.Shop != nil {
			go srv.KeepMarkets(ctx)
			if at := envOr("FARM_PHOTO_ADDR", "127.0.0.1:8092"); at != "off" {
				if err := startPhotoDoor(ctx, srv, at, log); err != nil {
					log.Error("photos for online markets", "err", err)
				}
			}
		}
		go srv.KeepCropsLookedUp(ctx) // after Handler, which makes the queue for agent calls
	}
	if desktop {
		if handler, err = desktopHandler(handler, *addr, func() { stop <- os.Interrupt }); err != nil {
			log.Error("desktop mode", "err", err)
			os.Exit(1)
		}
	}
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	if *assistantListen != "off" {
		if err := startAssistant(ctx, srv, *dbPath, *assistantListen, log); err != nil {
			log.Error("assistant tools", "err", err)
			os.Exit(1)
		}
	}

	go func() {
		log.Info("Farm Manager running", "addr", *addr, "db", *dbPath)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server stopped", "err", err)
			os.Exit(1)
		}
	}()

	if desktop {
		time.AfterFunc(300*time.Millisecond, func() { openBrowser("http://" + *addr) })
	}
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	if desktop {
		_ = os.Remove(runningFile)
	}
}

// cloudChoice is the farmer's service, key and model. The names from when Claude was the only one still work.
func cloudChoice() (provider, key, model string) {
	if key = readSecret("FARM_AI_KEY"); key != "" {
		return envOr("FARM_AI_PROVIDER", "claude"), key, os.Getenv("FARM_AI_MODEL")
	}
	return "claude", readSecret("FARM_CLAUDE_KEY"), os.Getenv("FARM_CLAUDE_MODEL")
}

// usageFile counts the month's paid requests. It had another name when Claude was the only service.
func usageFile(dir string) string {
	file, old := filepath.Join(dir, "ai-usage.json"), filepath.Join(dir, "claude-usage.json")
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		_ = os.Rename(old, file)
	}
	return file
}

// startAssistant serves the read-only assistant tools when a token file sits next to the database
// (or FARM_ASSISTANT_TOKEN_FILE names one). No file, no tools.
func startAssistant(ctx context.Context, srv *api.Server, dbPath, listen string, log *slog.Logger) error {
	dir := filepath.Dir(dbPath)
	file := envOr("FARM_ASSISTANT_TOKEN_FILE", filepath.Join(dir, "assistant-token.txt"))
	token, err := assistant.ReadToken(file)
	if err != nil {
		return err
	}
	if token == "" {
		return nil
	}
	port := assistant.DefaultPort
	if p := os.Getenv("FARM_ASSISTANT_PORT"); p != "" {
		if port, err = strconv.Atoi(p); err != nil || port < 1024 || port > 65535 {
			return fmt.Errorf("FARM_ASSISTANT_PORT must be a port from 1024 to 65535")
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "audit"), 0o700); err != nil {
		return err
	}
	audit, err := os.OpenFile(filepath.Join(dir, "audit", "assistant-audit.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	tools := &assistant.Server{Accounts: srv.Accounts, Farms: srv.Farms, Shop: srv.Shop, Token: token, User: os.Getenv("FARM_ASSISTANT_USER"), Audit: audit}
	return tools.Start(ctx, listen, port, log)
}

// startLink lets paired phones sync with this computer. The certificate sits next to the database:
// phones pin it, so keep it with the database when moving to another computer.
func startLink(ctx context.Context, srv *api.Server, st *farmsync.Store, dbPath, addr string, log *slog.Logger) error {
	cert, err := farmsync.LoadOrCreateCert(filepath.Dir(dbPath))
	if err != nil {
		return err
	}
	hub := &farmsync.Hub{Store: st, Cert: cert, Log: log, Ask: srv.LinkAsk, Weather: srv.Farms.Weather}
	srv.Hub = hub
	srv.HubPort = farmsync.DefaultPort
	if _, p, err := net.SplitHostPort(addr); err == nil {
		if n, err := strconv.Atoi(p); err == nil {
			srv.HubPort = n
		}
	}
	go func() {
		log.Info("phone link listening", "addr", addr, "fingerprint", hub.Fingerprint())
		if err := hub.Serve(ctx, addr); err != nil {
			log.Error("phone link stopped: phones can't sync until Farm Manager restarts", "err", err)
		}
	}()
	return nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// defaultListen is where the assistant tools listen unless told: WSL's private network on Windows, else 127.0.0.1.
func defaultListen() string {
	if runtime.GOOS == "windows" {
		return "wsl"
	}
	return "local"
}

// envDuration reads a duration such as 24h from the environment; "off" or "0" means zero.
func envDuration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	switch v {
	case "":
		return def
	case "off", "0":
		return 0
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

// readSecret reads NAME, or the file named by NAME_FILE, so a key needn't sit in the environment.
func readSecret(name string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	if path := os.Getenv(name + "_FILE"); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

// nightlyAt checks the nightly check time; "off", "0" or "" turn the check off.
func nightlyAt(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v == "off" || v == "0" {
		return ""
	}
	if _, err := time.Parse("15:04", v); err != nil {
		fmt.Fprintln(os.Stderr, "FARM_NIGHTLY_CHECK must look like 02:00 or be off")
		os.Exit(2)
	}
	return v
}
