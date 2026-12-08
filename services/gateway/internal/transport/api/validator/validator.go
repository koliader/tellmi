package validator

import (
	"regexp"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// hexColorRegex matches hex colors: #RGB or #RRGGBB, case-insensitive.
var hexColorRegex = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}){1,2}$`)

// validateHexColor is a custom validator for the "hexcolor" tag.
var validateHexColor validator.Func = func(fl validator.FieldLevel) bool {
	color, ok := fl.Field().Interface().(string)
	if !ok {
		return false
	}
	return hexColorRegex.MatchString(color)
}

// RegisterCustomValidators registers all custom validators on gin's binding engine.
// It must be called once before any request is handled.
func RegisterCustomValidators() error {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		return v.RegisterValidation("hexcolor", validateHexColor)
	}
	return nil
}
