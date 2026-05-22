// Package knowledgegraph builds a local, reviewable knowledge-graph workspace over facts,
// entities, relationships, source edits, projection baselines, and Kuzu-backed query views.
//
// The package separates ingestion, source-fact review, graph projection, guided search,
// layout, and CI/baseline gates so that user-visible graph changes remain explainable and
// reversible. Edges may carry confidence, weight, provenance, and review status; graph UI
// callers should prefer guided/no-code search helpers before exposing raw query syntax to
// non-expert operators.
package knowledgegraph
