// Punto de entrada: carga la configuración, conecta Firestore, arma las dependencias y arranca el HTTP.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"basket-bliss-backend/docs"
	"basket-bliss-backend/internal/anchetas"
	"basket-bliss-backend/internal/customers"
	"basket-bliss-backend/internal/invitations"
	"basket-bliss-backend/internal/merchants"
	meta_messages "basket-bliss-backend/internal/meta_messages"
	"basket-bliss-backend/internal/orders"
	"basket-bliss-backend/internal/platform/authn"
	"basket-bliss-backend/internal/platform/bucket"
	"basket-bliss-backend/internal/platform/config"
	"basket-bliss-backend/internal/platform/database"
	"basket-bliss-backend/internal/platform/mercadopago"
	"basket-bliss-backend/internal/platform/web"
	"basket-bliss-backend/internal/products"
)

func main() {
	if err := run(); err != nil {
		slog.Error("el servidor terminó con error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := config.LoadDotEnv(".env"); err != nil {
		return fmt.Errorf("cargando configuración local: %w", err)
	}
	cfg := config.Load()

	db, err := database.Connect(ctx, cfg.ProjectID, cfg.DatabaseID)
	if err != nil {
		return fmt.Errorf("conectando a Firestore: %w", err)
	}
	defer db.Close()

	firebaseAuth, err := authn.NewFirebase(ctx, cfg.FirebaseProjectID)
	if err != nil {
		return err
	}

	// Fotos de anchetas y de la tienda (logo y portada): bucket de Cloud Storage en producción, carpeta local en desarrollo.
	var images anchetas.ImageStore
	var localImages *bucket.Dir
	switch {
	case cfg.ImagesBucket != "":
		b, err := bucket.New(ctx, cfg.ImagesBucket)
		if err != nil {
			return fmt.Errorf("conectando a Cloud Storage: %w", err)
		}
		defer b.Close()
		images = b
	case cfg.ImagesDir != "":
		d, err := bucket.NewDir(cfg.ImagesDir)
		if err != nil {
			return fmt.Errorf("preparando la carpeta de fotos: %w", err)
		}
		images, localImages = d, d
	default:
		slog.Warn("IMAGES_BUCKET e IMAGES_DIR vacíos: no se podrán subir fotos de anchetas")
	}

	// Pagos en línea con Mercado Pago (Checkout Pro). Sin token, el merchant marca los pagos a mano.
	var payments orders.Payments
	if cfg.MercadoPagoToken != "" {
		if cfg.PublicURL == "" {
			return errors.New("MP_ACCESS_TOKEN necesita PUBLIC_URL (la URL del sitio) para las URLs de regreso y el webhook")
		}
		mp, err := mercadopago.New(cfg.MercadoPagoToken, cfg.PublicURL)
		if err != nil {
			return fmt.Errorf("configurando Mercado Pago: %w", err)
		}
		payments = mp
	} else {
		slog.Warn("MP_ACCESS_TOKEN vacío: no se cobra en línea; el merchant marca las órdenes pagadas a mano")
	}

	roles := authn.NewRoles(firebaseAuth)
	merchantSvc := merchants.NewService(merchants.NewRepository(db), roles, images)
	productSvc := products.NewService(products.NewRepository(db), merchantSvc)
	// Las órdenes pagadas dan el conteo de "vendidas" de cada ancheta.
	anchetaSvc := anchetas.NewService(anchetas.NewRepository(db), productSvc, images, orders.NewRepository(db))
	customerSvc := customers.NewService(customers.NewRepository(db))
	invitationSvc := invitations.NewService(invitations.NewRepository(db), roles)
	orderSvc := orders.NewService(orders.NewRepository(db), payments)
	orderHandler := orders.NewHandler(orderSvc)
	metaMessagesHandler := meta_messages.NewHandler(
		meta_messages.NewRepository(db),
		cfg.MetaAppSecret,
		cfg.MetaVerifyToken,
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		web.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	// Avisos de pago de Mercado Pago: sin token de Firebase, así que van fuera de authn.Require.
	// El handler no le cree al aviso; consulta el pago en Mercado Pago (ver orders.PaymentWebhook).
	mux.HandleFunc("POST "+mercadopago.WebhookPath, orderHandler.PaymentWebhook)
	// Webhook de Meta: no usa Firebase Auth; valida el challenge y X-Hub-Signature-256.
	mux.HandleFunc("GET /api/webhooks/meta", metaMessagesHandler.Verify)
	mux.HandleFunc("POST /api/webhooks/meta", metaMessagesHandler.Receive)
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /docs/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(swaggerUIHTML))
	})
	mux.HandleFunc("GET /docs/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		spec, err := docs.OpenAPI.ReadFile("openapi.yaml")
		if err != nil {
			http.Error(w, "no se pudo leer la especificación OpenAPI", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(spec)
	})

	// Todo /api/ (salvo /api/health) exige sesión de Firebase (Require) y pasa por la
	// política de acceso por rol (Authorize, en internal/platform/authn/policy.go).
	api := http.NewServeMux()
	api.HandleFunc("GET /api/me", authn.Me)
	merchants.NewHandler(merchantSvc).Register(api)
	products.NewHandler(productSvc).Register(api)
	anchetas.NewHandler(anchetaSvc).Register(api)
	customers.NewHandler(customerSvc).Register(api)
	orderHandler.Register(api)
	invitations.NewHandler(invitationSvc).Register(api)
	mux.Handle("/api/", authn.Require(firebaseAuth, authn.Authorize(api)))
	if localImages != nil {
		// Público, como el bucket: las URLs de las fotos se abren sin token.
		mux.Handle("GET "+bucket.URLPrefix, localImages)
	}

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           web.LogRequests(web.RejectEncodedSlashes(mux)),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("API escuchando",
			"addr", cfg.Addr(),
			"project", cfg.ProjectID,
			"database", cfg.DatabaseID,
			"firebaseProject", cfg.FirebaseProjectID,
			"imagesBucket", cfg.ImagesBucket,
			"imagesDir", cfg.ImagesDir,
			"mercadoPago", cfg.MercadoPagoToken != "",
			"publicURL", cfg.PublicURL,
			"emulator", os.Getenv("FIRESTORE_EMULATOR_HOST"))
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}

	slog.Info("apagando el servidor")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

const swaggerUIHTML = `<!doctype html>
<html lang="es">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Basket Bliss API — Swagger UI</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = () => SwaggerUIBundle({
      url: "/docs/openapi.yaml",
      dom_id: "#swagger-ui",
      deepLinking: true
    });
  </script>
</body>
</html>`
