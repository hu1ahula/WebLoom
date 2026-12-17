package store

// Invalid carries only validation messages safe to return to the caller.
type Invalid string

func (e Invalid) Error() string { return string(e) }
