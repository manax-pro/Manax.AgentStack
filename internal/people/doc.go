// Package people stores and reviews non-secret personal-memory facts, relationships,
// provider-action handoffs, and governance metadata for the Manax/Hermes control plane.
//
// The package is intentionally operator-correctable: extracted claims are not treated as
// ground truth until they pass review, merge, confidence, and privacy controls. It exposes
// CRUD-style surfaces for people, contacts, facts, skills, relationships, calendar/action
// handoffs, and provenance audits while avoiding raw credential storage or hidden provider
// execution. Higher-level UI pages should present these records as editable local memory,
// not as irreversible automated profiling.
package people
