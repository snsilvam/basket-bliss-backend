package orders

import (
	"context"
	"slices"
	"time"

	"cloud.google.com/go/firestore"

	"basket-bliss-backend/internal/anchetas"
	"basket-bliss-backend/internal/customers"
	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/database"
	"basket-bliss-backend/internal/products"
)

type Repository struct {
	db *firestore.Client
}

func NewRepository(db *firestore.Client) *Repository {
	return &Repository{db: db}
}

// Purchase hace la compra en una sola transacción: comprueba el stock de cada
// producto de la ancheta, lo descuenta y crea la orden. Si dos compras compiten
// por el mismo stock, Firestore reintenta la transacción y no hay sobreventa.
// in ya viene validado por el servicio.
func (r *Repository) Purchase(ctx context.Context, merchantID, customerID string, in CreateInput, now time.Time) (Order, error) {
	anchetaID, qty := in.AnchetaID, in.Quantity
	var order Order
	err := r.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// En una transacción de Firestore todas las lecturas van antes que las escrituras.
		csnap, err := tx.Get(database.Customers(r.db, merchantID).Doc(customerID))
		if err != nil {
			if database.IsNotFound(err) {
				return apperr.NotFound("el customer %q no existe", customerID)
			}
			return err
		}
		var c customers.Customer
		if err := csnap.DataTo(&c); err != nil {
			return err
		}

		snap, err := tx.Get(database.Anchetas(r.db, merchantID).Doc(anchetaID))
		if err != nil {
			if database.IsNotFound(err) {
				return apperr.NotFound("la ancheta %q no existe", anchetaID)
			}
			return err
		}
		var a anchetas.Ancheta
		if err := snap.DataTo(&a); err != nil {
			return err
		}
		if a.Status == anchetas.StatusDraft {
			return apperr.Conflict("la ancheta no está publicada y no se puede comprar")
		}

		refs := make([]*firestore.DocumentRef, len(a.Items))
		for i, it := range a.Items {
			refs[i] = database.Products(r.db, merchantID).Doc(it.ProductID)
		}
		snaps, err := tx.GetAll(refs)
		if err != nil {
			return err
		}

		newStock := make([]int, len(a.Items))
		for i, it := range a.Items {
			if !snaps[i].Exists() {
				return apperr.Conflict("el producto %q ya no existe", it.ProductName)
			}
			var p products.Product
			if err := snaps[i].DataTo(&p); err != nil {
				return err
			}
			need := it.Quantity * qty
			if p.Stock < need {
				return apperr.Conflict("no hay stock suficiente de %q: hay %d y se necesitan %d", p.Name, p.Stock, need)
			}
			newStock[i] = p.Stock - need
		}

		for i, ref := range refs {
			if err := tx.Update(ref, []firestore.Update{{Path: "stock", Value: newStock[i]}}); err != nil {
				return err
			}
		}

		ref := database.Orders(r.db, merchantID).NewDoc()
		order = Order{
			CustomerID:    customerID,
			CustomerName:  c.Name,
			CustomerEmail: c.Email,
			AnchetaID:     anchetaID,
			AnchetaName:   a.Name,
			Quantity:      qty,
			UnitPrice:     a.Price,
			Total:         a.Price * int64(qty),
			Status:        StatusPendingPayment,
			GiftMessage:   in.GiftMessage,
			History:       []StatusChange{{Status: StatusPendingPayment, At: now}},
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := tx.Create(ref, order); err != nil {
			return err
		}
		order.ID = ref.ID
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return order, nil
}

// Get devuelve una orden del merchant.
func (r *Repository) Get(ctx context.Context, merchantID, orderID string) (Order, error) {
	snap, err := database.Orders(r.db, merchantID).Doc(orderID).Get(ctx)
	if err != nil {
		if database.IsNotFound(err) {
			return Order{}, apperr.NotFound("la orden %q no existe", orderID)
		}
		return Order{}, err
	}
	var o Order
	if err := snap.DataTo(&o); err != nil {
		return Order{}, err
	}
	o.ID = snap.Ref.ID
	return o, nil
}

// MarkPaid pasa la orden a paid por un pago en línea y guarda el ID del pago, en una
// transacción. fits recibe la orden y decide si el pago le corresponde; si responde false,
// no escribe nada.
func (r *Repository) MarkPaid(ctx context.Context, merchantID, orderID, paymentID string, now time.Time, fits func(Order) (bool, error)) error {
	return r.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := database.Orders(r.db, merchantID).Doc(orderID)
		snap, err := tx.Get(ref)
		if err != nil {
			if database.IsNotFound(err) {
				return apperr.NotFound("la orden %q no existe", orderID)
			}
			return err
		}
		var o Order
		if err := snap.DataTo(&o); err != nil {
			return err
		}
		o.ID = ref.ID
		if ok, err := fits(o); !ok || err != nil {
			return err
		}
		return tx.Update(ref, []firestore.Update{
			{Path: "status", Value: StatusPaid},
			{Path: "paymentId", Value: paymentID},
			{Path: "updatedAt", Value: now},
			{Path: "history", Value: append(o.History, StatusChange{Status: StatusPaid, At: now})},
		})
	})
}

