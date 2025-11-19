// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package serve

import (
	"fmt"
	"io"
	"os"
)

// FileReadResult represents the result of reading from a file at a specific offset
type FileReadResult struct {
	Content    string `json:"content"`
	Offset     int64  `json:"offset"`
	BytesRead  int    `json:"bytes_read"`
	NextOffset int64  `json:"next_offset"`
	FileSize   int64  `json:"file_size"`
	EOF        bool   `json:"eof"`
}

// ReadFileAtOffset reads up to `limit` bytes from a file starting at `offset`
func ReadFileAtOffset(filePath string, offset int64, limit int) (*FileReadResult, error) {
	// Open the file
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	// Get file size
	fileInfo, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}
	fileSize := fileInfo.Size()

	// Validate offset
	if offset < 0 {
		return nil, fmt.Errorf("offset cannot be negative")
	}
	if offset > fileSize {
		// Offset beyond EOF - return empty result
		return &FileReadResult{
			Content:    "",
			Offset:     offset,
			BytesRead:  0,
			NextOffset: offset,
			FileSize:   fileSize,
			EOF:        true,
		}, nil
	}

	// Seek to offset
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nil, fmt.Errorf("failed to seek to offset: %w", err)
	}

	// Read up to limit bytes
	buffer := make([]byte, limit)
	bytesRead, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// Determine if we've reached EOF
	eof := (offset + int64(bytesRead)) >= fileSize

	return &FileReadResult{
		Content:    string(buffer[:bytesRead]),
		Offset:     offset,
		BytesRead:  bytesRead,
		NextOffset: offset + int64(bytesRead),
		FileSize:   fileSize,
		EOF:        eof,
	}, nil
}
