package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	json "encoding/json/v2"

	"ffmpeg-remote-transcoder/internal/browse"
	"ffmpeg-remote-transcoder/internal/config"
	"ffmpeg-remote-transcoder/internal/engine"
	"ffmpeg-remote-transcoder/internal/hub"
	"ffmpeg-remote-transcoder/internal/template"
)

type Server struct {
	cfg       *config.Config
	engine    *engine.Engine
	hub       *hub.Hub
	templates *template.Set
	staticFS  fs.FS
	basePath  string
}

func New(cfg *config.Config, eng *engine.Engine, h *hub.Hub, templates *template.Set, staticFS fs.FS, basePath string) *Server {
	return &Server{
		cfg:       cfg,
		engine:    eng,
		hub:       h,
		templates: templates,
		staticFS:  staticFS,
		basePath:  normalizeBasePath(basePath),
	}
}

func normalizeBasePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if !strings.HasSuffix(p, "/") {
		p += "/"
	}
	return path.Clean(p) + "/"
}

func (s *Server) BasePath() string { return s.basePath }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/meta", s.handleMeta)
	mux.HandleFunc("GET /api/tasks", s.handleTasks)
	mux.HandleFunc("POST /api/tasks", s.handleCreateTask)
	mux.HandleFunc("POST /api/start", s.handleStart)
	mux.HandleFunc("POST /api/pause", s.handlePause)
	mux.HandleFunc("POST /api/cancel", s.handleCancel)
	mux.HandleFunc("POST /api/clear", s.handleClear)
	mux.HandleFunc("POST /api/requeue-failed", s.handleRequeueFailed)
	mux.HandleFunc("POST /api/tasks/{id}/requeue-failed", s.handleRequeueFailedTask)
	mux.HandleFunc("POST /api/queue/reorder", s.handleReorderQueue)
	mux.HandleFunc("DELETE /api/tasks/{id}", s.handleDeleteTask)
	mux.HandleFunc("GET /api/browse", s.handleBrowse)
	mux.HandleFunc("GET /api/ws", s.hub.ServeWS)
	mux.HandleFunc("/", s.handleStatic)

	app := http.Handler(mux)
	if s.basePath != "/" {
		prefix := strings.TrimSuffix(s.basePath, "/")
		inner := mux
		app = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == prefix {
				http.Redirect(w, r, s.basePath, http.StatusMovedPermanently)
				return
			}
			if !strings.HasPrefix(r.URL.Path, s.basePath) {
				http.NotFound(w, r)
				return
			}
			cloned := r.Clone(r.Context())
			cloned.URL.Path = "/" + strings.TrimPrefix(r.URL.Path, s.basePath)
			inner.ServeHTTP(w, cloned)
		})
	}
	if s.cfg.Auth.Enable {
		return basicAuth(s.cfg.Auth.Username, s.cfg.Auth.Password, app)
	}
	return app
}

