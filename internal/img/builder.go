// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package img

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"qqmgr/internal/debug"
	"qqmgr/internal/downloader"
)

// Generic helper function to convert map[string]any to any struct type
// Intended to be used when converting the `extras` provided to an ImageConfig
// into a structure specific to the concrete type of image builder
func DecodeExtraConfig[T any](extra map[string]any) (*T, error) {
	var result T

	jsonBytes, err := json.Marshal(extra)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal extra config: %w", err)
	}

	if err := json.Unmarshal(jsonBytes, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &result, nil
}

// ImageBuilder defines the interface for image builders
type ImageBuilder interface {
	Build(ctx context.Context, vars map[string]any) error
	GetEnv(vars map[string]any) map[string]any
	GetStateDir() string
	GetManifest() (map[string]string, error) // Returns input hashes for caching
}

type InitImageBuilderFn func(name string, base *BaseImageBuilder, downloader *downloader.Downloader) (ImageBuilder, error)

// BaseImageBuilder provides common functionality for image builders
type BaseImageBuilder struct {
	config *ImageConfig
	// path to the directory containing the config file
	configDir string
	// where build artifacts etc are stored
	stateDir        string
	qemuImg         string
	envHookExecutor *EnvHookExecutor

	// global [vars] section from config
	globalVars map[string]any

	// used for caching GetEnv()
	_env map[string]any
}

func (b *BaseImageBuilder) GetEnv(vars map[string]any) map[string]any {
	if b._env == nil {
		env := make(map[string]any)

		for key, val := range vars {
			env[key] = val
		}
		imgconf := b.config
		for key, val := range imgconf.Env {
			env[key] = val
		}

		if imgconf.EnvHook != nil {
			debug.Dbg("env hook detected, running it\n")
			// TODO: configDir was Manager.configDir (saved in TemplateProcessor)
			if processedEnv, err := b.envHookExecutor.Execute(
				b.config.EnvHook, b.configDir, env,
			); err == nil {
				env = processedEnv
			} else {
				fmt.Fprintf(os.Stderr, "error executing env hook (TODO: error out)\n")
			}
		} else {
			debug.Dbg("no env hook defined, skipping\n")
		}
		b._env = env
	}

	m := make(map[string]any)
	for k, v := range b._env {
		m[k] = v
	}
	return m
}

// NewBaseImageBuilder creates a new base image builder
func NewBaseImageBuilder(config *ImageConfig, configDir, stateDir, qemuImg string, vars map[string]any) *BaseImageBuilder {
	return &BaseImageBuilder{
		config:     config,
		configDir:  configDir,
		stateDir:   stateDir,
		qemuImg:    qemuImg,
		globalVars: vars,
	}
}

// initStateDir resolves stateDir to an absolute path and ensures it exists
func (b *BaseImageBuilder) initStateDir() error {
	absPath, err := filepath.Abs(b.stateDir)
	if err != nil {
		return err
	}
	b.stateDir = absPath
	if err := os.MkdirAll(b.stateDir, 0755); err != nil {
		return err
	}
	return nil
}

// GetStateDir returns the state directory for this image
func (b *BaseImageBuilder) GetStateDir() string {
	return b.stateDir
}

// ensureStateDir ensures the state directory exists and is absolute
func (b *BaseImageBuilder) ensureStateDir() error {
	return b.initStateDir()
}

// getManifestPath returns the path to the manifest file
func (b *BaseImageBuilder) getManifestPath() string {
	return filepath.Join(b.stateDir, "manifest.json")
}

// loadManifest loads the stored manifest from disk
func (b *BaseImageBuilder) loadManifest() (map[string]string, error) {
	manifestPath := b.getManifestPath()
	if _, err := os.Stat(manifestPath); err != nil {
		return nil, nil // No manifest exists yet
	}

	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}

	var manifest map[string]string
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}

	return manifest, nil
}

// saveManifest saves the manifest to disk
func (b *BaseImageBuilder) saveManifest(manifest map[string]string) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}

	manifestPath := b.getManifestPath()
	return os.WriteFile(manifestPath, data, 0644)
}

// manifestChanged checks if the current manifest differs from the stored one
func (b *BaseImageBuilder) manifestChanged(currentManifest map[string]string) (bool, error) {
	storedManifest, err := b.loadManifest()
	if err != nil {
		return true, err // Consider changed if we can't load stored manifest
	}

	if storedManifest == nil {
		return true, nil // No stored manifest, consider changed
	}

	// Compare manifests
	if len(currentManifest) != len(storedManifest) {
		return true, nil
	}

	for k, v := range currentManifest {
		if storedManifest[k] != v {
			return true, nil
		}
	}

	return false, nil
}
