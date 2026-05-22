// Package fileops contains small filesystem primitives used by configuration,
// installation, and deployment code when file writes must be predictable under
// process interruption.
//
// The package deliberately avoids a broad abstraction layer. It only exposes the
// write patterns that this launcher needs: atomic replacement for generated files
// and create-if-absent writes for operator-editable seed files that must not be
// overwritten after first install.
package fileops
