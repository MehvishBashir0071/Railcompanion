package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"railcompanion/internal/cache"
	"railcompanion/internal/config"
	"railcompanion/internal/controllers"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
)

// corsMiddleware adds CORS headers and logs incoming requests
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
		log.Printf("[%s] %s %s (%v)", r.Method, r.URL.Path, r.RemoteAddr, time.Since(start))
	})
}

func main() {
	log.Println("==================================================")
	log.Println("  🚆 RailCompanion SDE-1 Backend Platform")
	log.Println("==================================================")

	// 1. Load runtime configuration
	cfg := config.LoadConfig()
	log.Printf("Loaded config: Port=%s, Redis=%s\n", cfg.ServerPort, cfg.RedisURL)

	// 2. Initialize PostgreSQL connection pool
	db, err := repositories.InitDB(cfg.DBURL)
	if err != nil {
		log.Fatalf("❌ Failed to connect to PostgreSQL: %v", err)
	}
	defer db.Close()
	log.Println("✅ PostgreSQL connection pool initialized")

	// 3. Initialize Redis client
	rdb, err := cache.InitRedis(cfg.RedisURL)
	if err != nil {
		log.Fatalf("❌ Failed to connect to Redis: %v", err)
	}
	defer rdb.Close()
	log.Println("✅ Redis connection established")

	// 4. Initialize Data Repositories
	stationRepo := repositories.NewStationRepository(db)
	trainRepo := repositories.NewTrainRepository(db)
	berthRepo := repositories.NewBerthRepository(db)
	assistanceRepo := repositories.NewAssistanceRepository(db)
	upgradeRepo := repositories.NewUpgradeRepository(db)

	// 5. Initialize Redis Priority Queue
	pq := cache.NewPriorityQueue(rdb)

	// 6. Initialize Business Service Layer
	splitRouteSvc := services.NewSplitRouteService(stationRepo, trainRepo, db)
	berthSwapSvc := services.NewBerthSwapService(berthRepo, rdb)
	coachAssistSvc := services.NewCoachAssistService(assistanceRepo, berthRepo, pq)
	vacantRadarSvc := services.NewVacantRadarService(upgradeRepo, berthRepo, db)

	// 7. Start Background SLA Watchdog Worker (checks every 30s for breached assistance SLAs on Train 1)
	watchdogCtx, cancelWatchdog := context.WithCancel(context.Background())
	defer cancelWatchdog()
	watchdog := services.NewSLAWatchdogWorker(assistanceRepo, pq, 30*time.Second, 1)
	go watchdog.Start(watchdogCtx)
	log.Println("✅ SLA Watchdog background goroutine launched (interval: 30s, train: 1)")

	// 8. Initialize Controllers
	routeCtrl := controllers.NewRouteController(stationRepo, splitRouteSvc)
	swapCtrl := controllers.NewSwapController(berthSwapSvc, berthRepo)
	assistCtrl := controllers.NewAssistController(coachAssistSvc, assistanceRepo)
	upgradeCtrl := controllers.NewUpgradeController(vacantRadarSvc)

	// 9. Register HTTP Endpoints
	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":    "healthy",
			"timestamp": time.Now().UTC().Format(time.RFC3339),
			"version":   "1.0.0",
		})
	})

	// Module 1: SplitRoute
	mux.HandleFunc("/api/stations", routeCtrl.GetStations)
	mux.HandleFunc("/api/routes/split", routeCtrl.SearchSplitRoutes)

	// Module 2: BerthSwap & PNR Session
	mux.HandleFunc("/api/pnr", swapCtrl.GetPNRDetails)
	mux.HandleFunc("/api/swaps/reasons", swapCtrl.GetReasons)
	mux.HandleFunc("/api/swaps/request", swapCtrl.RequestSwap)
	mux.HandleFunc("/api/swaps/pending", swapCtrl.GetPendingSwaps)
	mux.HandleFunc("/api/swaps/confirm", swapCtrl.ConfirmSwap)

	// Module 3: CoachAssist
	mux.HandleFunc("/api/assist/categories", assistCtrl.GetCategories)
	mux.HandleFunc("/api/assist/tickets", assistCtrl.CreateTicket)
	mux.HandleFunc("/api/assist/my-tickets", assistCtrl.GetMyTickets)
	mux.HandleFunc("/api/assist/coach", assistCtrl.GetCoachTickets)
	mux.HandleFunc("/api/assist/escalated", assistCtrl.GetEscalatedTickets)
	mux.HandleFunc("/api/assist/transition", assistCtrl.TransitionStatus)
	mux.HandleFunc("/api/assist/warn", assistCtrl.WarnAssistant)
	mux.HandleFunc("/api/assist/reassign", assistCtrl.ReassignTicket)

	// Module 4: VacantRadar
	mux.HandleFunc("/api/radar/vacancies", upgradeCtrl.ScanVacancies)
	mux.HandleFunc("/api/radar/upgrade", upgradeCtrl.ConfirmUpgrade)

	// Static Web Dashboard
	fs := http.FileServer(http.Dir("./web"))
	mux.Handle("/", fs)

	// 10. Start HTTP Server with Graceful Shutdown
	srv := &http.Server{
		Addr:         ":" + cfg.ServerPort,
		Handler:      corsMiddleware(mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("🚀 RailCompanion HTTP server running on http://localhost:%s\n", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("❌ HTTP server listen failed: %v", err)
		}
	}()

	// 11. Graceful Shutdown on SIGINT / SIGTERM
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)
	<-stopChan

	log.Println("\n🛑 Shutting down server gracefully...")
	cancelWatchdog()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("Server shutdown error: %v", err)
	}
	log.Println("👋 RailCompanion server stopped successfully.")
}
