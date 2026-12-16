package openapi

import "github.com/bidirekt/bidirekt/internal/contracts/violation"

func swaggerUnsupported(source, version string) violation.Violation {
	return violation.Violation{ErrorCode: "openapi.swagger_unsupported", Path: "swagger", Source: source, Details: map[string]any{"version": version}}
}

func versionUnsupported(source, version string) violation.Violation {
	return violation.Violation{ErrorCode: "openapi.version_unsupported", Path: "openapi", Source: source, Details: map[string]any{"version": version}}
}

func documentDuplicate(source, first string) violation.Violation {
	return violation.Violation{ErrorCode: "openapi.document_duplicate", Source: source, Details: map[string]any{"declaredIn": first}}
}

func providesRestConflict(source, openapi string) violation.Violation {
	return violation.Violation{ErrorCode: "openapi.provides_rest_conflict", Path: "provides;rest", Source: source, Details: map[string]any{"openapi": openapi}}
}

func refExternal(source, location, ref string) violation.Violation {
	return violation.Violation{ErrorCode: "openapi.ref_external", Path: location, Source: source, Details: map[string]any{"ref": ref}}
}

func refUnresolved(source, location, ref string) violation.Violation {
	return violation.Violation{ErrorCode: "openapi.ref_unresolved", Path: location, Source: source, Details: map[string]any{"ref": ref}}
}

func endpointSegment(source, endpoint, segment string) violation.Violation {
	return violation.Violation{
		ErrorCode: "openapi.endpoint_segment",
		Path:      "paths;" + endpoint,
		Source:    source,
		Details:   map[string]any{"endpoint": endpoint, "segment": segment},
	}
}

func allOfConflict(source, location, property string, types []string) violation.Violation {
	return violation.Violation{
		ErrorCode: "openapi.allof_conflict",
		Path:      location,
		Source:    source,
		Details:   map[string]any{"property": property, "types": types},
	}
}