func basicAuth(username, password string, next http.Handler) http.Handler {
	expectedUser := sha256.Sum256([]byte(username))
	expectedPass := sha256.Sum256([]byte(password))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		gotUser := sha256.Sum256([]byte(user))
		gotPass := sha256.Sum256([]byte(pass))
		valid := ok &&
			subtle.ConstantTimeCompare(expectedUser[:], gotUser[:]) == 1 &&
			subtle.ConstantTimeCompare(expectedPass[:], gotPass[:]) == 1
		if !valid {
			w.Header().Set("WWW-Authenticate", `Basic realm="Transcoder", charset="UTF-8"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type templateInfo struct {
	Name              string   `json:"name"`
	Type              string   `json:"type"`
	OutfileSuffix     string   `json:"outfileSuffix"`
	InputSuffixFilter []string `json:"inputSuffixFilter"`
}

type metaResponse struct {
	Templates                         []templateInfo `json:"templates"`
	UploadEnabled                     bool           `json:"uploadEnabled"`
	InitialSelectPath                 string         `json:"initialSelectPath"`
	ResetCompletedJobsOnCancel        bool           `json:"resetCompletedJobsOnCancel"`
	ResetCompletedJobsOnRequeueFailed bool           `json:"resetCompletedJobsOnRequeueFailed"`
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	list := s.templates.List()
	infos := make([]templateInfo, 0, len(list))
	for _, t := range list {
		infos = append(infos, templateInfo{
			Name:              t.Name,
			Type:              t.Type,
			OutfileSuffix:     t.OutfileFileSuffix,
			InputSuffixFilter: t.InputFileSuffixFilter,
		})
	}
	writeJSON(w, http.StatusOK, metaResponse{
		Templates:                         infos,
		UploadEnabled:                     s.cfg.Upload.Enable,
		InitialSelectPath:                 s.cfg.InitialSelectPath,
		ResetCompletedJobsOnCancel:        s.cfg.EnableResetCompletedJobsOnCancel,
		ResetCompletedJobsOnRequeueFailed: s.cfg.EnableResetCompletedJobsOnRequeueFailed,
	})
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	tasks, state := s.engine.Tasks()
	writeJSON(w, http.StatusOK, engine.SnapshotEvent{Type: "snapshot", Tasks: tasks, State: state})
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req engine.CreateTaskRequest
	if err := json.Unmarshal(readBody(r), &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	task, err := s.engine.CreateTask(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	if err := s.engine.Start(); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, engine.ErrQueueEmpty) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePause(w http.ResponseWriter, r *http.Request) {
	s.engine.Pause()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	s.engine.Cancel()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type clearRequest struct {
	Scope string `json:"scope"`
}

func (s *Server) handleClear(w http.ResponseWriter, r *http.Request) {
	var req clearRequest
	if body := bytes.TrimSpace(readBody(r)); len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}
	scope := engine.ClearScope(strings.ToLower(strings.TrimSpace(req.Scope)))
	if scope == "" {
		scope = engine.ClearAll
	}
	cleared, err := s.engine.Clear(scope)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cleared": cleared})
}

func (s *Server) handleRequeueFailed(w http.ResponseWriter, r *http.Request) {
	s.engine.RequeueFailedTasks()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRequeueFailedTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.engine.RequeueFailedTask(id); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type reorderRequest struct {
	TaskIDs []string `json:"taskIds"`
}

func (s *Server) handleReorderQueue(w http.ResponseWriter, r *http.Request) {
	var req reorderRequest
	if err := json.Unmarshal(readBody(r), &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if err := s.engine.ReorderQueue(req.TaskIDs); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, engine.ErrQueueChanged) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.engine.DeleteQueuedTask(id); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	resp, err := browse.List(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" || name == "." {
		s.serveIndex(w, r)
		return
	}
	if s.staticFS != nil {
		if data, err := fs.ReadFile(s.staticFS, name); err == nil {
			contentType := mimeType(name, data)
			w.Header().Set("Content-Type", contentType)
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
			return
		}
	}
	// SPA fallback.
	s.serveIndex(w, r)
}

func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) {
	if s.staticFS == nil {
		http.Error(w, "frontend not built", http.StatusInternalServerError)
		return
	}
	index, err := fs.ReadFile(s.staticFS, "index.html")
	if err != nil {
		http.Error(w, "frontend not built", http.StatusInternalServerError)
		return
	}
	injection := fmt.Sprintf(`<script>window.__BASE_PATH__=%q;</script>`, s.basePath)
	html := strings.Replace(string(index), "</head>", injection+"</head>", 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(html))
}

func mimeType(name string, data []byte) string {
	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".json":
		return "application/json"
	case ".ico":
		return "image/x-icon"
	case ".png":
		return "image/png"
	case ".woff2":
		return "font/woff2"
	}
	return http.DetectContentType(data)
}

func readBody(r *http.Request) []byte {
	if r.Body == nil {
		return nil
	}
	defer r.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	return data
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Error("marshal response", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// Run starts the HTTP server and shuts it down when ctx is canceled.
func Run(ctx context.Context, srv *Server, addr string) error {
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("http server listening", "addr", addr, "basePath", srv.BasePath(), "auth", srv.cfg.Auth.Enable)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	}
}
