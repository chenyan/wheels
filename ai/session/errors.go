package session

import "errors"

var (
	ErrNotFound          = errors.New("session: not found")
	ErrVersionMismatch   = errors.New("session: schema version not supported")
	ErrCorruptData       = errors.New("session: corrupt or invalid data")
	ErrInvalidSession    = errors.New("session: invalid session (e.g. empty id)")
)
