#!/usr/bin/env bash
# Configuración inicial de GCP para los pipelines de Basket Bliss (backend y frontend).
# Se corre una sola vez, con una cuenta owner del proyecto (gcloud auth login).
# Es idempotente: lo que ya existe se deja como está, así que se puede volver a correr.
#
#   bash scripts/setup-gcp.sh
#
# Crea:
#   - APIs: Cloud Run, Artifact Registry, IAM y Workload Identity Federation.
#   - Artifact Registry "containers" (Docker, us-central1) para la imagen del backend.
#   - basket-bliss-backend@       cuenta con la que corre la API (Firestore + Firebase Auth).
#   - Bucket de fotos de anchetas (lectura pública; solo la API escribe).
#   - Secretos mp-access-token y mp-webhook-secret (Secret Manager) que solo lee la API.
#     Los valores se cargan a mano.
#   - github-actions-cloud-run@   la usa el pipeline del backend para desplegar en Cloud Run.
#   - github-actions-frontend@    la usa el pipeline del frontend para publicar en Firebase Hosting.
#   - Pool "github-pool" con un provider por repo. Solo la rama production de cada repo
#     puede autenticarse: no hay llaves JSON ni secrets en GitHub.
set -euo pipefail

PROJECT_ID=basket-bliss-515621
PROJECT_NUMBER=929680274923
REGION=us-central1
GITHUB_OWNER=snsilvam
BACKEND_REPO="$GITHUB_OWNER/basket-bliss-backend"
FRONTEND_REPO="$GITHUB_OWNER/basket-bliss-frontend"

AR_REPO=containers
POOL=github-pool
BACKEND_PROVIDER=github-provider
FRONTEND_PROVIDER=github-frontend-provider
POOL_NAME="projects/$PROJECT_NUMBER/locations/global/workloadIdentityPools/$POOL"

RUNTIME_SA="basket-bliss-backend@$PROJECT_ID.iam.gserviceaccount.com"
IMAGES_BUCKET="$PROJECT_ID-anchetas"
MP_SECRETS=(mp-access-token mp-webhook-secret)
BACKEND_DEPLOY_SA="github-actions-cloud-run@$PROJECT_ID.iam.gserviceaccount.com"
FRONTEND_DEPLOY_SA="github-actions-frontend@$PROJECT_ID.iam.gserviceaccount.com"

step() { printf '\n==> %s\n' "$*"; }

exists() { "$@" >/dev/null 2>&1; }

ensure_sa() {
  local email=$1 display=$2
  if exists gcloud iam service-accounts describe "$email" --project "$PROJECT_ID"; then
    echo "   ya existe $email"
  else
    gcloud iam service-accounts create "${email%%@*}" --display-name "$display" --project "$PROJECT_ID"
    # IAM tarda unos segundos en ver la cuenta nueva.
    sleep 15
  fi
}

grant_project() {
  local sa=$1 role=$2
  gcloud projects add-iam-policy-binding "$PROJECT_ID" \
    --member "serviceAccount:$sa" --role "$role" --condition None --quiet >/dev/null
  echo "   $sa → $role"
}

ensure_provider() {
  local provider=$1 repo=$2
  if exists gcloud iam workload-identity-pools providers describe "$provider" \
    --workload-identity-pool "$POOL" --location global --project "$PROJECT_ID"; then
    echo "   ya existe $provider"
  else
    gcloud iam workload-identity-pools providers create-oidc "$provider" \
      --workload-identity-pool "$POOL" --location global --project "$PROJECT_ID" \
      --display-name "GitHub ${repo#*/}" \
      --issuer-uri "https://token.actions.githubusercontent.com" \
      --attribute-mapping "google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.ref=assertion.ref" \
      --attribute-condition "assertion.repository == '$repo' && assertion.ref == 'refs/heads/production'"
  fi
}

allow_repo() {
  local sa=$1 repo=$2
  gcloud iam service-accounts add-iam-policy-binding "$sa" --project "$PROJECT_ID" \
    --role roles/iam.workloadIdentityUser \
    --member "principalSet://iam.googleapis.com/$POOL_NAME/attribute.repository/$repo" --quiet >/dev/null
  echo "   $repo puede usar $sa"
}

step "Activando APIs (puede tardar un par de minutos)"
gcloud services enable \
  run.googleapis.com \
  artifactregistry.googleapis.com \
  iam.googleapis.com \
  iamcredentials.googleapis.com \
  storage.googleapis.com \
  secretmanager.googleapis.com \
  sts.googleapis.com \
  firebasehosting.googleapis.com \
  --project "$PROJECT_ID"

step "Artifact Registry: $AR_REPO ($REGION)"
if exists gcloud artifacts repositories describe "$AR_REPO" --location "$REGION" --project "$PROJECT_ID"; then
  echo "   ya existe"
