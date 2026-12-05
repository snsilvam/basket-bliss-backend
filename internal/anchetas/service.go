package anchetas

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"cloud.google.com/go/firestore"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/products"
)

type productLister interface {
	List(ctx context.Context, merchantID string) ([]products.Product, error)
}

// SoldCounter dice cuántas unidades de cada ancheta están en órdenes ya pagadas. Lo
// implementa orders.Repository; se declara aquí para no importar orders (que importa anchetas).
type SoldCounter interface {
	SoldByAncheta(ctx context.Context, merchantID string) (map[string]int, error)
}

type Service struct {
	repo     *Repository
	products productLister
	images   ImageStore  // nil si no hay bucket configurado: no se pueden subir fotos
	sold     SoldCounter // nil: Sold queda en cero
}

func NewService(repo *Repository, products productLister, images ImageStore, sold SoldCounter) *Service {
	return &Service{repo: repo, products: products, images: images, sold: sold}
}

// Create es el flujo 2: registrar una ancheta con productos que ya existen.
func (s *Service) Create(ctx context.Context, merchantID string, in CreateInput) (Ancheta, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Ancheta{}, apperr.Invalid("el nombre de la ancheta es obligatorio")
	}
	if in.Price <= 0 {
		return Ancheta{}, apperr.Invalid("el precio debe ser mayor que cero")
	}
	if len(in.Items) == 0 {
		return Ancheta{}, apperr.Invalid("la ancheta debe tener al menos un producto")
	}
	occasions, err := normalizeOccasions(in.Occasions)
	if err != nil {
		return Ancheta{}, err
	}
	status := in.Status
	if status == "" {
		status = StatusPublished
	}
	if !validStatus(status) {
		return Ancheta{}, apperr.Invalid("estado inválido; usa published o draft")
	}

	stock, names, err := s.stockByProduct(ctx, merchantID)
	if err != nil {
		return Ancheta{}, err
	}

	items := make([]Item, 0, len(in.Items))
	seen := make(map[string]bool, len(in.Items))
	for _, it := range in.Items {
		productName, ok := names[it.ProductID]
		if !ok {
			return Ancheta{}, apperr.Invalid("el producto %q no existe", it.ProductID)
		}
		if seen[it.ProductID] {
			return Ancheta{}, apperr.Invalid("el producto %q está repetido", productName)
		}
		if it.Quantity < 1 {
			return Ancheta{}, apperr.Invalid("la cantidad de %q debe ser al menos 1", productName)
		}
		seen[it.ProductID] = true
		items = append(items, Item{ProductID: it.ProductID, ProductName: productName, Quantity: it.Quantity})
	}

	a, err := s.repo.Create(ctx, merchantID, Ancheta{
		Name:        name,
		Description: strings.TrimSpace(in.Description),
		Price:       in.Price,
		Status:      status,
		Items:       items,
		Occasions:   occasions,
		CreatedAt:   time.Now().UTC(),
	})
	if err != nil {
		return Ancheta{}, err
	}
	a.Available = available(a.Items, stock)
	s.withImageURLs(merchantID, &a)
	return a, nil
}

// Update cambia las ocasiones y/o el estado de una ancheta ya registrada y la devuelve como la lista.
func (s *Service) Update(ctx context.Context, merchantID, anchetaID string, in UpdateInput) (Ancheta, error) {
	var updates []firestore.Update
	if in.Occasions != nil {
		occasions, err := normalizeOccasions(*in.Occasions)
		if err != nil {
			return Ancheta{}, err
		}
		updates = append(updates, firestore.Update{Path: "occasions", Value: occasions})
	}
	if in.Status != nil {
		if !validStatus(*in.Status) {
			return Ancheta{}, apperr.Invalid("estado inválido; usa published o draft")
		}
		updates = append(updates, firestore.Update{Path: "status", Value: *in.Status})
	}
	if len(updates) == 0 {
		return Ancheta{}, apperr.Invalid("no hay nada que cambiar: envía occasions o status")
	}
	if err := s.repo.Update(ctx, merchantID, anchetaID, updates); err != nil {
		return Ancheta{}, err
	}
	a, err := s.repo.Get(ctx, merchantID, anchetaID)
	if err != nil {
		return Ancheta{}, err
	}
	list := []Ancheta{a}
	if err := s.decorate(ctx, merchantID, list); err != nil {
		return Ancheta{}, err
	}
	return list[0], nil
}

