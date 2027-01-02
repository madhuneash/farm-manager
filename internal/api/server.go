// Package api is the HTTP JSON API and static file server.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/croplookup"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/farmsync"
	"github.com/madhuneash/farm-manager/internal/pictures"
	"github.com/madhuneash/farm-manager/internal/places"
	"github.com/madhuneash/farm-manager/internal/plantnet"
	"github.com/madhuneash/farm-manager/internal/recognise"
	"github.com/madhuneash/farm-manager/internal/shop"
)

const sessionCookie = "fm_session"

// Server wires the account and farm layers to HTTP.
type Server struct {
	Accounts *account.Service
	Farms    *farm.Store
	Static   fs.FS
	// SecureCookies marks cookies Secure (set when served over HTTPS).
	SecureCookies bool
	Log           *slog.Logger
	// Agent is the optional local advice agent (nil when none is configured).
	Agent *agent.Client
	// Talker holds conversations about the farm: a cloud model, or a bare one of the farmer's own (nil when there is neither).
	Talker *agent.Bare
	// PlantNet names plants from photos when the farmer has a Pl@ntNet key (nil otherwise).
	PlantNet *plantnet.Client
	// Recogniser names diseases from photos on this computer when it is set up (nil otherwise).
	Recogniser *recognise.Client
	// Cutter cuts products out of their photos on this computer when it is set up (nil otherwise).
	Cutter interface {
		Outline(ctx context.Context, photo []byte) ([]byte, error)
	}
	// Artist is a cloud AI with a key used for nothing but cutting products out, beside whatever Agent is (nil: none).
	// A key the farmer saved in the app goes before it.
	Artist    *agent.Client
	cloudBase string // for tests: where that saved key is used
	cutting   sync.Mutex
	lastCut   struct {
		key     string
		outline []byte
	}
	// CropLookup finds crops by name on the web (nil: the public services).
	CropLookup *croplookup.Client
	// Pictures finds openly licensed product photos (nil: off, as in the public demo).
	Pictures *pictures.Finder
	marketAt marketAt // for tests: where Amazon and Instagram are
	doorWord string   // what the photo door answers with, so that an address can be tried
	doorPort string
	found    openPictures
	// Places finds feed shops near the farm on Google Maps when the farmer has a key (nil otherwise).
	Places *places.Client
	// WatchAt is when the nightly check runs ("02:00", the computer's time); "" = only on request.
	WatchAt string
	// Hub answers paired phones (the laptop); HubPort is where it listens.
	Hub     *farmsync.Hub
	HubPort int
	// On a phone: the token only the app knows, and the link to the laptop.
	LocalToken string
	LinkClient *farmsync.Client

	idSyncMu sync.Mutex
	idSyncAt time.Time
	// SingleUser refuses a second sign-up (a phone holds one person's farm).
	SingleUser bool

	// Shop is the farm's website shop (nil on a phone). ShopRunning says its website is being served, ShopLocal that
	// only this computer can open it, where test payments are allowed.
	Shop        *shop.Service
	ShopRunning bool
	ShopLocal   bool
	shopMux     *http.ServeMux // the shop's routes, for a paired phone

	limiter     *rateLimiter
	adviceSlots chan struct{}
	newPhoto    chan struct{} // wakes the photo checker
	helpTurn    chan struct{} // questions with photos are answered one at a time: a local model works on one
	shops       shopCache
}

