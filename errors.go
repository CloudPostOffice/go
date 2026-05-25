package cloudpostoffice

import "fmt"

// CloudPostOfficeError is the base type for all SDK errors.
type CloudPostOfficeError struct {
	msg string
}

func (e *CloudPostOfficeError) Error() string { return e.msg }

// AuthenticationError is returned when authentication with the CloudPostOffice API fails.
type AuthenticationError struct {
	CloudPostOfficeError
	// Status is the HTTP status code returned by the API.
	Status int
}

func newAuthError(msg string, status int) *AuthenticationError {
	return &AuthenticationError{
		CloudPostOfficeError: CloudPostOfficeError{msg: msg},
		Status:               status,
	}
}

// ConnectionTimeoutError is returned when the MQTT connection times out.
type ConnectionTimeoutError struct {
	CloudPostOfficeError
}

func newConnectionTimeoutError(postboxID string) *ConnectionTimeoutError {
	return &ConnectionTimeoutError{
		CloudPostOfficeError: CloudPostOfficeError{
			msg: fmt.Sprintf("MQTT connection timed out for postbox %q", postboxID),
		},
	}
}
