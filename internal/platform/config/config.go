// Package config lee la configuración del servicio desde variables de entorno.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Host       string // vacío = todas las interfaces (lo que espera Cloud Run)
	Port       string
	ProjectID  string // vacío = se detecta desde las credenciales (ADC)
	DatabaseID string
	// FirebaseProjectID es el proyecto de Firebase Auth que emite los tokens.
	// Por defecto es el mismo GCP_PROJECT_ID.
	FirebaseProjectID string
	// ImagesBucket es el bucket de Cloud Storage de las fotos de anchetas.
	// Vacío = la API arranca pero no acepta fotos.
	ImagesBucket string
	// ImagesDir es una carpeta local para las fotos, solo para desarrollo.
	// Se usa si ImagesBucket está vacío.
	ImagesDir string
}

// LoadDotEnv reads KEY=VALUE pairs from a local .env file. Existing process
// environment variables take precedence over values in the file.
func LoadDotEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("abriendo archivo de entorno %q: %w", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return fmt.Errorf("formato inválido en %s, línea %d: se esperaba KEY=VALUE", path, lineNumber)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return fmt.Errorf("configurando variable %q: %w", key, err)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("leyendo archivo de entorno %q: %w", path, err)
	}
	return nil
}

func Load() Config {
	return Config{
		Host:              os.Getenv("HOST"),
		Port:              getenv("PORT", "8080"),
		ProjectID:         os.Getenv("GCP_PROJECT_ID"),
		DatabaseID:        getenv("FIRESTORE_DATABASE_ID", "(default)"),
		FirebaseProjectID: getenv("FIREBASE_PROJECT_ID", os.Getenv("GCP_PROJECT_ID")),
		ImagesBucket:      os.Getenv("IMAGES_BUCKET"),
		ImagesDir:         os.Getenv("IMAGES_DIR"),
	}
}

func (c Config) Addr() string { return c.Host + ":" + c.Port }

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
