// Package api expõe o contrato OpenAPI embutido no binário (5.19).
package api

import _ "embed"

// Spec é o contrato OpenAPI 3.0 servido em GET /openapi.yaml.
//
//go:embed openapi.yaml
var Spec []byte
