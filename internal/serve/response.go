// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package serve

import (
	"encoding/json"
	"net/http"
)

// Response represents the standard API response envelope
type Response struct {
	OK    bool        `json:"ok"`
	Data  interface{} `json:"data,omitempty"`
	Error *ErrorInfo  `json:"error,omitempty"`
}

// ErrorInfo represents error details in the response
type ErrorInfo struct {
	Message string                 `json:"message"`
	Code    string                 `json:"code,omitempty"`
	Extra   map[string]interface{} `json:"-"` // For additional fields
}

// MarshalJSON implements custom JSON marshaling to include extra fields
func (e *ErrorInfo) MarshalJSON() ([]byte, error) {
	// Create a map with the standard fields
	result := map[string]interface{}{
		"message": e.Message,
	}
	if e.Code != "" {
		result["code"] = e.Code
	}
	// Add any extra fields
	for k, v := range e.Extra {
		result[k] = v
	}
	return json.Marshal(result)
}

// writeJSON writes a JSON response with the given status code
func writeJSON(w http.ResponseWriter, statusCode int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// If we can't encode the response, log it but don't try to send another response
		// as headers are already written
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

// OkResponse writes a successful response with the given data
func OkResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	writeJSON(w, statusCode, Response{
		OK:   true,
		Data: data,
	})
}

// ErrorResponse writes an error response with the given status code and error info
func ErrorResponse(w http.ResponseWriter, statusCode int, message string, code string, extra map[string]interface{}) {
	writeJSON(w, statusCode, Response{
		OK: false,
		Error: &ErrorInfo{
			Message: message,
			Code:    code,
			Extra:   extra,
		},
	})
}
