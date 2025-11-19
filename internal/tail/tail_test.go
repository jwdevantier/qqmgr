// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package tail

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestShowLastLines(t *testing.T) {
	// Create a temporary file for testing
	tempFile, err := os.CreateTemp("", "tail-test")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tempFile.Name())

	// Write some test lines
	testLines := []string{
		"Line 1",
		"Line 2",
		"Line 3",
		"Line 4",
		"Line 5",
		"Line 6",
		"Line 7",
		"Line 8",
		"Line 9",
		"Line 10",
		"Line 11",
		"Line 12",
	}

	for _, line := range testLines {
		if _, err := tempFile.WriteString(line + "\n"); err != nil {
			t.Fatalf("Failed to write to temp file: %v", err)
		}
	}
	tempFile.Close()

	// Test showing last 5 lines
	err = ShowLastLines(tempFile.Name(), 5)
	if err != nil {
		t.Fatalf("ShowLastLines() failed: %v", err)
	}
}

func TestShowLastLinesWithFewerLines(t *testing.T) {
	// Create a temporary file with fewer lines than requested
	tempFile, err := os.CreateTemp("", "tail-test")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tempFile.Name())

	// Write only 3 lines
	testLines := []string{
		"Line 1",
		"Line 2",
		"Line 3",
	}

	for _, line := range testLines {
		if _, err := tempFile.WriteString(line + "\n"); err != nil {
			t.Fatalf("Failed to write to temp file: %v", err)
		}
	}
	tempFile.Close()

	// Test showing last 10 lines (should show all 3)
	err = ShowLastLines(tempFile.Name(), 10)
	if err != nil {
		t.Fatalf("ShowLastLines() failed: %v", err)
	}
}

func TestShowLastLinesWithEmptyFile(t *testing.T) {
	// Create an empty temporary file
	tempFile, err := os.CreateTemp("", "tail-test")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tempFile.Name())
	tempFile.Close()

	// Test showing last 5 lines from empty file
	err = ShowLastLines(tempFile.Name(), 5)
	if err != nil {
		t.Fatalf("ShowLastLines() failed: %v", err)
	}
}

func TestShowLastLinesWithNonexistentFile(t *testing.T) {
	// Test with a file that doesn't exist
	err := ShowLastLines("/nonexistent/file", 5)
	if err == nil {
		t.Error("ShowLastLines() should fail with nonexistent file")
	}
	if !strings.Contains(err.Error(), "failed to open file") {
		t.Errorf("Expected error about opening file, got: %v", err)
	}
}

func TestFollowFileOutput(t *testing.T) {
	// Create a temporary file for testing
	tempFile, err := os.CreateTemp("", "tail-test")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tempFile.Name())

	// Write initial content
	if _, err := tempFile.WriteString("Initial line\n"); err != nil {
		t.Fatalf("Failed to write to temp file: %v", err)
	}
	tempFile.Close()

	// Start following in a goroutine
	done := make(chan error, 1)
	go func() {
		done <- FollowFileOutput(tempFile.Name())
	}()

	// Wait a bit for the follow to start
	time.Sleep(100 * time.Millisecond)

	// Add more content to the file
	file, err := os.OpenFile(tempFile.Name(), os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatalf("Failed to open file for appending: %v", err)
	}

	if _, err := file.WriteString("New line 1\n"); err != nil {
		t.Fatalf("Failed to write new line: %v", err)
	}
	time.Sleep(50 * time.Millisecond)

	if _, err := file.WriteString("New line 2\n"); err != nil {
		t.Fatalf("Failed to write new line: %v", err)
	}
	file.Close()

	// Wait a bit more for the follow to process
	time.Sleep(100 * time.Millisecond)

	// The follow should still be running, so we'll just check that it didn't error immediately
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("FollowFileOutput() failed unexpectedly: %v", err)
		}
	default:
		// This is expected - the follow should still be running
	}
}

func TestDisplayFileOutput(t *testing.T) {
	// Create a temporary file for testing
	tempFile, err := os.CreateTemp("", "tail-test")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tempFile.Name())

	// Write some test content
	if err := os.WriteFile(tempFile.Name(), []byte("Test line 1\nTest line 2\n"), 0644); err != nil {
		t.Fatalf("Failed to write to temp file: %v", err)
	}

	// Test displaying last lines
	err = DisplayFileOutput(tempFile.Name(), false, 5)
	if err != nil {
		t.Fatalf("DisplayFileOutput() failed: %v", err)
	}
}

func TestDisplayFileOutputWithNonexistentFile(t *testing.T) {
	// Test with nonexistent file
	err := DisplayFileOutput("/nonexistent/file", false, 5)
	if err == nil {
		t.Error("DisplayFileOutput() should fail with nonexistent file")
	}
	if !strings.Contains(err.Error(), "file not found") {
		t.Errorf("Expected error about file not found, got: %v", err)
	}
}
