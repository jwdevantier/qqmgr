// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package serve

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"qqmgr/internal"
	"qqmgr/internal/vm"
	"qqmgr/internal/vmutil"
)

// listVMs handles GET /v1/vms
func (s *Server) listVMs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed", "", nil)
		return
	}

	vms := s.cfg.ListVMs()
	vmList := make([]map[string]interface{}, len(vms))
	for i, name := range vms {
		vmList[i] = map[string]interface{}{
			"name": name,
		}
	}

	OkResponse(w, http.StatusOK, map[string]interface{}{
		"vms": vmList,
	})
}

// vmStatus handles GET /v1/vms/:name/status
func (s *Server) vmStatus(w http.ResponseWriter, r *http.Request, vmName string) {
	if r.Method != http.MethodGet {
		ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed", "", nil)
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

	// Create VM manager
	manager := vm.NewManager(vmEntry)

	// Get VM status
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	status, err := manager.GetStatus(ctx)
	if err != nil {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Error getting VM status: %v", err), "", nil)
		return
	}

	// Read SSH config content if available
	var sshConfigContent string
	if configPath := vmEntry.SshConfigPath(); configPath != "" {
		stat, err := os.Stat(configPath)
		if err != nil {
			internal.GenerateSSHConfig(s.appCtx, vmName)
		} else if stat.IsDir() {
			ErrorResponse(w, http.StatusConflict, "Cannot read SSH config, object at path is a directory", "", map[string]any{
				"vm":   vmName,
				"path": configPath,
			})
			return
		}
		if data, err := os.ReadFile(configPath); err == nil {
			sshConfigContent = string(data)
		}
	}

	// Build response data
	responseData := map[string]interface{}{
		"name":          status.Name,
		"running":       status.IsRunning,
		"alive":         status.IsAlive,
		"qmp_connected": status.QMPConnected,
		"ssh": map[string]interface{}{
			"port":   status.SSHPort,
			"config": sshConfigContent,
		},
		"serial_file":    status.SerialFile,
		"qmp_socket":     status.QMPSocket,
		"monitor_socket": status.MonitorSocket,
		"qemu_stdout":    vmEntry.QemuStdoutPath(),
		"qemu_stderr":    vmEntry.QemuStderrPath(),
		"pid_file":       status.PIDFile,
	}

	if status.PID != nil {
		responseData["pid"] = *status.PID
	}

	if status.StatusDetails != nil {
		responseData["status_details"] = status.StatusDetails
	}

	OkResponse(w, http.StatusOK, responseData)
}

// vmStart handles POST /v1/vms/:name/start
func (s *Server) vmStart(w http.ResponseWriter, r *http.Request, vmName string) {
	if r.Method != http.MethodPost {
		ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed", "", nil)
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

	// Create VM manager
	manager := vm.NewManager(vmEntry)

	// Check if VM is already running
	status, err := manager.GetStatus(context.Background())
	if err != nil {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Error checking VM status: %v", err), "", nil)
		return
	}

	if status.IsRunning {
		extra := map[string]interface{}{
			"vm": vmName,
		}
		if status.PID != nil {
			extra["pid"] = *status.PID
		}
		OkResponse(w, http.StatusOK, map[string]any{
			"message": fmt.Sprintf("VM '%s' is already running", vmName),
			"vm":      vmName,
			"pid":     *status.PID,
		})
		return
	}

	// Create runtime directory
	if err := os.MkdirAll(vmEntry.DataDir, 0755); err != nil {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Error creating runtime directory: %v", err), "", nil)
		return
	}

	// Delete existing stdout/stderr log files since we will create new ones
	vmutil.DeleteLogFiles(vmEntry)

	// Start the VM (this will block for ~6s waiting for QMP socket)
	if err := startVMInternal(vmEntry); err != nil {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Error starting VM: %v", err), "", nil)
		return
	}

	// Get the PID after starting
	status, _ = manager.GetStatus(context.Background())
	responseData := map[string]interface{}{
		"message": fmt.Sprintf("VM '%s' started successfully", vmName),
		"vm":      vmName,
	}
	if status.PID != nil {
		responseData["pid"] = *status.PID
	}

	OkResponse(w, http.StatusOK, responseData)
}

// vmStop handles POST /v1/vms/:name/stop
func (s *Server) vmStop(w http.ResponseWriter, r *http.Request, vmName string) {
	if r.Method != http.MethodPost {
		ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed", "", nil)
		return
	}

	// Parse query parameters
	timeoutStr := r.URL.Query().Get("timeout")
	forceStr := r.URL.Query().Get("force")

	timeout := 20 // default
	if timeoutStr != "" {
		if t, err := strconv.Atoi(timeoutStr); err == nil && t > 0 {
			timeout = t
		}
	}

	force := true // default
	if forceStr != "" {
		if f, err := strconv.ParseBool(forceStr); err == nil {
			force = f
		}
	}

	// Resolve VM configuration
	vmEntry, err := s.appCtx.ResolveVM(vmName)
	if err != nil {
		ErrorResponse(w, http.StatusNotFound, fmt.Sprintf("VM '%s' not found", vmName), "VM_NOT_FOUND", map[string]interface{}{
			"vm": vmName,
		})
		return
	}

	// Create VM manager
	manager := vm.NewManager(vmEntry)

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()

	// Get initial status
	status, err := manager.GetStatus(ctx)
	if err != nil {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Error getting VM status: %v", err), "", nil)
		return
	}

	if !status.IsRunning {
		// VM not running - return success (idempotent)
		OkResponse(w, http.StatusOK, map[string]interface{}{
			"message": fmt.Sprintf("VM '%s' not running", vmName),
			"vm":      vmName,
		})
		return
	}

	// Stop the VM
	success, err := manager.Stop(ctx, time.Duration(timeout)*time.Second, force)
	if err != nil {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to stop VM: %v", err), "", nil)
		return
	}

	if !success {
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to stop VM '%s'", vmName), "", nil)
		return
	}

	OkResponse(w, http.StatusOK, map[string]interface{}{
		"message": fmt.Sprintf("VM '%s' stopped successfully", vmName),
		"vm":      vmName,
	})
}
