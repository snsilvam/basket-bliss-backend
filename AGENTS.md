# Guía para agentes

## Alcance del proyecto

- Este repositorio contiene el backend REST de Basket Bliss, implementado en Go.
- El punto de entrada está en `cmd/api`; el código de dominio vive en `internal/`.
- Firestore es la base de datos. En desarrollo local, la aplicación se conecta al proyecto de GCP configurado por el desarrollador.

## Configuración y secretos

- La configuración se lee desde variables de entorno; al iniciar, `cmd/api` carga además el archivo `.env` de la raíz si existe.
- Las variables del proceso tienen prioridad sobre los valores de `.env`.
- No agregues credenciales, secretos ni el `.env` real al repositorio. Usa `.env.example` solo con valores de ejemplo no sensibles.
- Para la conexión local a Firestore se requieren ADC y `GCP_PROJECT_ID`; `FIRESTORE_DATABASE_ID` es opcional y por defecto es `(default)`.

## Convenciones

- Mantén handlers HTTP, lógica de negocio, repositorios y configuración en sus capas existentes.
- Usa la biblioteca estándar para HTTP; incorpora dependencias externas solo cuando aporten una capacidad necesaria.
- Conserva los errores y mensajes de API en español, siguiendo los patrones ya establecidos.
- Para persistencia, reutiliza las rutas de colección centralizadas en `internal/platform/database`.

## Comprobaciones

- Ejecuta `go test ./...` cuando el usuario solicite pruebas o verificación, o cuando sea necesario para validar un cambio autorizado.
- No añadas nuevas dependencias sin revisar si la biblioteca estándar o las dependencias existentes ya resuelven la necesidad.