// Handler returns the full HTTP handler.
func (s *Server) Handler() http.Handler {
	if s.Log == nil {
		s.Log = slog.Default()
	}
	s.limiter = newRateLimiter(10, time.Minute)
	s.newPhoto = make(chan struct{}, 1)
	s.adviceSlots = make(chan struct{}, 2) // at most 2 agent calls at once
	s.helpTurn = make(chan struct{}, 1)
	mux := http.NewServeMux()

	// Public
	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/meta", s.meta)
	mux.HandleFunc("GET /api/session", s.session)
	mux.HandleFunc("GET /api/houseplant-catalog", s.houseplantCatalog)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })

	// Signed in
	mux.Handle("GET /api/me", s.auth(s.me))
	mux.Handle("GET /api/farms", s.auth(s.listFarms))
	mux.Handle("POST /api/farms", s.auth(s.createFarm))
	mux.Handle("POST /api/agent/models", s.auth(s.agentModels))
	mux.Handle("GET /api/geocode", s.auth(s.geocode))
	mux.Handle("GET /api/geocode/suggest", s.auth(s.geocodeSuggest))
	mux.Handle("GET /api/geocode/place", s.auth(s.geocodePlace))

	// Inside a farm. The minimum role is checked per route.
	f := func(pattern string, role string, h farmHandler) { mux.Handle(pattern, s.auth(s.inFarm(role, h))) }
	f("GET /api/farms/{farm}", "worker", s.getFarm)
	s.shopMux = http.NewServeMux()
	s.shopRoutes(func(pattern, role string, h farmHandler) {
		f(pattern, role, h)
		s.shopMux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			id, _ := r.Context().Value(linkUserKey{}).(string)
			u, err := s.Accounts.GetUser(r.Context(), id)
			if err != nil {
				writeErr(w, http.StatusUnauthorized, "this phone's account isn't on the laptop")
				return
			}
			s.inFarm(role, h)(w, r, u)
		})
	})
	f("PUT /api/farms/{farm}", "owner", s.updateFarm)
	f("GET /api/farms/{farm}/members", "worker", s.listMembers)
	f("POST /api/farms/{farm}/members", "owner", s.addMember)
	f("DELETE /api/farms/{farm}/members/{user}", "owner", s.removeMember)
	f("GET /api/farms/{farm}/species", "worker", s.listSpecies)
	f("PUT /api/farms/{farm}/species/{species}", "manager", s.setSpecies)
	f("GET /api/farms/{farm}/locations", "worker", s.listLocations)
	f("POST /api/farms/{farm}/locations", "manager", s.createLocation)
	f("GET /api/farms/{farm}/locations/{id}", "worker", s.getLocation)
	f("PUT /api/farms/{farm}/locations/{id}", "manager", s.updateLocation)
	f("GET /api/farms/{farm}/housing", "worker", s.housing)
	f("POST /api/farms/{farm}/farm-plans/preview", "worker", s.previewPlan)
	f("POST /api/farms/{farm}/farm-plans/land", "worker", s.drawLand)
	f("POST /api/farms/{farm}/farm-plans/photo", "worker", s.matchPhoto)
	f("POST /api/farms/{farm}/farm-plans", "manager", s.savePlan)
	f("GET /api/farms/{farm}/farm-plans/{id}", "worker", s.getPlan)
	f("DELETE /api/farms/{farm}/farm-plans/{id}", "manager", s.removePlan)
	f("POST /api/farms/{farm}/farm-plans/{id}/build", "manager", s.buildPlan)
	f("GET /api/farms/{farm}/animals", "worker", s.listAnimals)
	f("POST /api/farms/{farm}/animals", "worker", s.createAnimal)
	f("GET /api/farms/{farm}/animals/{id}", "worker", s.getAnimal)
	f("PATCH /api/farms/{farm}/animals/{id}", "worker", s.updateAnimal)
	f("GET /api/farms/{farm}/batches", "worker", s.listBatches)
	f("POST /api/farms/{farm}/batches", "worker", s.createBatch)
	f("GET /api/farms/{farm}/batches/{id}", "worker", s.getBatch)
	f("PATCH /api/farms/{farm}/batches/{id}", "worker", s.updateBatch)
	f("GET /api/farms/{farm}/events", "worker", s.listEvents)
	f("POST /api/farms/{farm}/events", "worker", s.recordEvent)
	f("POST /api/farms/{farm}/events/{id}/void", "manager", s.voidEvent)
	f("PUT /api/farms/{farm}/events/{id}", "manager", s.editEvent)
	f("PUT /api/farms/{farm}/plot-logs/{id}", "manager", s.editLog("plot"))
	f("PUT /api/farms/{farm}/hive-logs/{id}", "manager", s.editLog("hive"))
	f("PUT /api/farms/{farm}/store-logs/{id}", "manager", s.editLog("store"))
	f("PUT /api/farms/{farm}/houseplant-logs/{id}", "manager", s.editLog("houseplant"))
	f("PUT /api/farms/{farm}/stock/{id}", "manager", s.updateStockItem)
	f("PUT /api/farms/{farm}/stock-moves/{id}", "manager", s.editStockMove)
	f("DELETE /api/farms/{farm}/stock-moves/{id}", "manager", s.deleteStockMove)
	f("GET /api/farms/{farm}/lookup", "worker", s.lookup)
	f("GET /api/farms/{farm}/planning", "worker", s.planning)
	f("GET /api/farms/{farm}/breeding", "worker", s.breeding)
	f("GET /api/farms/{farm}/breeding/guide", "worker", s.breedingGuide)
	f("POST /api/farms/{farm}/breeding/plan", "worker", s.planBreeding)
	f("GET /api/farms/{farm}/breeding/check", "worker", s.checkPairing)
	f("GET /api/farms/{farm}/money", "manager", s.listMoney)
	f("GET /api/farms/{farm}/buyers", "manager", s.listBuyers)
	f("POST /api/farms/{farm}/money", "worker", s.addMoney)
	f("POST /api/farms/{farm}/money/{id}/void", "manager", s.voidMoney)
	f("GET /api/farms/{farm}/reports/profit", "manager", s.profit)
	f("GET /api/farms/{farm}/reports/money.csv", "manager", s.moneyCSV)
	f("GET /api/farms/{farm}/picks", "worker", s.listPicks)
	f("GET /api/farms/{farm}/stock-left", "worker", s.stockLeft)
	f("GET /api/farms/{farm}/health-products", "worker", s.listHealthProducts)
	f("POST /api/farms/{farm}/health-products", "manager", s.addHealthProduct)
	f("GET /api/farms/{farm}/stock", "worker", s.listStock)
	f("POST /api/farms/{farm}/stock", "manager", s.addStockItem)
	f("POST /api/farms/{farm}/stock/{id}/moves", "worker", s.moveStock)
	f("GET /api/farms/{farm}/feed/track", "worker", s.feedTrack)
	f("GET /api/farms/{farm}/growth", "worker", s.growth)
	f("GET /api/farms/{farm}/feed/diy", "worker", s.diyFeeds)
	f("GET /api/farms/{farm}/feed/shops", "worker", s.feedShops)
	f("GET /api/farms/{farm}/water", "worker", s.listWater)
	f("POST /api/farms/{farm}/water", "worker", s.addWater)
	f("GET /api/farms/{farm}/reminders", "worker", s.reminders)
	f("GET /api/farms/{farm}/notes", "worker", s.listNotes)
	f("GET /api/farms/{farm}/written-notes", "worker", s.writtenNotes)
	f("POST /api/farms/{farm}/written-notes", "worker", s.addWrittenNote)
	f("PUT /api/farms/{farm}/written-notes/{id}", "worker", s.updateWrittenNote)
	f("DELETE /api/farms/{farm}/written-notes/{id}", "worker", s.removeWrittenNote)
	f("POST /api/farms/{farm}/notes", "worker", s.createNote)
	f("PUT /api/farms/{farm}/notes/{id}", "worker", s.updateNote)
	f("POST /api/farms/{farm}/notes/{id}/done", "worker", s.completeNote)
	f("POST /api/farms/{farm}/notes/{id}/snooze", "worker", s.snoozeNote)
	f("DELETE /api/farms/{farm}/notes/{id}", "worker", s.cancelNote)
	f("GET /api/farms/{farm}/health/plan", "worker", s.vaccinePlan)
	f("POST /api/farms/{farm}/health/vaccines", "manager", s.addVaccine)
	f("PUT /api/farms/{farm}/health/vaccines/{id}", "manager", s.setVaccine)
	f("PUT /api/farms/{farm}/health/vaccines/{id}/details", "manager", s.editVaccine)
	f("DELETE /api/farms/{farm}/health/vaccines/{id}", "manager", s.removeVaccine)
	for path, typ := range map[string]string{"batches": "batch", "animals": "animal"} { // a schedule of its own
		at := "/api/farms/{farm}/" + path + "/{id}/vaccines"
		f("POST "+at, "manager", s.addOwnVaccine(typ))
		f("PUT "+at+"/{vaccine}", "manager", s.setOwnVaccine(typ))
		f("PUT "+at+"/{vaccine}/details", "manager", s.editOwnVaccine(typ))
		f("DELETE "+at+"/{vaccine}", "manager", s.resetOwnVaccine(typ))
	}
	f("POST /api/farms/{farm}/health/vaccinate", "worker", s.vaccinate)
	f("GET /api/farms/{farm}/health/alerts", "worker", s.diseaseAlerts)
	f("POST /api/farms/{farm}/health/alerts/dismiss", "manager", s.dismissAlert)
	f("POST /api/farms/{farm}/health/watch", "manager", s.checkOutbreaks)
	f("GET /api/farms/{farm}/health/benefits", "worker", s.benefits)
	f("POST /api/farms/{farm}/health/benefits/dismiss", "manager", s.dismissBenefit)
	f("GET /api/farms/{farm}/feed", "worker", s.feedOffers)
	f("POST /api/farms/{farm}/feed/check", "manager", s.checkFeed)
	f("POST /api/farms/{farm}/feed/choose", "manager", s.chooseFeed)
	f("POST /api/farms/{farm}/feed/dismiss", "manager", s.dismissFeed)
	f("POST /api/farms/{farm}/feed/to-stock", "manager", s.feedToStock)
	f("GET /api/farms/{farm}/dashboard", "worker", s.dashboard)
	f("GET /api/farms/{farm}/warnings", "worker", s.warnings)
	f("GET /api/farms/{farm}/weekly", "worker", s.weekly)
	f("GET /api/farms/{farm}/deaths", "worker", s.deaths)
	f("GET /api/farms/{farm}/animal-weather", "worker", s.animalWeather)
	f("GET /api/farms/{farm}/earners", "manager", s.earners)
	f("GET /api/farms/{farm}/sell-time", "manager", s.sellTime)
	f("GET /api/farms/{farm}/rotations", "worker", s.rotations)
	f("POST /api/farms/{farm}/plots/{id}/past-crops", "manager", s.addPastCrop)
	f("DELETE /api/farms/{farm}/past-crops/{id}", "manager", s.removePastCrop)
	f("GET /api/farms/{farm}/workers", "manager", s.workers)
	f("POST /api/farms/{farm}/workers", "manager", s.saveWorker)
	f("PUT /api/farms/{farm}/workers/{id}", "manager", s.saveWorker)
	f("POST /api/farms/{farm}/work-days", "manager", s.markWork)
	f("POST /api/farms/{farm}/workers/{id}/payments", "manager", s.payWorker)
	f("DELETE /api/farms/{farm}/worker-payments/{id}", "manager", s.voidWorkerPayment)
	f("GET /api/farms/{farm}/orders", "manager", s.orders)
	f("POST /api/farms/{farm}/orders", "manager", s.saveOrder)
	f("PUT /api/farms/{farm}/orders/{id}", "manager", s.saveOrder)
	f("POST /api/farms/{farm}/orders/{id}/status", "manager", s.orderStatus)
	f("POST /api/farms/{farm}/orders/{id}/payments", "manager", s.payOrder)
	f("DELETE /api/farms/{farm}/order-payments/{id}", "manager", s.voidOrderPayment)
	f("GET /api/farms/{farm}/market", "manager", s.market)
	f("POST /api/farms/{farm}/market/prices", "manager", s.setPrice)
	f("POST /api/farms/{farm}/market/check", "manager", s.checkMarket)
	f("GET /api/farms/{farm}/say/options", "worker", s.sayOptions)
	f("POST /api/farms/{farm}/say", "worker", s.say)
	f("POST /api/farms/{farm}/say/save", "worker", s.saveSaid)
	f("POST /api/farms/{farm}/join", "owner", s.joinFarm)
	f("GET /api/farms/{farm}/qr", "worker", s.qr)
	f("GET /api/farms/{farm}/audit", "owner", s.audit)
	f("GET /api/farms/{farm}/land", "worker", s.getLand)
	f("PUT /api/farms/{farm}/land", "manager", s.setLand)
	f("GET /api/farms/{farm}/plots", "worker", s.listPlots)
	f("POST /api/farms/{farm}/plots", "manager", s.createPlot)
	f("GET /api/farms/{farm}/plots/{id}", "worker", s.getPlot)
	f("GET /api/farms/{farm}/lost-trees", "worker", s.lostTrees)
	f("PUT /api/farms/{farm}/plots/{id}", "manager", s.updatePlot)
	f("PUT /api/farms/{farm}/plots/{id}/tree-age", "manager", s.setTreeAge)
	f("POST /api/farms/{farm}/plots/{id}/crops", "manager", s.addPlotCrop)
	f("POST /api/farms/{farm}/plots/{id}/crops/check", "worker", s.checkPlotCrop)
	f("PUT /api/farms/{farm}/plot-crops/{id}", "manager", s.updatePlotCrop)
	f("DELETE /api/farms/{farm}/plot-crops/{id}", "manager", s.removePlotCrop)
	f("GET /api/farms/{farm}/crops/find", "worker", s.findCrops)
	f("POST /api/farms/{farm}/crops/details", "worker", s.cropDetails)
	f("GET /api/farms/{farm}/plots/{id}/plan", "worker", s.plotPlan)
	f("POST /api/farms/{farm}/plots/{id}/logs", "worker", s.addPlotLog)
	f("POST /api/farms/{farm}/plot-logs/{id}/void", "manager", s.voidPlotLog)
	f("POST /api/farms/{farm}/plots/{id}/advice", "manager", s.askAdvice)
	f("GET /api/farms/{farm}/advice/{id}", "worker", s.getAdvice)
	f("GET /api/farms/{farm}/houseplants", "worker", s.listHousePlants)
	f("POST /api/farms/{farm}/houseplants", "manager", s.createHousePlant)
	f("GET /api/farms/{farm}/houseplants/{id}", "worker", s.getHousePlant)
	f("PUT /api/farms/{farm}/houseplants/{id}", "manager", s.updateHousePlant)
	f("POST /api/farms/{farm}/houseplants/{id}/logs", "worker", s.addHousePlantLog)
	f("POST /api/farms/{farm}/houseplant-logs/{id}/void", "manager", s.voidHousePlantLog)
	f("GET /api/farms/{farm}/apiary", "worker", s.apiary)
	f("POST /api/farms/{farm}/hives", "manager", s.createHive)
	f("GET /api/farms/{farm}/hives/{id}", "worker", s.getHive)
	f("PUT /api/farms/{farm}/hives/{id}", "manager", s.updateHive)
	f("POST /api/farms/{farm}/hives/{id}/split", "manager", s.splitHive)
	f("POST /api/farms/{farm}/hives/{id}/logs", "worker", s.addHiveLog)
	f("POST /api/farms/{farm}/hive-logs/{id}/void", "manager", s.voidHiveLog)
	f("GET /api/farms/{farm}/stores", "worker", s.stores)
	f("POST /api/farms/{farm}/stores", "manager", s.createStore)
	f("GET /api/farms/{farm}/stores/{id}", "worker", s.getStore)
	f("PUT /api/farms/{farm}/stores/{id}", "manager", s.updateStore)
	f("POST /api/farms/{farm}/stores/{id}/logs", "worker", s.addStoreLog)
	f("POST /api/farms/{farm}/store-logs/{id}/void", "manager", s.voidStoreLog)
	f("POST /api/farms/{farm}/propagations", "manager", s.createPropagation)
	f("PUT /api/farms/{farm}/propagations/{id}", "worker", s.updatePropagation)
	f("POST /api/farms/{farm}/propagations/{id}/sell", "manager", s.sellPropagation)
	f("GET /api/farms/{farm}/photos", "worker", s.listPhotos)
	f("GET /api/farms/{farm}/photos/latest", "worker", s.latestPhotos)
	f("POST /api/farms/{farm}/photos", "worker", s.addPhoto)
	f("GET /api/farms/{farm}/photos/{id}", "worker", s.photo)
	f("DELETE /api/farms/{farm}/photos/{id}", "manager", s.deletePhoto)
	f("PUT /api/farms/{farm}/photos/{id}/focus", "worker", s.setPhotoFocus)
	f("POST /api/farms/{farm}/photos/{id}/find-head", "worker", s.findHead)
	f("GET /api/farms/{farm}/slides", "worker", s.slides)
	f("POST /api/farms/{farm}/help", "worker", s.askHelp)
	f("GET /api/farms/{farm}/help", "worker", s.listHelp)
	f("GET /api/farms/{farm}/help/{id}", "worker", s.getHelp)
	f("DELETE /api/farms/{farm}/help/{id}", "manager", s.deleteHelp)
	f("POST /api/farms/{farm}/agent/test", "manager", s.testAgent)
	f("POST /api/farms/{farm}/ask", "worker", s.farmAsk)
	f("POST /api/farms/{farm}/plant-id", "worker", s.identifyPlant)
	f("GET /api/farms/{farm}/plant-id", "worker", s.listPlantIDs)
	f("GET /api/farms/{farm}/plant-id/{id}", "worker", s.getPlantID)
	f("DELETE /api/farms/{farm}/plant-id/{id}", "worker", s.deletePlantID)
	f("DELETE /api/farms/{farm}/plant-id", "worker", s.deletePlantID)

	s.linkRoutes(mux)
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "no such API route")
	}))
	if s.Static != nil {
		mux.Handle("/", s.static())
	}
	return s.secure(s.logRequests(squeeze(mux)))
}

