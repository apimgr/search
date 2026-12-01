package swagger

// This file contains reusable OpenAPI schema and response helpers. Canonical
// route declarations live in the API and server route providers.

func healthResponseSchema() *Schema {
	return &Schema{Type: "object", Properties: map[string]Schema{
		"project": {Type: "object", Properties: map[string]Schema{
			"name": {Type: "string"}, "tagline": {Type: "string"}, "description": {Type: "string"},
		}},
		"status":          {Type: "string", Example: "healthy"},
		"pending_restart": {Type: "boolean"},
		"restart_reason":  {Type: "array", Items: &Schema{Type: "string"}},
		"version":         {Type: "string", Example: "1.0.0"}, "go_version": {Type: "string"},
		"build":  {Type: "object", Properties: map[string]Schema{"commit": {Type: "string"}, "date": {Type: "string"}}},
		"uptime": {Type: "string"}, "mode": {Type: "string"},
		"db_type": {Type: "string", Example: "sqlite"}, "db_locality": {Type: "string", Example: "local"},
		"timestamp": {Type: "string"},
		"features": {Type: "object", Properties: map[string]Schema{
			"tor":   {Type: "object", Properties: map[string]Schema{"enabled": {Type: "boolean"}, "running": {Type: "boolean"}, "state": {Type: "string"}, "status": {Type: "string"}, "hostname": {Type: "string"}}},
			"i2p":   {Type: "object", Properties: map[string]Schema{"enabled": {Type: "boolean"}, "running": {Type: "boolean"}, "state": {Type: "string"}, "status": {Type: "string"}, "hostname": {Type: "string"}, "provider": {Type: "string"}}},
			"geoip": {Type: "string", Example: "active"},
			"cache": {Type: "object", Properties: map[string]Schema{"fallback": {Type: "boolean"}}},
		}},
		"checks": {Type: "object", Properties: map[string]Schema{
			"database": {Type: "string"}, "cache": {Type: "string"}, "disk": {Type: "string"},
			"scheduler": {Type: "string"}, "tor": {Type: "string"}, "i2p": {Type: "string"},
		}},
		"stats": {Type: "object", Properties: map[string]Schema{
			"requests_total": {Type: "integer"}, "requests_24h": {Type: "integer"}, "active_connections": {Type: "integer"},
		}},
	}}
}

// errorResponse builds an error response documented with the AI.md PART 14
// canonical error envelope.
func errorResponse(description string) OpenAPIResponse {
	return OpenAPIResponse{
		Description: description,
		Content: map[string]MediaType{
			"application/json": {Schema: &Schema{
				Type: "object",
				Properties: map[string]Schema{
					"ok":      {Type: "boolean", Example: false},
					"error":   {Type: "string", Example: "BAD_REQUEST"},
					"message": {Type: "string", Example: "Human readable message"},
					"details": {Type: "object"},
				},
			}},
		},
	}
}

// operatorSecurity returns the security requirement for operator-token routes.
func operatorSecurity() []map[string][]string {
	return []map[string][]string{{"operatorToken": {}}}
}

func ownerSecurity() []map[string][]string { return []map[string][]string{{"ownerBearer": {}}} }

// generateComponents generates reusable component schemas
func generateComponents() Components {
	return Components{
		SecuritySchemes: map[string]SecurityScheme{
			"operatorToken": {
				Type:         "http",
				Scheme:       "bearer",
				BearerFormat: "opaque",
				Description:  "Operator bearer token (AI.md PART 11)",
			},
			"ownerBearer":  {Type: "http", Scheme: "bearer", BearerFormat: "opaque", Description: "Primary anonymous owner bearer token"},
			"bearerToken":  {Type: "http", Scheme: "bearer", BearerFormat: "opaque", Description: "Valid owner or linked bearer token"},
			"serviceToken": {Type: "http", Scheme: "bearer", BearerFormat: "opaque", Description: "Per-service bearer token"},
		},
		Schemas: map[string]Schema{
			"SearchResult": {
				Type: "object",
				Properties: map[string]Schema{
					"title":     {Type: "string"},
					"url":       {Type: "string"},
					"content":   {Type: "string"},
					"engine":    {Type: "string"},
					"score":     {Type: "number"},
					"image_url": {Type: "string"},
					"thumbnail": {Type: "string"},
					"published": {Type: "string"},
				},
			},
			"HealthResponse": *healthResponseSchema(),
		},
	}
}
