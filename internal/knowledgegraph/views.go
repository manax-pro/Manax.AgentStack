package knowledgegraph

import (
	"errors"
	"sort"
	"strings"
	"time"
)

// SaveView inserts or updates one graph view preset in the current workspace.
func (s *Store) SaveView(view SavedView) (SavedView, error) {
	if s == nil {
		return SavedView{}, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SavedView{}, err
	}
	stored := normalizeSavedView(view)
	if stored.ID == "" {
		stored.ID = stableID("view", stored.Name, time.Now().UTC().Format(time.RFC3339Nano))
	}
	now := time.Now().UTC()
	if stored.CreatedAt.IsZero() {
		stored.CreatedAt = now
	}
	stored.UpdatedAt = now
	matched := false
	for index := range workspace.SavedViews {
		if workspace.SavedViews[index].ID == stored.ID {
			stored.CreatedAt = workspace.SavedViews[index].CreatedAt
			workspace.SavedViews[index] = stored
			matched = true
			break
		}
	}
	if !matched {
		workspace.SavedViews = append(workspace.SavedViews, stored)
	}
	workspace.SavedViews = normalizeSavedViews(workspace.SavedViews)
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return SavedView{}, err
	}
	return stored, nil
}

// DeleteView removes one graph view preset by identifier.
func (s *Store) DeleteView(id string) (bool, error) {
	if s == nil {
		return false, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return false, err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return false, errors.New("view id is required")
	}
	kept := workspace.SavedViews[:0]
	deleted := false
	for _, view := range workspace.SavedViews {
		if view.ID == id {
			deleted = true
			continue
		}
		kept = append(kept, view)
	}
	if !deleted {
		return false, nil
	}
	workspace.SavedViews = kept
	workspace.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(workspace); err != nil {
		return false, err
	}
	return true, nil
}

// SavedViews returns a deterministic copy of the saved graph view presets.
func (s *Store) SavedViews() ([]SavedView, error) {
	if s == nil {
		return nil, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	return normalizeSavedViews(workspace.SavedViews), nil
}

func normalizeSavedViews(views []SavedView) []SavedView {
	result := make([]SavedView, 0, len(views))
	seen := map[string]struct{}{}
	for _, view := range views {
		view = normalizeSavedView(view)
		if view.ID == "" && view.Name == "" {
			continue
		}
		if view.ID == "" {
			view.ID = stableID("view", view.Name)
		}
		if _, ok := seen[view.ID]; ok {
			continue
		}
		seen[view.ID] = struct{}{}
		result = append(result, view)
	}
	sort.SliceStable(result, func(left int, right int) bool {
		if result[left].Name == result[right].Name {
			return result[left].ID < result[right].ID
		}
		return result[left].Name < result[right].Name
	})
	return result
}

func normalizeSavedView(view SavedView) SavedView {
	view.ID = strings.TrimSpace(view.ID)
	view.Name = boundedLabel(view.Name)
	view.Query = normalizeSearchQuery(view.Query)
	view.MinWeight = clamp01(view.MinWeight)
	view.NodePositions = normalizeCanvasPositions(view.NodePositions)
	view.EdgeVisibility = normalizeEdgeVisibility(view.EdgeVisibility)
	view.LockedNodeIDs = normalizeSavedNodeIDs(view.LockedNodeIDs)
	view.ClusterAssignments = normalizeClusterAssignments(view.ClusterAssignments)
	collapsed := make([]string, 0, len(view.CollapsedKinds))
	for _, kind := range view.CollapsedKinds {
		collapsed = appendUnique(collapsed, normalizeToken(kind))
	}
	sort.Strings(collapsed)
	view.CollapsedKinds = collapsed
	return view
}

func normalizeCanvasPositions(positions map[string]CanvasPoint) map[string]CanvasPoint {
	if len(positions) == 0 {
		return nil
	}
	result := make(map[string]CanvasPoint, len(positions))
	for id, point := range positions {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		result[id] = CanvasPoint{X: clampFloat(point.X, -100000, 100000), Y: clampFloat(point.Y, -100000, 100000)}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func normalizeEdgeVisibility(values map[string]bool) map[string]bool {
	if len(values) == 0 {
		return nil
	}
	result := make(map[string]bool, len(values))
	for predicate, visible := range values {
		predicate = normalizeToken(predicate)
		if predicate != "" {
			result[predicate] = visible
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func normalizeSavedNodeIDs(values []string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func normalizeClusterAssignments(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	result := make(map[string]string, len(values))
	for id, cluster := range values {
		id = strings.TrimSpace(id)
		cluster = boundedLabel(cluster)
		if id != "" && cluster != "" {
			result[id] = cluster
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