// ---------- Middleware ----------

type ctxKey int

const (
	userKey ctxKey = iota
)

type farmHandler func(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm)

// session is /api/me for the web app's start: signed out is an ordinary answer there, not an error.
func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if u, err := s.Accounts.SessionUser(r.Context(), c.Value); err == nil {
			s.me(w, r, u)
			return
		}
	}
	// The very first visit opens on "Create account".
	var users int
	if err := s.Accounts.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&users); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"user": nil, "farms": []any{}, "first": users == 0})
}

func (s *Server) auth(h func(http.ResponseWriter, *http.Request, account.User)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		token := ""
		if err == nil {
			token = c.Value
		}
		u, err := s.Accounts.SessionUser(r.Context(), token)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "please sign in")
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), userKey, u)), u)
	})
}

var roleRank = map[string]int{"worker": 1, "manager": 2, "owner": 3}

func (s *Server) inFarm(minRole string, h farmHandler) func(http.ResponseWriter, *http.Request, account.User) {
	return func(w http.ResponseWriter, r *http.Request, u account.User) {
		f, err := s.Accounts.GetFarm(r.Context(), u.ID, r.PathValue("farm"))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.Farms.SetZone(f.ID, f.Timezone, f.Country)
		if roleRank[f.Role] < roleRank[minRole] {
			writeErr(w, http.StatusForbidden, "your role ("+f.Role+") can't do this")
			return
		}
		if r.Method != http.MethodGet {
			r = r.WithContext(farm.WithQuestions(r.Context(), strings.Split(r.Header.Get("X-Sure"), ",")))
		}
		h(w, r, u, f)
	}
}

