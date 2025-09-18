// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package img

import "qqmgr/internal/config"

// Re-export types from config package for convenience
type ImageConfig = config.ImageConfig

// BaseImageConfig represents configuration for a base image
type BaseImageConfig struct {
	URL       string `json:"url"`
	SHA256Sum string `json:"sha256sum"`
}

type EnvHookConfig = config.EnvHookConfig
type TemplateConfig = config.TemplateConfig
type SourceConfig = config.SourceConfig
