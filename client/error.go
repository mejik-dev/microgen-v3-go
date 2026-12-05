package client

import "fmt"

// ErrorKind classifies a MicrogenError.
type ErrorKind int

const (
	// KindAPI is a non-success HTTP status returned by the API.
	KindAPI ErrorKind = iota
	// KindRequest is a transport-level request failure.
	KindRequest
	// KindSerialization is a JSON encode/decode failure.
	KindSerialization
	// KindWebSocket is a WebSocket protocol or connection failure.
	KindWebSocket
	// KindInvalidArgument is invalid configuration or caller input.
	KindInvalidArgument
)

// MicrogenError is the unified error type for the SDK.
type MicrogenError struct {
	Kind       ErrorKind
	Status     int    // HTTP status for KindAPI
	StatusText string // HTTP status text for KindAPI
	Message    string
	Body       string // raw response body for KindAPI
	Err        error  // wrapped cause, if any
}

func (e *MicrogenError) Error() string {
	switch e.Kind {
	case KindAPI:
		return fmt.Sprintf("API error (%d): %s — %s", e.Status, e.Message, e.Body)
	case KindRequest:
		return fmt.Sprintf("HTTP request error: %s", e.cause())
	case KindSerialization:
		return fmt.Sprintf("Serialization error: %s", e.cause())
	case KindWebSocket:
		if e.Err == nil {
			return fmt.Sprintf("WebSocket error: %s", e.Message)
		}
		return fmt.Sprintf("WebSocket error: %s: %s", e.Message, e.Err)
	case KindInvalidArgument:
		return fmt.Sprintf("Invalid argument: %s", e.Message)
	default:
		return fmt.Sprintf("Microgen error (%d): %s", int(e.Kind), e.Message)
	}
}

// Unwrap exposes the wrapped cause to errors.Is/errors.As.
func (e *MicrogenError) Unwrap() error {
	return e.Err
}

// Is matches on Kind (and Status for KindAPI), enabling errors.Is with a
// zero-value *MicrogenError probe.
func (e *MicrogenError) Is(target error) bool {
	t, ok := target.(*MicrogenError)
	if !ok {
		return false
	}
	if e.Kind != t.Kind {
		return false
	}
	if e.Kind == KindAPI && t.Status != 0 && e.Status != t.Status {
		return false
	}
	return true
}

// cause renders the wrapped error, falling back to Message when absent.
func (e *MicrogenError) cause() string {
	if e.Err == nil {
		return e.Message
	}
	return e.Err.Error()
}

func apiError(status int, statusText, body string) *MicrogenError {
	return &MicrogenError{
		Kind:       KindAPI,
		Status:     status,
		StatusText: statusText,
		Message:    statusText,
		Body:       body,
	}
}

func requestError(err error) *MicrogenError {
	return &MicrogenError{Kind: KindRequest, Err: err}
}

func serializationError(err error) *MicrogenError {
	return &MicrogenError{Kind: KindSerialization, Err: err}
}

func websocketError(msg string, cause error) *MicrogenError {
	return &MicrogenError{Kind: KindWebSocket, Message: msg, Err: cause}
}

func invalidArgument(msg string) *MicrogenError {
	return &MicrogenError{Kind: KindInvalidArgument, Message: msg}
}