else
  gcloud artifacts repositories create "$AR_REPO" --repository-format docker \
    --location "$REGION" --description "Imágenes de Basket Bliss" --project "$PROJECT_ID"
fi

step "Cuenta de la API en Cloud Run"
ensure_sa "$RUNTIME_SA" "Basket Bliss API (Cloud Run)"
grant_project "$RUNTIME_SA" roles/datastore.user       # Firestore
grant_project "$RUNTIME_SA" roles/firebaseauth.admin   # custom claims (roles merchant/customer)

step "Bucket de fotos: gs://$IMAGES_BUCKET"
if exists gcloud storage buckets describe "gs://$IMAGES_BUCKET" --project "$PROJECT_ID"; then
  echo "   ya existe"
else
  gcloud storage buckets create "gs://$IMAGES_BUCKET" --project "$PROJECT_ID" \
    --location "$REGION" --uniform-bucket-level-access
fi
# Las fotos son de catálogo: cualquiera las lee por URL. Si la organización tiene
# "public access prevention", este paso falla y habría que servirlas con URLs firmadas.
gcloud storage buckets add-iam-policy-binding "gs://$IMAGES_BUCKET" \
  --member allUsers --role roles/storage.objectViewer --quiet >/dev/null
echo "   lectura pública"
gcloud storage buckets add-iam-policy-binding "gs://$IMAGES_BUCKET" \
  --member "serviceAccount:$RUNTIME_SA" --role roles/storage.objectAdmin --quiet >/dev/null
echo "   $RUNTIME_SA → roles/storage.objectAdmin (solo este bucket)"

for secret in "${MP_SECRETS[@]}"; do
  step "Secreto de Mercado Pago: $secret"
  if exists gcloud secrets describe "$secret" --project "$PROJECT_ID"; then
    echo "   ya existe"
  else
    gcloud secrets create "$secret" --replication-policy automatic --project "$PROJECT_ID"
  fi
  gcloud secrets add-iam-policy-binding "$secret" --project "$PROJECT_ID" \
    --member "serviceAccount:$RUNTIME_SA" --role roles/secretmanager.secretAccessor --quiet >/dev/null
  echo "   $RUNTIME_SA → roles/secretmanager.secretAccessor (solo este secreto)"
done

step "Cuenta de despliegue del backend"
ensure_sa "$BACKEND_DEPLOY_SA" "GitHub Actions: deploy backend"
grant_project "$BACKEND_DEPLOY_SA" roles/run.admin
grant_project "$BACKEND_DEPLOY_SA" roles/artifactregistry.writer
# Para desplegar el servicio con la cuenta de la API (--service-account).
gcloud iam service-accounts add-iam-policy-binding "$RUNTIME_SA" --project "$PROJECT_ID" \
  --member "serviceAccount:$BACKEND_DEPLOY_SA" --role roles/iam.serviceAccountUser --quiet >/dev/null
echo "   $BACKEND_DEPLOY_SA puede actuar como $RUNTIME_SA"

step "Cuenta de despliegue del frontend"
ensure_sa "$FRONTEND_DEPLOY_SA" "GitHub Actions: deploy frontend"
grant_project "$FRONTEND_DEPLOY_SA" roles/firebasehosting.admin
grant_project "$FRONTEND_DEPLOY_SA" roles/run.viewer                  # rewrite /api/** → Cloud Run
grant_project "$FRONTEND_DEPLOY_SA" roles/serviceusage.apiKeysViewer  # lo consulta firebase-tools

step "Workload Identity Federation (GitHub → GCP)"
if exists gcloud iam workload-identity-pools describe "$POOL" --location global --project "$PROJECT_ID"; then
  echo "   ya existe el pool $POOL"
else
  gcloud iam workload-identity-pools create "$POOL" --location global \
    --display-name "GitHub Actions" --project "$PROJECT_ID"
fi
ensure_provider "$BACKEND_PROVIDER" "$BACKEND_REPO"
ensure_provider "$FRONTEND_PROVIDER" "$FRONTEND_REPO"
allow_repo "$BACKEND_DEPLOY_SA" "$BACKEND_REPO"
allow_repo "$FRONTEND_DEPLOY_SA" "$FRONTEND_REPO"

step "Listo"
cat <<EOF
Valores que ya usan los workflows:
  backend  provider: $POOL_NAME/providers/$BACKEND_PROVIDER
           cuenta:   $BACKEND_DEPLOY_SA
  frontend provider: $POOL_NAME/providers/$FRONTEND_PROVIDER
           cuenta:   $FRONTEND_DEPLOY_SA

Antes del primer deploy con pagos, carga los valores de Mercado Pago (el deploy falla sin ellos):
  printf '%s' 'APP_USR-...' | gcloud secrets versions add mp-access-token --data-file=- --project $PROJECT_ID
  printf '%s' 'CLAVE...'    | gcloud secrets versions add mp-webhook-secret --data-file=- --project $PROJECT_ID
EOF
