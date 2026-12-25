package flate

// maxNumLit is the size of the literal/length alphabet (from inflate.go).
const maxNumLit = 286

// InternalError reports an error in the compressor itself.
type InternalError string

func (e InternalError) Error() string { return "flate: internal error: " + string(e) }
