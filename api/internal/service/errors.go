package service

// Error distinguishes user-facing validation and authorization failures from
// internal errors, which must never be returned verbatim to a client.
type Error struct {
	Kind    ErrorKind
	Message string
}

type ErrorKind uint8

const (
	Invalid ErrorKind = iota + 1
	Unauthorized
	Forbidden
	NotFound
	Conflict
	ServiceUnavailable
)

func (err *Error) Error() string { return err.Message }

func invalidResource(message string) error {
	return &Error{Kind: Invalid, Message: message}
}

func resourceConflict(message string) error {
	return &Error{Kind: Conflict, Message: message}
}

func resourceForbidden(message string) error {
	return &Error{Kind: Forbidden, Message: message}
}
