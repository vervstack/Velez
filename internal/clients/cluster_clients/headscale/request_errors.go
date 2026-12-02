package headscale

// RequestError reports an HTTP exchange that failed before receiving a response.
type RequestError struct {
	err error
}

func (e *RequestError) Error() string { return e.err.Error() }

//nolint:gocritic // Unwrap exposes the original cause.
func (e *RequestError) Unwrap() error { return e.err }

// StatusError retains the HTTP status code from an unsuccessful probe.
type StatusError struct {
	Code int
	err  error
}

func (e *StatusError) Error() string { return e.err.Error() }

//nolint:gocritic // Unwrap exposes the original cause.
func (e *StatusError) Unwrap() error { return e.err }
