// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package serve

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"qqmgr/internal"
	"qqmgr/internal/config"
)

// Server represents the HTTP API server
type Server struct {
	cfg        *config.Config
	appCtx     *internal.AppContext
	configFile string
	host       string
	port       int
	mux        *http.ServeMux
}

// NewServer creates a new API server instance
func NewServer(cfg *config.Config, configFile string, host string, port int) (*Server, error) {
	appCtx, err := internal.NewAppContext(cfg, configFile)
	if err != nil {
		return nil, fmt.Errorf("failed to create app context: %w", err)
	}

	s := &Server{
		cfg:        cfg,
		appCtx:     appCtx,
		configFile: configFile,
		host:       host,
		port:       port,
		mux:        http.NewServeMux(),
	}

	s.setupRoutes()
	return s, nil
}

// setupRoutes registers all API endpoints
func (s *Server) setupRoutes() {
	// VM management endpoints
	s.mux.HandleFunc("/v1/vms", s.handleVMs)
	s.mux.HandleFunc("/v1/vms/", s.handleVMsWithName)

	// Image management endpoints
	s.mux.HandleFunc("/v1/images", s.handleImages)
	s.mux.HandleFunc("/v1/images/", s.handleImagesWithName)
}

// handleVMs handles /v1/vms (list)
func (s *Server) handleVMs(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/v1/vms" {
		ErrorResponse(w, http.StatusNotFound, "Not found", "", nil)
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.listVMs(w, r)
	default:
		ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed", "", nil)
	}
}

// handleVMsWithName routes requests to /v1/vms/:name/*
func (s *Server) handleVMsWithName(w http.ResponseWriter, r *http.Request) {
	// Parse the path to extract VM name and subresource
	path := strings.TrimPrefix(r.URL.Path, "/v1/vms/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		ErrorResponse(w, http.StatusNotFound, "VM name required", "", nil)
		return
	}

	vmName := parts[0]

	// Route based on subresource
	if len(parts) == 1 {
		// No subresource - not allowed
		ErrorResponse(w, http.StatusNotFound, "Subresource required", "", nil)
		return
	}

	subresource := parts[1]
	switch subresource {
	case "status":
		s.vmStatus(w, r, vmName)
	case "start":
		s.vmStart(w, r, vmName)
	case "stop":
		s.vmStop(w, r, vmName)
	case "serial":
		s.vmSerial(w, r, vmName)
	case "stdout":
		s.vmStdout(w, r, vmName)
	case "stderr":
		s.vmStderr(w, r, vmName)
	default:
		ErrorResponse(w, http.StatusNotFound, "Unknown subresource", "", nil)
	}
}

// handleImages handles /v1/images (list)
func (s *Server) handleImages(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/v1/images" {
		ErrorResponse(w, http.StatusNotFound, "Not found", "", nil)
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.listImages(w, r)
	default:
		ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed", "", nil)
	}
}

// handleImagesWithName routes requests to /v1/images/:name/*
func (s *Server) handleImagesWithName(w http.ResponseWriter, r *http.Request) {
	// Parse the path to extract image name and subresource
	path := strings.TrimPrefix(r.URL.Path, "/v1/images/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		ErrorResponse(w, http.StatusNotFound, "Image name required", "", nil)
		return
	}

	imageName := parts[0]

	// Route based on subresource
	if len(parts) == 1 {
		// No subresource - not allowed
		ErrorResponse(w, http.StatusNotFound, "Subresource required", "", nil)
		return
	}

	// Check for /v1/images/:name/build/* subresources
	if len(parts) >= 2 && parts[1] == "build" {
		if len(parts) == 2 {
			// POST /v1/images/:name/build
			s.imageBuild(w, r, imageName)
			return
		}
		// /v1/images/:name/build/status or /v1/images/:name/build/output
		buildSubresource := parts[2]
		switch buildSubresource {
		case "status":
			s.imageBuildStatus(w, r, imageName)
		case "output":
			s.imageBuildOutput(w, r, imageName)
		default:
			ErrorResponse(w, http.StatusNotFound, "Unknown build subresource", "", nil)
		}
		return
	}

	ErrorResponse(w, http.StatusNotFound, "Unknown subresource", "", nil)
}

// loggingMiddleware logs HTTP requests
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		log.Printf("[HTTP] %s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
		log.Printf("[HTTP] %s %s - %v", r.Method, r.URL.Path, time.Since(start))
	})
}

// Start starts the HTTP server
func (s *Server) Start(ctx context.Context) error {
	addr := fmt.Sprintf("%s:%d", s.host, s.port)

	server := &http.Server{
		Addr:    addr,
		Handler: loggingMiddleware(s.mux),
	}

	log.Printf("Starting HTTP API server on %s", addr)

	// Run server in a goroutine
	errChan := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	// Wait for context cancellation or error
	select {
	case <-ctx.Done():
		log.Println("Shutting down HTTP server...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	case err := <-errChan:
		return err
	}
}
