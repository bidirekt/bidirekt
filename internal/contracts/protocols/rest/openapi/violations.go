package openapi

import (
	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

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
	root := contract.NewResourcePath("")
	location := root.Append("provides", "rest")

	return violation.Violation{ErrorCode: "openapi.provides_rest_conflict", Path: location.String(), Source: source, Details: map[string]any{"openapi": openapi}}
}

func refExternal(source string, location contract.ResourcePath, ref string) violation.Violation {
	return violation.Violation{ErrorCode: "openapi.ref_external", Path: location.String(), Source: source, Details: map[string]any{"ref": ref}}
}

func refUnresolved(source string, location contract.ResourcePath, ref string) violation.Violation {
	return violation.Violation{ErrorCode: "openapi.ref_unresolved", Path: location.String(), Source: source, Details: map[string]any{"ref": ref}}
}

func endpointSegment(source, endpoint, segment string) violation.Violation {
	paths := contract.NewResourcePath("paths")
	location := paths.Append(endpoint)

	return violation.Violation{
		ErrorCode: "openapi.endpoint_segment",
		Path:      location.String(),
		Source:    source,
		Details:   map[string]any{"endpoint": endpoint, "segment": segment},
	}
}

func allOfConflict(source string, location contract.ResourcePath, property string, types []string) violation.Violation {
	return violation.Violation{
		ErrorCode: "openapi.allof_conflict",
		Path:      location.String(),
		Source:    source,
		Details:   map[string]any{"property": property, "types": types},
	}
}
