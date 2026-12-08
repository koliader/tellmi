package api_error

import (
	"errors"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"google.golang.org/grpc/codes"
)

func ErrorResponse(err error) gin.H {
	return gin.H{"error": err.Error()}
}

/*
 * ErrorInvalidArguments reports a binding failure in terms the person filling
 * in the form can act on.
 *
 * The raw error from the validator used to be returned verbatim, which put Go's
 * own wording on screen: "Key: 'UpdateUserReq.Bio' Error:Field validation for
 * 'Bio' failed on the 'max' tag". That names an internal type and a rule
 * identifier, states no bound, and says nothing about which input to change --
 * the tag is `max`, so the reader has to already know what it means.
 *
 * Falls back to the original error for anything that is not a validation
 * failure, so a genuine binding error is still reported rather than being
 * flattened into a generic message that hides it.
 */
func ErrorInvalidArguments(err error) gin.H {
	var invalid validator.ValidationErrors
	if !errors.As(err, &invalid) {
		return gin.H{"error": err.Error()}
	}

	// Reported one at a time, worst first by iteration order. A form highlights
	// one field at a time anyway, and a list of five messages for five empty
	// fields is noisier than fixing them in order.
	return gin.H{"error": describeValidation(invalid[0])}
}

// describeValidation turns one failed rule into a sentence.
func describeValidation(field validator.FieldError) string {
	label := humanFieldName(field)
	param := field.Param()

	switch field.Tag() {
	case "required":
		return label + " is required"
	case "min":
		// A min on a string is a length; on a number it is a value. Only strings
		// are used with min on this API, and "characters" is the honest reading
		// of what the user typed.
		if field.Kind() == reflect.String {
			return label + " must be at least " + param + " characters"
		}
		return label + " must be at least " + param
	case "max":
		if field.Kind() == reflect.String {
			return label + " must be at most " + param + " characters"
		}
		return label + " must be at most " + param
	case "email":
		return "That does not look like an email address"
	case "oneof":
		return label + " must be one of: " + param
	default:
		// An unrecognised rule is still a real failure, so it is reported as the
		// validator words it rather than being dropped.
		return label + " is not valid (" + field.Tag() + ")"
	}
}

// humanFieldName renders a Go field name as something to put in a sentence.
func humanFieldName(field validator.FieldError) string {
	name := field.Field()
	for i, r := range name {
		if i > 0 && r >= 'A' && r <= 'Z' {
			return strings.ToLower(name[:i]) + " " + strings.ToLower(name[i:])
		}
	}
	return strings.ToLower(name)
}

func ErrorCode(code *codes.Code) int {
	httpCode := http.StatusInternalServerError
	if code != nil {
		switch *code {
		case codes.AlreadyExists:
			httpCode = http.StatusBadRequest
		case codes.NotFound:
			httpCode = http.StatusNotFound
		case codes.Unauthenticated:
			httpCode = http.StatusUnauthorized
		case codes.PermissionDenied:
			// Authenticated, but not allowed: 403 rather than 401, so clients
			// do not mistake it for an expired session and try to refresh.
			httpCode = http.StatusForbidden
		case codes.InvalidArgument:
			httpCode = http.StatusBadRequest
		case codes.FailedPrecondition:
			// The request was well formed but the current state forbids it, e.g.
			// deleting the reserved fallback category. Reported as a client error
			// so it is not mistaken for a server fault.
			httpCode = http.StatusBadRequest
		case codes.Internal:
			httpCode = http.StatusInternalServerError
		}
	}
	return httpCode
}
