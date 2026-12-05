# Basket Bliss — Backend (Go + Firestore)

API REST para los flujos v1 de la arquitectura:

| # | Flujo | Endpoint | Quién |
|---|---|---|---|
| 1 | Registrar la tienda (onboarding) | `POST /api/merchants` · `GET /api/merchants/{merchantId}` | usuario sin rol → queda merchant |
| 2 | Registrar ancheta (y sus productos) | `POST /api/merchants/{merchantId}/products` · `POST /api/merchants/{merchantId}/anchetas` | merchant |
| 3 | Invitar customer | `POST /api/merchants/{merchantId}/invitations` · `POST /api/invitations/{token}/accept` | merchant invita · usuario acepta → queda customer |
| 4 | Ver anchetas en venta | `GET /api/merchants/{merchantId}/anchetas` (incluye `available` y `sold`) | merchant y sus customers |
| 5 | Comprar ancheta | `POST /api/merchants/{merchantId}/customers/{customerId}/orders` | el propio customer |
| 5b | Pagar la orden en Mercado Pago | `POST .../customers/{customerId}/orders/{orderId}/checkout` · `POST /api/webhooks/mercadopago` | el propio customer · Mercado Pago avisa |
| 6 | Gestionar órdenes (estado manual) | `GET /api/merchants/{merchantId}/orders` · `PATCH /api/merchants/{merchantId}/orders/{orderId}` | solo el merchant |

Portada de la Tienda (solo el merchant): `PATCH /api/merchants/{merchantId}` (eslogan y
WhatsApp), `PUT|DELETE /api/merchants/{merchantId}/branding/{logo|cover}` (logo y foto de
portada) y `PATCH /api/merchants/{merchantId}/anchetas/{anchetaId}` (ocasiones de la ancheta).

También: `GET .../products`, `GET .../customers`, `GET .../customers/{customerId}/orders`
(el customer ve sus compras y su estado, sin poder cambiarlo),
`GET /api/me` (usuario y rol de la sesión) y `GET /api/health`.

**Autenticación y roles:** todo `/api/` salvo `/api/health` y el webhook de Mercado Pago (protegido por su firma) exige un ID token de Firebase Auth en
`Authorization: Bearer <token>` (el front lo envía solo). El backend lo verifica con el
Firebase Admin SDK usando las mismas credenciales ADC; el project ID por defecto es
`GCP_PROJECT_ID` (se cambia con `FIREBASE_PROJECT_ID`).

El rol vive en los custom claims del token (`role`, `merchantId`) y solo lo asigna el backend:
al registrar la tienda (merchant, con `merchantId` = uid) o al aceptar una invitación (customer).
La política de acceso está en un solo lugar, `internal/platform/authn/policy.go`: cada merchant
solo ve lo suyo y cada customer solo las anchetas de su tienda y sus propias órdenes (403 si no).

Las invitaciones son de un solo uso y vencen en 7 días; en Firestore solo se guarda el hash
del token (`invitations/{sha256}`). En Swagger UI, usa **Authorize** y pega un token para probar.

**Órdenes:** la compra crea la orden en `pending_payment` con el stock ya descontado. Cuando
Mercado Pago aprueba el pago, pasa sola a `paid`; si se pagó por otro medio, el merchant la marca
a mano. De ahí en adelante el merchant la mueve a mano por este flujo:

```
pending_payment → paid → in_progress → in_transit → delivered
Pendiente de pago  Pagada  En progreso   En camino    Entregada
```

`PATCH .../orders/{orderId}` con `{"status": "paid"}` avanza un paso o regresa uno (para corregir
un error); saltar pasos responde 409. Pedir el estado en que ya está no cambia nada, así un doble
clic no avanza dos pasos. Si una orden trae un estado fuera del flujo (por ejemplo, editado a mano
en Firestore), se puede llevar a cualquiera. Cada cambio queda en `history` con su fecha.

