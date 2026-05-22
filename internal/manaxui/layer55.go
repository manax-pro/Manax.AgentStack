package manaxui

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"

	"manax/agent-stack/internal/people"
	"manax/agent-stack/internal/qualitygate"
)

// serveQualityTrustRootRegistryAPI persists, loads, or clears the local Ed25519 trust-root registry.
func (h Handler) serveQualityTrustRootRegistryAPI(writer http.ResponseWriter, request *http.Request) {
	path := h.qualityTrustRootRegistryPath()
	switch request.Method {
	case http.MethodGet:
		registry, err := qualitygate.LoadTrustRootRegistry(path)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		report := qualitygate.BuildTrustRootRegistryReport(registry.AsInput())
		h.emit(request, "quality_trust_root_registry_load", http.StatusOK, "roots="+strconv.Itoa(len(registry.Roots)))
		writeJSON(writer, http.StatusOK, map[string]any{"trust_root_registry": registry, "trust_roots": report, "path": path})
	case http.MethodPost, http.MethodPut:
		var input qualitygate.TrustRootRegistryInput
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_trust_root_registry_json"})
			return
		}
		result, err := qualitygate.SaveTrustRootRegistry(path, input)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "quality_trust_root_registry_save", http.StatusOK, "roots="+strconv.Itoa(len(result.Registry.Roots)))
		writeJSON(writer, http.StatusOK, map[string]any{"trust_root_registry": result.Registry, "trust_roots": result.Report, "path": result.Path})
	case http.MethodDelete:
		if err := qualitygate.DeleteTrustRootRegistry(path); err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "quality_trust_root_registry_delete", http.StatusOK, "path="+path)
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": true, "path": path})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// qualityTrustRootRegistryPath returns the private default registry path under the configured runtime log directory.
func (h Handler) qualityTrustRootRegistryPath() string {
	base := h.cfg.Runtime.LogDir
	if base == "" {
		base = filepath.Dir(h.cfg.Audit.LogFile)
	}
	if base == "." || base == "" {
		base = filepath.Join(".", ".manax")
	}
	return filepath.Join(base, "quality-trust-roots.json")
}

// providerDispatchUpdateFromResult converts a provideractions dispatch result into a people-store history update.
func providerDispatchUpdateFromResult(actionID string, status string, statusCode int, endpointHost string, errText string) people.ProviderActionDispatchUpdate {
	return people.ProviderActionDispatchUpdate{ActionID: actionID, Status: status, StatusCode: statusCode, EndpointHost: endpointHost, Error: errText}
}
