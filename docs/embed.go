// Package docs contiene la especificación OpenAPI incluida en el servidor.
package docs

import "embed"

// OpenAPI expone los archivos de documentación embebidos en el binario.
//
//go:embed openapi.yaml
var OpenAPI embed.FS