// SoldByAncheta suma, por ancheta, las unidades de las órdenes ya pagadas. Lee solo los dos
// campos que necesita; el filtro por status usa el índice automático de un campo.
func (r *Repository) SoldByAncheta(ctx context.Context, merchantID string) (map[string]int, error) {
	docs, err := database.Orders(r.db, merchantID).
		Where("status", "in", PaidStatuses).
		Select("anchetaId", "quantity").
		Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	sold := make(map[string]int)
	for _, d := range docs {
		var o struct {
			AnchetaID string `firestore:"anchetaId"`
			Quantity  int    `firestore:"quantity"`
		}
		if err := d.DataTo(&o); err != nil {
			return nil, err
		}
		sold[o.AnchetaID] += o.Quantity
	}
	return sold, nil
}

// List devuelve todas las órdenes del merchant, de la más reciente a la más antigua.
func (r *Repository) List(ctx context.Context, merchantID string) ([]Order, error) {
	return r.query(ctx, database.Orders(r.db, merchantID).OrderBy("createdAt", firestore.Desc))
}

// ListByCustomer filtra por customer y ordena en memoria: un customer tiene pocas órdenes
// y así la consulta usa el índice automático de customerId, sin índice compuesto.
func (r *Repository) ListByCustomer(ctx context.Context, merchantID, customerID string) ([]Order, error) {
	list, err := r.query(ctx, database.Orders(r.db, merchantID).Where("customerId", "==", customerID))
	if err != nil {
		return nil, err
	}
	slices.SortFunc(list, func(a, b Order) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return list, nil
}

// UpdateStatus cambia el estado de la orden en una transacción y lo agrega al historial.
// check recibe el estado actual y el pedido, y decide si el cambio es válido. Si la orden
// ya está en ese estado, la devuelve sin escribir nada.
func (r *Repository) UpdateStatus(ctx context.Context, merchantID, orderID, status string, now time.Time, check func(from, to string) error) (Order, error) {
	var order Order
	err := r.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := database.Orders(r.db, merchantID).Doc(orderID)
		snap, err := tx.Get(ref)
		if err != nil {
			if database.IsNotFound(err) {
				return apperr.NotFound("la orden %q no existe", orderID)
			}
			return err
		}
		if err := snap.DataTo(&order); err != nil {
			return err
		}
		order.ID = ref.ID

		if order.Status == status {
			return nil
		}
		if err := check(order.Status, status); err != nil {
			return err
		}

		order.Status = status
		order.UpdatedAt = now
		order.History = append(order.History, StatusChange{Status: status, At: now})
		return tx.Update(ref, []firestore.Update{
			{Path: "status", Value: order.Status},
			{Path: "updatedAt", Value: order.UpdatedAt},
			{Path: "history", Value: order.History},
		})
	})
	if err != nil {
		return Order{}, err
	}
	return order, nil
}

func (r *Repository) query(ctx context.Context, q firestore.Query) ([]Order, error) {
	docs, err := q.Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	out := make([]Order, 0, len(docs))
	for _, d := range docs {
		var o Order
		if err := d.DataTo(&o); err != nil {
			return nil, err
		}
		o.ID = d.Ref.ID
		out = append(out, o)
	}
	return out, nil
}