**Pagos (Mercado Pago Checkout Pro, con el [SDK oficial de Go](https://github.com/mercadopago/sdk-go)):**

1. Después de comprar, el front llama `POST .../orders/{orderId}/checkout`. El backend crea una
   preferencia de pago con la ancheta, la cantidad, el precio en COP y
   `external_reference = "{merchantId}/{orderId}"`, y responde `{"url": "<init_point>"}`.
2. El front lleva al customer a esa URL. Paga en Mercado Pago (tarjeta, PSE, efectivo) y vuelve a
   `/c/shop?pago=aprobado|pendiente|rechazado`.
3. Mercado Pago avisa a `POST /api/webhooks/mercadopago`, el webhook configurado en *Tus
   integraciones → Webhooks* (evento *Pagos*). El aviso no lleva token de Firebase y pasa dos
   controles:
   - **Firma:** `x-signature` es un HMAC-SHA256 de `data.id`, `x-request-id` y `ts` con la clave
     secreta de los webhooks (`MP_WEBHOOK_SECRET`), validado con `webhook.ValidateSignature` del
     SDK. Si no cuadra, o si no hay clave configurada, responde 401 y no hace nada más. Solo se
     usa el `data.id` firmado.
   - **Consulta del pago:** igual no le cree al aviso. Consulta el pago con el access token y solo
     si está `approved`, apunta a una orden existente y es por su `total` en COP, pasa la orden
     de `pending_payment` a `paid` y guarda `paymentId`. Si la orden ya no está en
     `pending_payment` no hace nada: Mercado Pago repite los avisos, y un aviso tardío no debe
     regresar una orden que ya avanzó.

   Las preferencias no llevan `notification_url`, a propósito. Mercado Pago solo documenta la
   firma para el webhook del panel, y una `notification_url` en la preferencia tendría prioridad
   sobre él. Tampoco se aplica una tolerancia por `ts`: la documentación lo muestra en segundos y
   en milisegundos, los reintentos llegan horas después, y repetir un aviso firmado no hace daño.

Si el customer cierra la pestaña, en "Mis compras" tiene **Pagar** para las órdenes pendientes
(cada clic crea una preferencia nueva para la misma orden). Sin `MP_ACCESS_TOKEN`, `checkout`
responde 409 y todo sigue a mano, como antes. Todos los pagos llegan a la cuenta de Mercado Pago
dueña del token. Reembolsos y contracargos se manejan a mano en el panel de Mercado Pago.

## Estructura

Sigue [Organizing a Go module](https://go.dev/doc/modules/layout) para un servicio:

```
cmd/api/main.go          punto de entrada: config, Firestore, dependencias y HTTP
cmd/migrate-orders/      migración de una vez: órdenes al modelo nuevo (ver abajo)
internal/
  merchants/             handler.go · service.go · repository.go · model.go
  products/
  anchetas/
  customers/             se crean al aceptar una invitación (ID = uid)
  invitations/           invitación de un solo uso; aceptar es una transacción de Firestore
  orders/                la compra y cada cambio de estado son transacciones de Firestore
  platform/
    config/              variables de entorno
    database/            cliente Firestore + rutas de colecciones
    apperr/              errores de negocio (400/401/404/409)
    authn/               ID token de Firebase, roles (custom claims) y política de acceso
    mercadopago/         Checkout Pro con el SDK oficial: preferencia, consulta del pago, aviso
    photo/               validación de fotos (JPG/PNG/WebP, 5 MB) y la interfaz del bucket
    web/                 JSON, errores HTTP, log de peticiones
```

La especificación OpenAPI 3.1 de todos los endpoints, con esquemas y ejemplos, está en
[`docs/openapi.yaml`](docs/openapi.yaml).

Con la API levantada, abre [http://localhost:8080/docs](http://localhost:8080/docs) para verla
en Swagger UI. La interfaz carga sus recursos desde un CDN, por lo que el navegador necesita
acceso a internet.

Modelo en Firestore:

```
merchants/{merchantId}         { name, email, tagline?, whatsapp?, logo?, cover?, createdAt }
  products/{productId}          { name, stock }
  anchetas/{anchetaId}          { name, description, price, items[{productId, productName, quantity}],
                                  occasions?, images[] }
  customers/{customerId}        { name, email }
  orders/{orderId}              { customerId, customerName, customerEmail, anchetaId, anchetaName,
                                  quantity, unitPrice, total, status, giftMessage?, paymentId?,
                                  history[{status, at}],
                                  createdAt, updatedAt }   paymentId: pago de Mercado Pago que la pagó
```

Las órdenes cuelgan del merchant, no del customer: el merchant las lista todas con una sola
consulta y las de un customer se filtran por `customerId`. Las dos consultas usan los índices
automáticos de Firestore, sin índices compuestos. El nombre y el email del customer se copian en
la orden al comprar, igual que el nombre de la ancheta.

Antes las órdenes vivían en `customers/{customerId}/orders`. Para moverlas al modelo nuevo:

```powershell
go run ./cmd/migrate-orders          # muestra qué movería, sin escribir
go run ./cmd/migrate-orders -apply   # las mueve; se puede repetir sin duplicar
```

`available` de una ancheta = mínimo de `stock / cantidad` entre sus productos. `sold` = suma de
`quantity` de sus órdenes ya pagadas (Pagada en adelante); se calcula al listar con una consulta
por `status` que solo lee `anchetaId` y `quantity`, y si falla la lista sale igual, con `sold` en 0.
Las ocasiones son claves fijas (`cumpleanos`, `amor-amistad`, `dia-madre`, `dia-padre`, `navidad`,
`aniversario`, `agradecimiento`) que el front muestra como filtros; la lista vive en
`anchetas.Occasions` y en `shared/lib/occasions.js` del front. Comprar descuenta
`cantidad × unidades` del stock de cada producto dentro de una transacción, así que dos compras
simultáneas no pueden vender el mismo stock.

## Ejecutar en local

Requiere Go 1.26 (si tienes uno anterior, `go` descarga la toolchain solo), Google Cloud CLI,
acceso al proyecto de GCP y una base de datos de Firestore habilitada. La API local se conecta
directamente a Firestore en GCP mediante Application Default Credentials (ADC).

Primero copia la plantilla y revisa los valores para que coincidan con tu proyecto de GCP:

```powershell
Copy-Item .env.example .env
```

Luego autentícate una vez con ADC e inicia la API:

```powershell
gcloud.cmd auth application-default login
go run ./cmd/api
```

La aplicación carga automáticamente `.env` desde la raíz del repo. Copia `.env.example` a
`.env` y coloca allí el ID del proyecto y de la base de datos. El archivo `.env` está ignorado
por Git. Las variables ya definidas en el proceso tienen prioridad sobre las del archivo.

`gcloud.cmd` evita el bloqueo de ejecución de scripts de PowerShell cuando `gcloud` intenta
invocar `gcloud.ps1`. Si no se encuentra en el PATH, ejecuta el `.cmd` usando la ruta de
instalación de Google Cloud CLI.

| Variable | Default | |
|---|---|---|
| `PORT` | `8080` | |
| `HOST` | (todas las interfaces) | `127.0.0.1` en local evita el aviso del firewall de Windows |
| `GCP_PROJECT_ID` | se detecta de las credenciales | |
| `FIRESTORE_DATABASE_ID` | `(default)` | |
| `IMAGES_BUCKET` | (vacío) | Bucket de fotos de anchetas, logo y portada; vacío = la API no acepta fotos |
| `IMAGES_DIR` | (vacío) | Solo desarrollo: carpeta local para las fotos si no hay `IMAGES_BUCKET` |
| `MP_ACCESS_TOKEN` | (vacío) | Access token de Mercado Pago; vacío = no se cobra en línea. Es secreto: solo en `.env` o Secret Manager |
| `MP_WEBHOOK_SECRET` | (vacío) | Clave secreta de los webhooks de Mercado Pago; vacía = el webhook rechaza todo (401). Es secreta |
| `PUBLIC_URL` | (vacío) | URL del sitio, obligatoria con `MP_ACCESS_TOKEN`: URLs de regreso del checkout |

```powershell
go test ./...
```

**Probar pagos en local:** usa el access token de prueba (*Tus integraciones → Credenciales de
prueba*), paga con una tarjeta de prueba (en la documentación de Checkout Pro de Mercado Pago
Colombia) y entra a Mercado Pago con un usuario de prueba comprador. Mercado Pago no llega a
localhost: el pago funciona, pero la orden no pasa sola a Pagada (márcala a mano). Para probar el
webhook, apunta la URL de *modo de prueba* del panel a un túnel https hacia la API y pon la clave
secreta en `MP_WEBHOOK_SECRET`.

## Deploy

Flujo de ramas: rama de feature → `main` (integración) → `production` (despliegue). Un push a
`production` ejecuta [`.github/workflows/backend-deploy.yml`](.github/workflows/backend-deploy.yml):

1. `go vet ./...` y `go test ./...`. Si fallan, no despliega.
2. Se autentica en GCP con Workload Identity Federation (sin llaves JSON ni secrets).
3. Construye la imagen ([`Dockerfile`](Dockerfile)), la etiqueta con el commit y `latest`, y la
   sube a Artifact Registry (`us-central1-docker.pkg.dev/basket-bliss-515621/containers/basket-bliss-backend`).
4. Despliega el servicio de Cloud Run `basket-bliss-backend` (`us-central1`) con la imagen del
   commit y comprueba `GET /api/health`.

El servicio corre con la cuenta `basket-bliss-backend@` (Firestore y roles de Firebase Auth) y
recibe `GCP_PROJECT_ID`, `FIRESTORE_DATABASE_ID`, `IMAGES_BUCKET` y `PUBLIC_URL`; Cloud Run define `PORT`.
`MP_ACCESS_TOKEN` y `MP_WEBHOOK_SECRET` salen de los secretos `mp-access-token` y
`mp-webhook-secret` de Secret Manager (`--set-secrets`). El deploy falla si a alguno le falta una
versión. Para cargarlos o cambiarlos:

```bash
printf '%s' 'APP_USR-...' | gcloud secrets versions add mp-access-token --data-file=- --project basket-bliss-515621
printf '%s' 'CLAVE...'    | gcloud secrets versions add mp-webhook-secret --data-file=- --project basket-bliss-515621
```

Un valor nuevo se usa en la siguiente revisión de Cloud Run: un deploy, *Run workflow* o
`gcloud run services update basket-bliss-backend --region us-central1 --revision-suffix <único>`.

En *Tus integraciones → Webhooks → Configurar notificaciones*, la URL de modo productivo es
`https://basket-bliss-backend-929680274923.us-central1.run.app/api/webhooks/mercadopago`, con el
evento *Pagos*. Es la URL de Cloud Run directa, sin pasar por Hosting, para que los encabezados
firmados lleguen sin intermediarios. Con *Simular notificación* del panel se comprueba la firma:
si cuadra, la API responde 200 (el pago simulado no existe y queda en el log como "sin
efecto"); si no, 401.

El servicio es público (`--allow-unauthenticated`) porque Firebase Hosting le reenvía `/api/**`
desde el frontend y Mercado Pago llama al webhook. La API se protege sola: el ID token de
Firebase en `/api/` y la firma en el webhook. Swagger UI queda en `<url de Cloud Run>/docs`.

- **Publicar**: `git push origin main:production`. Si el frontend depende del cambio, publica
  primero el backend.
- **Relanzar sin commits**: *Actions → Deploy to Cloud Run → Run workflow*, sobre `production`.
- **Revertir**: `git revert <commit>` en `main` y `git push origin main:production`, o en la
  consola de Cloud Run manda el tráfico a una revisión anterior.

La configuración inicial de GCP para los dos repos (APIs, Artifact Registry, cuentas de servicio,
Workload Identity y el secreto de Mercado Pago) se hace una sola vez con
[`scripts/setup-gcp.sh`](scripts/setup-gcp.sh).
