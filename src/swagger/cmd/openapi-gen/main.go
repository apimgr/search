package main

import (
	"flag"
	"log"
	"os"

	"github.com/apimgr/search/src/api"
	"github.com/apimgr/search/src/config"
	"github.com/apimgr/search/src/server"
	"github.com/apimgr/search/src/swagger"
)

func main() {
	output := flag.String("output", "src/swagger/openapi.json", "path for the generated OpenAPI JSON artifact")
	flag.Parse()

	routes := append(api.CanonicalRouteDefinitions(), server.CanonicalServerRouteDefinitions()...)
	data, err := swagger.GenerateJSON(config.DefaultServerConfig(), "https://generated.invalid", routes)
	if err != nil {
		log.Fatalf("generate OpenAPI spec: %v", err)
	}
	if err := os.WriteFile(*output, data, 0o644); err != nil {
		log.Fatalf("write OpenAPI spec %q: %v", *output, err)
	}
}
