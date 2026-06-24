package validation

// Sanitizer provides a standard interface for DTOs to mutate/normalize their own fields.
type Sanitizer interface {
	Sanitize()
}
