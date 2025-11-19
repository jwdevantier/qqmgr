// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package serve

import (
	"fmt"
	"net/http"
	"os"
)

// listImages handles GET /v1/images
func (s *Server) listImages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed", "", nil)
		return
	}

	images := s.cfg.ListImages()
	imageList := make([]map[string]interface{}, 0, len(images))

	for _, name := range images {
		img, err := s.cfg.GetImage(name)
		if err != nil {
			continue
		}
		imageList = append(imageList, map[string]interface{}{
			"name":     name,
			"builder":  img.Builder,
			"img_size": img.ImgSize,
		})
	}

	OkResponse(w, http.StatusOK, map[string]interface{}{
		"images": imageList,
	})
}

// imageBuild handles POST /v1/images/:name/build
func (s *Server) imageBuild(w http.ResponseWriter, r *http.Request, imageName string) {
	if r.Method != http.MethodPost {
		ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed", "", nil)
		return
	}

	// Check if image exists in config
	_, err := s.cfg.GetImage(imageName)
	if err != nil {
		ErrorResponse(w, http.StatusNotFound, fmt.Sprintf("Image '%s' not found", imageName), "IMAGE_NOT_FOUND", map[string]interface{}{
			"image": imageName,
		})
		return
	}

	// Start the build
	state, err := s.StartImageBuild(imageName)
	if err != nil {
		ErrorResponse(w, http.StatusConflict, err.Error(), "BUILD_IN_PROGRESS", map[string]interface{}{
			"image": imageName,
		})
		return
	}

	// Return 202 Accepted with build status
	OkResponse(w, http.StatusAccepted, map[string]interface{}{
		"status":     state.Status,
		"started_at": state.StartedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}

// imageBuildStatus handles GET /v1/images/:name/build/status
func (s *Server) imageBuildStatus(w http.ResponseWriter, r *http.Request, imageName string) {
	if r.Method != http.MethodGet {
		ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed", "", nil)
		return
	}

	// Get build state
	state, exists := GetBuildState(imageName)
	if !exists {
		ErrorResponse(w, http.StatusNotFound, fmt.Sprintf("No build found for image '%s'", imageName), "BUILD_NOT_FOUND", map[string]interface{}{
			"image": imageName,
		})
		return
	}

	// Build response data
	responseData := map[string]interface{}{
		"status":     state.Status,
		"started_at": state.StartedAt.Format("2006-01-02T15:04:05Z07:00"),
	}

	if state.CompletedAt != nil {
		responseData["completed_at"] = state.CompletedAt.Format("2006-01-02T15:04:05Z07:00")
	} else {
		responseData["completed_at"] = nil
	}

	if state.Status == "completed" && state.ImagePath != "" {
		responseData["image_path"] = state.ImagePath
		responseData["error"] = nil
	} else if state.Status == "failed" {
		responseData["error"] = state.Error
	} else {
		responseData["error"] = nil
	}

	OkResponse(w, http.StatusOK, responseData)
}

// imageBuildOutput handles GET /v1/images/:name/build/output
func (s *Server) imageBuildOutput(w http.ResponseWriter, r *http.Request, imageName string) {
	if r.Method != http.MethodGet {
		ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed", "", nil)
		return
	}

	// Parse offset and limit
	offset, limit, err := parseOffsetLimit(r)
	if err != nil {
		ErrorResponse(w, http.StatusBadRequest, err.Error(), "INVALID_OFFSET", nil)
		return
	}

	// Get build state
	state, exists := GetBuildState(imageName)
	if !exists {
		ErrorResponse(w, http.StatusNotFound, fmt.Sprintf("No build found for image '%s'", imageName), "BUILD_NOT_FOUND", map[string]interface{}{
			"image": imageName,
		})
		return
	}

	// Check if output file exists
	if _, err := os.Stat(state.OutputFile); os.IsNotExist(err) {
		ErrorResponse(w, http.StatusNotFound, "Build output file not found", "FILE_NOT_FOUND", nil)
		return
	}

	// Read file at offset
	result, err := ReadFileAtOffset(state.OutputFile, offset, limit)
	if err != nil {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Error reading file: %v", err), "", nil)
		return
	}

	OkResponse(w, http.StatusOK, result)
}
