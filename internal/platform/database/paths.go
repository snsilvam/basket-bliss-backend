package database

import "cloud.google.com/go/firestore"

// Estructura en Firestore (sigue el modelo de datos de la arquitectura v1):
//
//	merchants/{merchantId}
//	merchants/{merchantId}/products/{productId}
//	merchants/{merchantId}/anchetas/{anchetaId}
//	merchants/{merchantId}/customers/{customerId}
//	merchants/{merchantId}/orders/{orderId}          con customerId como campo
//	invitations/{sha256 del token}
//
// Con Firebase Auth, merchantId es el uid del dueño y customerId es el uid del customer.
// Las órdenes cuelgan del merchant (no del customer) para que el merchant las liste todas
// con una sola consulta; las de un customer se filtran por customerId.

func Merchants(db *firestore.Client) *firestore.CollectionRef {
	return db.Collection("merchants")
}

func Products(db *firestore.Client, merchantID string) *firestore.CollectionRef {
	return Merchants(db).Doc(merchantID).Collection("products")
}

func Anchetas(db *firestore.Client, merchantID string) *firestore.CollectionRef {
	return Merchants(db).Doc(merchantID).Collection("anchetas")
}

func Customers(db *firestore.Client, merchantID string) *firestore.CollectionRef {
	return Merchants(db).Doc(merchantID).Collection("customers")
}

func Orders(db *firestore.Client, merchantID string) *firestore.CollectionRef {
	return Merchants(db).Doc(merchantID).Collection("orders")
}

func Invitations(db *firestore.Client) *firestore.CollectionRef {
	return db.Collection("invitations")
}

// MetaMessages guarda los mensajes entrantes de Facebook Page en la V1.
func MetaMessages(db *firestore.Client) *firestore.CollectionRef {
	return db.Collection("meta_messages")
}
