// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package serve

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"

	"qqmgr/internal/vm"
)

// parseOffsetLimit parses offset and limit query parameters
func parseOffsetLimit(r *http.Request) (int64, int, error) {
	offsetStr := r.URL.Query().Get("offset")
	limitStr := r.URL.Query().Get("limit")

	offset := int64(0)
	if offsetStr != "" {
		o, err := strconv.ParseInt(offsetStr, 10, 64)
		if err != nil || o < 0 {
			return 0, 0, fmt.Errorf("invalid offset parameter")
		}
		offset = o
	}

	limit := 4096 // default
	if limitStr != "" {
		l, err := strconv.Atoi(limitStr)
		if err != nil || l <= 0 {
			return 0, 0, fmt.Errorf("invalid limit parameter")
		}
		limit = l
	}

	return offset, limit, nil
}

// readVMLog is a helper function to read VM log files
func (s *Server) readVMLog(w http.ResponseWriter, r *http.Request, vmName string, logType string, getFilePath func(string) (string, error)) {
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

	// Resolve VM configuration
	vmEntry, err := s.appCtx.ResolveVM(vmName)
	if err != nil {
		ErrorResponse(w, http.StatusNotFound, fmt.Sprintf("VM '%s' not found", vmName), "VM_NOT_FOUND", map[string]interface{}{
			"vm": vmName,
		})
		return
	}

	// Check if VM is running
	manager := vm.NewManager(vmEntry)
	status, err := manager.GetStatus(context.Background())
	if err != nil {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Error checking VM status: %v", err), "", nil)
		return
	}

	if !status.IsRunning {
		ErrorResponse(w, http.StatusConflict, fmt.Sprintf("VM '%s' is not running", vmName), "VM_NOT_RUNNING", map[string]interface{}{
			"vm": vmName,
		})
		return
	}

	// Get the log file path
	filePath, err := getFilePath(vmName)
	if err != nil {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Error getting log file path: %v", err), "", nil)
		return
	}

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		ErrorResponse(w, http.StatusNotFound, fmt.Sprintf("%s log file not found", logType), "FILE_NOT_FOUND", nil)
		return
	}

	// Read file at offset
	result, err := ReadFileAtOffset(filePath, offset, limit)
	if err != nil {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Error reading file: %v", err), "", nil)
		return
	}

	OkResponse(w, http.StatusOK, result)
}

// vmSerial handles GET /v1/vms/:name/serial
func (s *Server) vmSerial(w http.ResponseWriter, r *http.Request, vmName string) {
	s.readVMLog(w, r, vmName, "serial", func(vm string) (string, error) {
		vmEntry, err := s.appCtx.ResolveVM(vm)
		if err != nil {
			return "", err
		}
		return vmEntry.SerialFilePath(), nil
	})
}

// vmStdout handles GET /v1/vms/:name/stdout
func (s *Server) vmStdout(w http.ResponseWriter, r *http.Request, vmName string) {
	s.readVMLog(w, r, vmName, "stdout", func(vm string) (string, error) {
		vmEntry, err := s.appCtx.ResolveVM(vm)
		if err != nil {
			return "", err
		}
		return vmEntry.QemuStdoutPath(), nil
	})
}

// vmStderr handles GET /v1/vms/:name/stderr
func (s *Server) vmStderr(w http.ResponseWriter, r *http.Request, vmName string) {
	s.readVMLog(w, r, vmName, "stderr", func(vm string) (string, error) {
		vmEntry, err := s.appCtx.ResolveVM(vm)
		if err != nil {
			return "", err
		}
		return vmEntry.QemuStderrPath(), nil
	})
}
