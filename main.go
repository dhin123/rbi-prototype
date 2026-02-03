package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics
var (
	sessionCounter = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "rbi_sessions_total",
			Help: "Total number of RBI sessions created",
		},
		[]string{"status"},
	)
	activeSessionsGauge = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "rbi_active_sessions",
			Help: "Number of active RBI sessions",
		},
	)
	requestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "rbi_request_duration_seconds",
			Help:    "Duration of HTTP requests",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"endpoint", "method"},
	)
)

func init() {
	prometheus.MustRegister(sessionCounter)
	prometheus.MustRegister(activeSessionsGauge)
	prometheus.MustRegister(requestDuration)
}

// BrowserSession represents an isolated browser session
type BrowserSession struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	TargetURL   string    `json:"target_url"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	LastAccess  time.Time `json:"last_access"`
	ContainerID string    `json:"container_id"`
}

// SessionManager manages isolated browser sessions
type SessionManager struct {
	sessions map[string]*BrowserSession
	mu       sync.RWMutex
}

func NewSessionManager() *SessionManager {
	return &SessionManager{
		sessions: make(map[string]*BrowserSession),
	}
}

func (sm *SessionManager) CreateSession(userID, targetURL string) *BrowserSession {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	session := &BrowserSession{
		ID:          uuid.New().String(),
		UserID:      userID,
		TargetURL:   targetURL,
		Status:      "active",
		CreatedAt:   time.Now(),
		LastAccess:  time.Now(),
		ContainerID: fmt.Sprintf("browser-container-%s", uuid.New().String()[:8]),
	}

	sm.sessions[session.ID] = session
	sessionCounter.WithLabelValues("created").Inc()
	activeSessionsGauge.Set(float64(len(sm.sessions)))

	log.Printf("Created session %s for user %s targeting %s", session.ID, userID, targetURL)
	return session
}

func (sm *SessionManager) GetSession(sessionID string) (*BrowserSession, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	session, exists := sm.sessions[sessionID]
	if exists {
		session.LastAccess = time.Now()
	}
	return session, exists
}

func (sm *SessionManager) TerminateSession(sessionID string) bool {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if _, exists := sm.sessions[sessionID]; exists {
		delete(sm.sessions, sessionID)
		sessionCounter.WithLabelValues("terminated").Inc()
		activeSessionsGauge.Set(float64(len(sm.sessions)))
		log.Printf("Terminated session %s", sessionID)
		return true
	}
	return false
}

func (sm *SessionManager) ListSessions() []*BrowserSession {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	sessions := make([]*BrowserSession, 0, len(sm.sessions))
	for _, session := range sm.sessions {
		sessions = append(sessions, session)
	}
	return sessions
}

// Middleware for request timing
func timingMiddleware(next http.HandlerFunc, endpoint string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next(w, r)
		duration := time.Since(start).Seconds()
		requestDuration.WithLabelValues(endpoint, r.Method).Observe(duration)
	}
}

// Handler functions
func createSessionHandler(sm *SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			UserID    string `json:"user_id"`
			TargetURL string `json:"target_url"`
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		if req.UserID == "" || req.TargetURL == "" {
			http.Error(w, "user_id and target_url are required", http.StatusBadRequest)
			return
		}

		session := sm.CreateSession(req.UserID, req.TargetURL)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(session)
	}
}

func getSessionHandler(sm *SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID := r.URL.Query().Get("session_id")
		if sessionID == "" {
			http.Error(w, "session_id is required", http.StatusBadRequest)
			return
		}

		session, exists := sm.GetSession(sessionID)
		if !exists {
			http.Error(w, "Session not found", http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(session)
	}
}

func listSessionsHandler(sm *SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessions := sm.ListSessions()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(sessions)
	}
}

func terminateSessionHandler(sm *SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		sessionID := r.URL.Query().Get("session_id")
		if sessionID == "" {
			http.Error(w, "session_id is required", http.StatusBadRequest)
			return
		}

		if sm.TerminateSession(sessionID) {
			w.WriteHeader(http.StatusNoContent)
		} else {
			http.Error(w, "Session not found", http.StatusNotFound)
		}
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "healthy",
		"time":   time.Now().Format(time.RFC3339),
	})
}

func main() {
	sm := NewSessionManager()

	// Setup HTTP handlers
	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/api/v1/sessions/create", timingMiddleware(createSessionHandler(sm), "create_session"))
	http.HandleFunc("/api/v1/sessions/get", timingMiddleware(getSessionHandler(sm), "get_session"))
	http.HandleFunc("/api/v1/sessions/list", timingMiddleware(listSessionsHandler(sm), "list_sessions"))
	http.HandleFunc("/api/v1/sessions/terminate", timingMiddleware(terminateSessionHandler(sm), "terminate_session"))
	http.Handle("/metrics", promhttp.Handler())

	// Start HTTP server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:         ":" + port,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown
	go func() {
		log.Printf("Starting RBI service on port %s", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited")
}
