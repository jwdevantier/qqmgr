// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package serve

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"qqmgr/internal/config"
)

// BuildState represents the state of an image build
type BuildState struct {
	Status      string     // "running", "completed", "failed"
	StartedAt   time.Time  `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Pid         int        // Process ID of build command
	OutputFile  string     // Path to build output log
	ImagePath   string     // Path to built image (set on completion)
	Error       string     // Error message (set on failure)
}

var (
	buildStates = make(map[string]*BuildState) // keyed by image name
	buildMutex  sync.RWMutex
)

// GetBuildState retrieves the build state for an image
func GetBuildState(imageName string) (*BuildState, bool) {
	buildMutex.RLock()
	defer buildMutex.RUnlock()
	state, exists := buildStates[imageName]
	return state, exists
}

// SetBuildState sets the build state for an image
func SetBuildState(imageName string, state *BuildState) {
	buildMutex.Lock()
	defer buildMutex.Unlock()
	buildStates[imageName] = state
}

// DeleteBuildState removes the build state for an image
func DeleteBuildState(imageName string) {
	buildMutex.Lock()
	defer buildMutex.Unlock()
	delete(buildStates, imageName)
}

// StartImageBuild starts an async build process for an image
func (s *Server) StartImageBuild(imageName string) (*BuildState, error) {
	// Check if build already in progress
	if state, exists := GetBuildState(imageName); exists && state.Status == "running" {
		return nil, fmt.Errorf("build already in progress for image '%s'", imageName)
	}

	// Determine output file path
	// Use a directory in the runtime dir for build logs
	runtimeDir, err := config.GetRuntimeDir(s.configFile)
	if err != nil {
		return nil, fmt.Errorf("failed to get runtime directory: %w", err)
	}
	buildLogDir := filepath.Join(runtimeDir, "builds")
	if err := os.MkdirAll(buildLogDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create build log directory: %w", err)
	}
	outputFile := filepath.Join(buildLogDir, fmt.Sprintf("%s.log", imageName))

	// Create output file
	logFile, err := os.Create(outputFile)
	if err != nil {
		return nil, fmt.Errorf("failed to create build log file: %w", err)
	}

	// Create initial build state
	state := &BuildState{
		Status:     "running",
		StartedAt:  time.Now(),
		OutputFile: outputFile,
	}
	SetBuildState(imageName, state)

	// Start build process asynchronously
	go func() {
		defer logFile.Close()

		// Run the build
		cmd := exec.Command("qqmgr", "img", "build", imageName)
		cmd.Stdout = logFile
		cmd.Stderr = logFile

		// Start the process
		if err := cmd.Start(); err != nil {
			completedAt := time.Now()
			state.Status = "failed"
			state.CompletedAt = &completedAt
			state.Error = fmt.Sprintf("failed to start build: %v", err)
			SetBuildState(imageName, state)
			return
		}

		state.Pid = cmd.Process.Pid
		SetBuildState(imageName, state)

		// Wait for completion
		err := cmd.Wait()
		completedAt := time.Now()

		if err != nil {
			state.Status = "failed"
			state.CompletedAt = &completedAt
			state.Error = fmt.Sprintf("build failed: %v", err)
		} else {
			state.Status = "completed"
			state.CompletedAt = &completedAt

			// Get the image path
			imagePath, err := s.appCtx.GetImagePath(imageName)
			if err == nil {
				state.ImagePath = imagePath
			}
		}

		SetBuildState(imageName, state)
	}()

	return state, nil
}
