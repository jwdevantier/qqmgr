// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package img

import (
	"context"
	"fmt"
	"path/filepath"

	"qqmgr/internal/downloader"
)

// Manager handles image building operations
type Manager struct {
	configDir  string
	runtimeDir string
	qemuBin    string
	qemuImg    string
	downloader *downloader.Downloader
}

// NewManager creates a new image manager
func NewManager(configDir, runtimeDir, qemuBin, qemuImg string) *Manager {
	downloadCacheDir := filepath.Join(runtimeDir, "download_cache")
	return &Manager{
		configDir:  configDir,
		runtimeDir: runtimeDir,
		qemuBin:    qemuBin,
		qemuImg:    qemuImg,
		downloader: downloader.NewDownloader(downloadCacheDir),
	}
}

// CreateBuilder creates an appropriate image builder based on the configuration
func (m *Manager) CreateBuilder(config *ImageConfig, imgName string) (ImageBuilder, error) {
	// Determine state directory
	stateDir := filepath.Join(m.runtimeDir, "img."+imgName)
	baseConfig := NewBaseImageBuilder(config, m.configDir, stateDir, m.qemuBin, m.qemuImg)

	switch config.Builder {
	case "raw":
		return NewRawImageBuilder(baseConfig), nil
	case "cloud-init":
		templateProcessor := NewTemplateProcessor(m.configDir)
		return NewCloudInitImageBuilder(baseConfig, m.downloader, templateProcessor), nil
	default:
		return nil, fmt.Errorf("unknown builder type: %s", config.Builder)
	}
}

// BuildImage builds a specific image
func (m *Manager) BuildImage(ctx context.Context, imgName string, config *ImageConfig, vars map[string]any) error {
	builder, err := m.CreateBuilder(config, imgName)
	if err != nil {
		return fmt.Errorf("failed to create builder: %w", err)
	}

	return builder.Build(ctx, vars)
}

// GetImagePath returns the path to a built image
func (m *Manager) GetImagePath(imgName string, config *ImageConfig) (string, error) {
	builder, err := m.CreateBuilder(config, imgName)
	if err != nil {
		return "", fmt.Errorf("failed to create builder: %w", err)
	}

	return builder.GetImagePath(), nil
}
