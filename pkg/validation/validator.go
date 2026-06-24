package validation

import (
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/go-playground/validator/v10"
)

var (
	v    *validator.Validate
	once sync.Once
)

// Get returns the singleton validator instance.
func Get() *validator.Validate {
	once.Do(func() {
		v = validator.New(validator.WithRequiredStructEnabled())

		// Extracts the JSON tag name to use in validation errors instead of the Go struct field name.
		v.RegisterTagNameFunc(func(fld reflect.StructField) string {
			name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
			if name == "-" {
				return ""
			}
			return name
		})

		// Register custom date format validation.
		v.RegisterValidation("dob_format", validateDOB)
	})
	return v
}

func validateDOB(fl validator.FieldLevel) bool {
	dobStr := fl.Field().String()

	if len(dobStr) != 10 {
		return false
	}

	parsedDate, err := time.Parse("2006-01-02", dobStr)
	if err != nil {
		return false
	}

	now := time.Now()

	minValidDate := now.AddDate(-120, 0, 0)

	return parsedDate.Before(now) && parsedDate.After(minValidDate)
}