// List es el flujo 4: ver las anchetas en venta con su disponibilidad actual.
func (s *Service) List(ctx context.Context, merchantID string) ([]Ancheta, error) {
	list, err := s.repo.List(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	if err := s.decorate(ctx, merchantID, list); err != nil {
		return nil, err
	}
	return list, nil
}

// Delete elimina la ancheta y sus fotos registradas. Las fotos se borran primero
// para conservar la ancheta si el bucket no está disponible; la operación es
// reintentable porque Delete del Store es idempotente.
func (s *Service) Delete(ctx context.Context, merchantID, anchetaID string) error {
	a, err := s.repo.Get(ctx, merchantID, anchetaID)
	if err != nil {
		return err
	}
	if s.images != nil {
		for _, imageID := range a.ImageIDs {
			if err := s.images.Delete(ctx, imageObject(merchantID, anchetaID, imageID)); err != nil {
				return err
			}
		}
	}
	return s.repo.Delete(ctx, merchantID, anchetaID)
}

// decorate llena lo que se calcula al responder: disponibilidad, vendidas y URLs de las fotos.
func (s *Service) decorate(ctx context.Context, merchantID string, list []Ancheta) error {
	stock, _, err := s.stockByProduct(ctx, merchantID)
	if err != nil {
		return err
	}
	sold := s.soldByAncheta(ctx, merchantID)
	for i := range list {
		// Las anchetas sin ocasiones no tienen el campo en Firestore; en el JSON van como [] y no null.
		if list[i].Occasions == nil {
			list[i].Occasions = []string{}
		}
		list[i].Available = available(list[i].Items, stock)
		list[i].Sold = sold[list[i].ID]
		s.withImageURLs(merchantID, &list[i])
	}
	return nil
}

// soldByAncheta no hace fallar la lista: sin el conteo, la Tienda solo no muestra "vendidas".
func (s *Service) soldByAncheta(ctx context.Context, merchantID string) map[string]int {
	if s.sold == nil {
		return nil
	}
	sold, err := s.sold.SoldByAncheta(ctx, merchantID)
	if err != nil {
		slog.Warn("no se pudieron contar las anchetas vendidas", "merchantId", merchantID, "err", err)
		return nil
	}
	return sold
}

func (s *Service) stockByProduct(ctx context.Context, merchantID string) (stock map[string]int, names map[string]string, err error) {
	prods, err := s.products.List(ctx, merchantID)
	if err != nil {
		return nil, nil, err
	}
	stock = make(map[string]int, len(prods))
	names = make(map[string]string, len(prods))
	for _, p := range prods {
		stock[p.ID] = p.Stock
		names[p.ID] = p.Name
	}
	return stock, names, nil
}

// normalizeOccasions valida las claves, quita repetidas y las deja en el orden de Occasions.
func normalizeOccasions(in []string) ([]string, error) {
	want := make(map[string]bool, len(in))
	for _, o := range in {
		o = strings.TrimSpace(o)
		if !slices.Contains(Occasions, o) {
			return nil, apperr.Invalid("ocasión desconocida %q; usa una de: %s", o, strings.Join(Occasions, ", "))
		}
		want[o] = true
	}
	out := make([]string, 0, len(want))
	for _, o := range Occasions {
		if want[o] {
			out = append(out, o)
		}
	}
	return out, nil
}

// available devuelve cuántas anchetas completas alcanzan con el stock: el mínimo de stock/cantidad.
func available(items []Item, stock map[string]int) int {
	if len(items) == 0 {
		return 0
	}
	n := -1
	for _, it := range items {
		if it.Quantity <= 0 {
			continue
		}
		c := stock[it.ProductID] / it.Quantity
		if n == -1 || c < n {
			n = c
		}
	}
	if n < 0 {
		return 0
	}
	return n
}

func validStatus(status string) bool {
	return status == StatusPublished || status == StatusDraft
}