// secure adds security headers and blocks cross-site form posts.
func (s *Server) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Permissions-Policy", "camera=(self), geolocation=()")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		// API writes must come from our own page: browsers won't send this header cross-site without CORS approval.
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("X-Requested-With") != "farm-manager" {
				writeErr(w, http.StatusForbidden, "missing request header")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

// Unwrap lets http.ResponseController reach the connection, so a handler can lengthen its own time limit.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Without Unwrap, lengthening a reply's time limit fails quietly and slow answers are cut off at 60 seconds.
var _ interface{ Unwrap() http.ResponseWriter } = (*statusWriter)(nil)

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			s.Log.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds())
		}
	})
}

// ---------- Helpers ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var unsure *farm.Unsure
	switch {
	case errors.As(err, &unsure):
		// Nothing is saved yet: the app asks, and sends the request again with the code when the answer is yes.
		writeJSON(w, http.StatusConflict, map[string]string{"error": unsure.Question, "code": "ask", "sure": unsure.Code})
	case errors.Is(err, farm.ErrInvalid):
		msg := strings.TrimPrefix(err.Error(), farm.ErrInvalid.Error()+": ")
		writeErr(w, http.StatusBadRequest, msg)
	case errors.Is(err, farm.ErrNotFound):
		writeErr(w, http.StatusNotFound, "not found")
	case errors.Is(err, farm.ErrForbidden):
		writeErr(w, http.StatusForbidden, "not allowed")
	case errors.Is(err, farm.ErrConflict):
		writeErr(w, http.StatusConflict, strings.TrimPrefix(err.Error(), farm.ErrConflict.Error()+": "))
	case errors.Is(err, account.ErrBadLogin):
		writeErr(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, account.ErrEmailTaken):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		s.Log.Error("request failed", "path", r.URL.Path, "err", err)
		writeErr(w, http.StatusInternalServerError, "something went wrong")
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request body: "+err.Error())
		return false
	}
	return true
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimiter allows n attempts per window per key (used for sign-in).
type rateLimiter struct {
	mu     sync.Mutex
	n      int
	window time.Duration
	hits   map[string][]time.Time
}

func newRateLimiter(n int, window time.Duration) *rateLimiter {
	return &rateLimiter{n: n, window: window, hits: map[string][]time.Time{}}
}

func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	keep := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			keep = append(keep, t)
		}
	}
	if len(keep) >= l.n {
		l.hits[key] = keep
		return false
	}
	l.hits[key] = append(keep, now)
	if len(l.hits) > 10000 { // keep memory bounded
		l.hits = map[string][]time.Time{}
	}
	return true
}
