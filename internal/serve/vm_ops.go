// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package serve

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"qqmgr/internal/config"
	"qqmgr/internal/debug"
)

// startVMInternal starts the QEMU process with proper error handling
// This is duplicated from cmd/start.go to avoid coupling
func startVMInternal(vmEntry *config.VmEntry) error {
	// Get the full command with auto-injected arguments
	fullCmd := vmEntry.GetFullCommand()

	// Print debug information if debug flag is enabled
	debug.Info("QEMU binary: %s\n", vmEntry.QemuBin)
	if debug.IsInfo() {
		debug.Info("Full QEMU command: %s %s\n", vmEntry.QemuBin, strings.Join(fullCmd, " "))
	}
	if debug.IsDebug() {
		debug.Dbg("DEBUG: Command arguments:\n")
		for i, arg := range fullCmd {
			debug.Dbg("  [%d] %s\n", i, arg)
		}
	}

	// Build the command
	cmd := exec.Command(vmEntry.QemuBin, fullCmd...)

	// Create log files for QEMU stdout/stderr
	stdoutFile, err := os.Create(vmEntry.QemuStdoutPath())
	if err != nil {
		return fmt.Errorf("failed to create stdout log file: %w", err)
	}
	defer stdoutFile.Close()

	stderrFile, err := os.Create(vmEntry.QemuStderrPath())
	if err != nil {
		return fmt.Errorf("failed to create stderr log file: %w", err)
	}
	defer stderrFile.Close()

	// Set up stdout redirection to file
	cmd.Stdout = stdoutFile
	cmd.ExtraFiles = []*os.File{stdoutFile, stderrFile}

	// For stderr, we need both file logging and error capture
	// Create a buffer to capture stderr for error reporting
	var stderrBuf bytes.Buffer
	stderrMultiWriter := io.MultiWriter(stderrFile, &stderrBuf)
	cmd.Stderr = stderrMultiWriter

	// Start the process
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start QEMU process: %w", err)
	}

	// Wait for the process to either start successfully or fail
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	// Wait for either process completion or successful startup
	select {
	case err := <-done:
		// Process exited - this usually means an error
		stderrOutput := stderrBuf.String()

		if stderrOutput != "" {
			return fmt.Errorf("QEMU failed to start:\n%s", stderrOutput)
		}
		return fmt.Errorf("QEMU process exited unexpectedly: %w", err)

	case <-time.After(5 * time.Second):
		// Check if process is still running and QMP socket is available
		if cmd.Process == nil {
			return fmt.Errorf("QEMU process failed to start")
		}

		// Check if QMP socket is created (indicates successful startup)
		if _, err := os.Stat(vmEntry.QmpSocketPath()); err == nil {
			// Success! Process is running and QMP socket is available
			return nil
		}

		// Give it a bit more time for socket creation
		time.Sleep(1 * time.Second)
		if _, err := os.Stat(vmEntry.QmpSocketPath()); err == nil {
			return nil
		}

		// Still no socket, check if process is still running
		if cmd.Process == nil {
			return fmt.Errorf("QEMU process failed to start")
		}

		// Check if process is still running
		if err := cmd.Process.Signal(os.Signal(nil)); err != nil {
			// Process is not running
			stderrOutput := stderrBuf.String()
			if stderrOutput != "" {
				return fmt.Errorf("QEMU failed to start:\n%s", stderrOutput)
			}
			return fmt.Errorf("QEMU process failed to start")
		}

		// Process is running but no QMP socket - this might be normal for some VMs
		// that don't use QMP, so we'll consider it a success
		return nil
	}
}
