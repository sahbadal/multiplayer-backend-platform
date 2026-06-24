package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-playground/validator/v10"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/validation"
)

// APIResponse matches
type APIResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	Data    any    `json:"data,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ValidationErrorDetail represents a single field validation failure
type ValidationErrorDetail struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// WriteJSON sends a success response (HTTP 200/201)
func WriteJSON(w http.ResponseWriter, status int, data any, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	response := APIResponse{
		Success: true,
		Data:    data,
		Message: message,
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		slog.Error("Failed to encode JSON response", "error", err)
	}
}

// WriteError sends a standard failure response (HTTP 400/500)
func WriteError(w http.ResponseWriter, status int, err error, userMessage string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	errorMsg := ""
	if err != nil {
		errorMsg = err.Error()
	}

	response := APIResponse{
		Success: false,
		Message: userMessage,
		Error:   errorMsg,
	}

	if status >= 500 {
		slog.Error("Internal Server Error", "error", err)
	}

	_ = json.NewEncoder(w).Encode(response)
}

// DecodeAndValidate reads the JSON body, triggers sanitization, and validates constraints.
// The parameter 'v' MUST be a pointer to a struct.
func DecodeAndValidate(r *http.Request, v any) error {
	defer r.Body.Close()

	// 1. Decode payload
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return fmt.Errorf("malformed json payload: %w", err)
	}

	// 2. Sanitize if the interface is implemented
	if s, ok := v.(validation.Sanitizer); ok {
		s.Sanitize()
	}

	// 3. Validate constraints
	if err := validation.Get().Struct(v); err != nil {
		return err
	}

	return nil
}

// WriteValidationError formats validator/v10 errors into a frontend-friendly JSON array
func WriteValidationError(w http.ResponseWriter, err error) {

	// Check if the error is specifically a Validation error
	if valErrors, ok := errors.AsType[validator.ValidationErrors](err); ok {
		var details []ValidationErrorDetail
		for _, fe := range valErrors {
			details = append(details, ValidationErrorDetail{
				Field:   fe.Field(),
				Message: getErrorMessage(fe),
			})
		}

		w.Header().Set("Content-Type", "application/json")
		// HTTP 422 is standard for semantic validation failures
		w.WriteHeader(http.StatusUnprocessableEntity)

		response := APIResponse{
			Success: false,
			Message: "Validation failed",
			Data:    details,
		}
		_ = json.NewEncoder(w).Encode(response)
		return
	}

	// Fallback for non-validation errors
	WriteError(w, http.StatusBadRequest, err, "Invalid request payload")
}

// getErrorMessage maps specific validator tags to human-readable text
func getErrorMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "This field is required"
	case "email":
		return "Must be a valid email address"
	case "min":
		return "Must be at least " + fe.Param() + " characters"
	case "max":
		return "Must be no more than " + fe.Param() + " characters"
	case "len":
		return "Must be exactly " + fe.Param() + " characters"
	case "numeric":
		return "Must contain only numbers"
	case "dob_format":
		return "Must be a valid date (YYYY-MM-DD) and within acceptable ranges"
	case "gt":
		return "Must be greater than " + fe.Param()
	default:
		return "Invalid value"
	}
}
