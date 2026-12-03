package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"hook-repair/db"
	"hook-repair/models"
)

func (s *shop) getPurchaseOrder(t *testing.T, id string) models.PurchaseOrder {
	t.Helper()
	r := s.app.do(s.Admin, http.MethodGet, s.path("/purchase-orders/"+id), nil)
	expect(t, "leer orden de compra", r, http.StatusOK)
	var order models.PurchaseOrder
	r.decode(t, &order)
	return order
}

func (s *shop) newPurchaseOrder(t *testing.T, products ...models.PurchaseOrderProduct) models.PurchaseOrder {
	t.Helper()
	supplier := s.create(t, "/suppliers", map[string]any{
		"name": "Prov " + unique(), "phone1": "6621234567", "email": "p" + unique() + "@ejemplo.com",
	})
	id := s.create(t, "/purchase-orders", models.PurchaseOrderRequest{SupplierID: supplier, Products: products})
	return s.getPurchaseOrder(t, id)
}

func assertProductInventory(t *testing.T, productID string, wantStock, wantMovements int) {
	t.Helper()
	var stock, movements int
	err := db.DB.QueryRow(`SELECT p.in_stock,
		(SELECT COUNT(*) FROM inventory_movements m WHERE m.product_id = p.id)
		FROM products p WHERE p.id = ?`, productID).Scan(&stock, &movements)
	if err != nil {
		t.Fatal(err)
	}
	if stock != wantStock || movements != wantMovements {
		t.Errorf("producto %s: stock=%d, movimientos=%d; se esperaba %d y %d", productID, stock, movements, wantStock, wantMovements)
	}
}

func TestPurchaseOrderReceiptOnlyReceivesListedLines(t *testing.T) {
	s := newShop(t)
	serialized := s.newProduct(t, map[string]any{"isSerialized": true})
	regular := s.newProduct(t, nil)
	order := s.newPurchaseOrder(t,
		models.PurchaseOrderProduct{ProductID: serialized, Quantity: 2},
		models.PurchaseOrderProduct{ProductID: regular, Quantity: 10})
	lines := make(map[string]string)
	for _, l := range order.Lines {
		lines[l.ProductID] = l.ID
	}
	receive := func(in ...map[string]any) resp {
		return s.app.do(s.Admin, http.MethodPost, s.path("/goods-receipts"), map[string]any{"purchaseOrderId": order.ID, "lines": in})
	}

	expect(t, "arreglo vacío", receive([]map[string]any{}...), http.StatusBadRequest)
	expect(t, "renglón serializado en cero y el otro omitido",
		receive(map[string]any{"purchaseOrderLineId": lines[serialized], "receivedQuantity": 0}), http.StatusBadRequest)
	if got := s.getPurchaseOrder(t, order.ID); got.Status != models.POPending {
		t.Errorf("la orden sigue pendiente tras una recepción de cero unidades: %+v", got)
	}
	assertProductInventory(t, serialized, 0, 0)
	assertProductInventory(t, regular, 0, 0)

	r := receive(map[string]any{
		"purchaseOrderLineId": lines[serialized], "receivedQuantity": 1, "serials": []string{"PARCIAL-" + unique()},
	})
	expect(t, "recepción parcial con renglón omitido", r, http.StatusCreated)
	var created struct{ ID string }
	r.decode(t, &created)
	r = s.app.do(s.Admin, http.MethodGet, s.path("/goods-receipts/"+created.ID), nil)
	expect(t, "leer recepción parcial", r, http.StatusOK)
	var receipt models.GoodsReceipt
	r.decode(t, &receipt)
	if receipt.PurchaseOrderStatus != models.POReceivedPartially || len(receipt.Lines) != 1 ||
		receipt.Lines[0].ProductID != serialized || receipt.Lines[0].ReceivedQuantity != 1 {
		t.Fatalf("recepción parcial inesperada: %s", r)
	}
	pending := make(map[string]int)
	for _, l := range s.getPurchaseOrder(t, order.ID).Lines {
		pending[l.ProductID] = l.PendingQuantity
	}
	if pending[serialized] != 1 || pending[regular] != 10 {
		t.Errorf("pendientes tras la recepción parcial: %v", pending)
	}
	s.serialStock(t, serialized, 1)
	assertProductInventory(t, serialized, 1, 1)
	assertProductInventory(t, regular, 0, 0)

	r = receive(
		map[string]any{"purchaseOrderLineId": lines[serialized], "receivedQuantity": 1, "serials": []string{"RESTO-" + unique()}},
		map[string]any{"purchaseOrderLineId": lines[regular]},
	)
	expect(t, "recepción del resto de una orden mixta", r, http.StatusCreated)
	if got := s.getPurchaseOrder(t, order.ID); got.Status != models.POReceived {
		t.Errorf("se esperaba una orden recibida: %+v", got)
	}
	s.serialStock(t, serialized, 2)
	assertProductInventory(t, regular, 10, 1)
}

func TestPurchaseOrderBlocksDeletingProductAndSupplierWhileOpen(t *testing.T) {
	s := newShop(t)
	product := s.newProduct(t, nil)
	order := s.newPurchaseOrder(t, models.PurchaseOrderProduct{ProductID: product, Quantity: 2})
	productPath := s.path("/products/" + product)
	supplierPath := s.path("/suppliers/" + order.SupplierID)
	expectBlocked := func(t *testing.T) {
		t.Helper()
		for _, path := range []string{productPath, supplierPath} {
			r := s.app.do(s.Admin, http.MethodDelete, path, nil)
			expect(t, "baja con orden abierta "+path, r, http.StatusConflict)
			if !strings.Contains(r.String(), fmt.Sprintf("orden de compra abierta #%d", order.PurchaseOrderNumber)) {
				t.Errorf("el conflicto debería indicar la orden abierta: %s", r)
			}
			expect(t, "el registro sigue disponible "+path, s.app.do(s.Admin, http.MethodGet, path, nil), http.StatusOK)
		}
	}
	t.Run("Pending", expectBlocked)

	expect(t, "recibir parcialmente", s.app.do(s.Admin, http.MethodPost, s.path("/goods-receipts"), map[string]any{
		"purchaseOrderId": order.ID,
		"lines":           []map[string]any{{"purchaseOrderLineId": order.Lines[0].ID, "receivedQuantity": 1}},
	}), http.StatusCreated)
	t.Run("ReceivedPartially", expectBlocked)

	expect(t, "recibir todo el resto", s.app.do(s.Admin, http.MethodPost, s.path("/goods-receipts"), map[string]any{
		"purchaseOrderId": order.ID, "lines": nil,
	}), http.StatusCreated)
	expect(t, "eliminar producto tras cerrar la orden", s.app.do(s.Admin, http.MethodDelete, productPath, nil), http.StatusOK)
	expect(t, "eliminar proveedor tras cerrar la orden", s.app.do(s.Admin, http.MethodDelete, supplierPath, nil), http.StatusOK)
}

func TestPurchaseOrderReceiptRejectsLegacyDeletedProduct(t *testing.T) {
	s := newShop(t)
	deleted := s.newProduct(t, nil)
	regular := s.newProduct(t, nil)
	order := s.newPurchaseOrder(t,
		models.PurchaseOrderProduct{ProductID: deleted, Quantity: 1},
		models.PurchaseOrderProduct{ProductID: regular, Quantity: 1})
	// Simula una baja hecha antes de que se bloquearan las bajas con órdenes abiertas.
	if _, err := db.DB.Exec(`UPDATE products SET deleted_at = UTC_TIMESTAMP(), active = 0 WHERE id = ?`, deleted); err != nil {
		t.Fatal(err)
	}
	lines := []map[string]any{}
	for _, l := range order.Lines {
		if l.ProductID == regular {
			lines = append(lines, map[string]any{"purchaseOrderLineId": l.ID, "receivedQuantity": 1})
		}
	}
	for _, bodyLines := range []any{nil, lines} {
		r := s.app.do(s.Admin, http.MethodPost, s.path("/goods-receipts"), map[string]any{"purchaseOrderId": order.ID, "lines": bodyLines})
		expect(t, "rechazar una orden con producto eliminado", r, http.StatusConflict)
		if !strings.Contains(r.String(), "producto #"+deleted) {
			t.Errorf("el conflicto debería indicar el producto eliminado: %s", r)
		}
	}
	assertProductInventory(t, deleted, 0, 0)
	assertProductInventory(t, regular, 0, 0)
	if got := s.getPurchaseOrder(t, order.ID); got.Status != models.POPending {
		t.Errorf("la orden debe seguir pendiente: %+v", got)
	}
	var receipts int
	if err := db.DB.QueryRow(`SELECT COUNT(*) FROM goods_receipts WHERE purchase_order_id = ?`, order.ID).Scan(&receipts); err != nil {
		t.Fatal(err)
	}
	if receipts != 0 {
		t.Errorf("se registraron %d recepciones tras el rechazo", receipts)
	}
}

func TestPurchaseOrderReceiptMovementUsesVisibleOrderNumber(t *testing.T) {
	s := newShop(t)
	product := s.newProduct(t, nil)
	order := s.newPurchaseOrder(t, models.PurchaseOrderProduct{ProductID: product, Quantity: 1})
	// Los IDs deben ser canónicos (KAN-156): con ceros a la izquierda se rechazan.
	r := s.app.do(s.Admin, http.MethodPost, s.path("/goods-receipts"), map[string]any{"purchaseOrderId": "000" + order.ID})
	expect(t, "recibir usando un ID con ceros a la izquierda", r, http.StatusBadRequest)
	r = s.app.do(s.Admin, http.MethodPost, s.path("/goods-receipts"), map[string]any{"purchaseOrderId": order.ID})
	expect(t, "recibir usando el ID canónico", r, http.StatusCreated)

	var movementID string
	err := db.DB.QueryRow(`SELECT id FROM inventory_movements WHERE organization_id = ? AND product_id = ?`,
		s.OrgID, product).Scan(&movementID)
	if err != nil {
		t.Fatal(err)
	}
	r = s.app.do(s.Admin, http.MethodGet, s.path("/inventory/movements/"+movementID), nil)
	expect(t, "consultar movimiento de la recepción", r, http.StatusOK)
	var movement models.Movement
	r.decode(t, &movement)
	want := fmt.Sprintf("Recepción de orden de compra #%d", order.PurchaseOrderNumber)
	if movement.Reason == nil || *movement.Reason != want {
		t.Errorf("motivo esperado %q: %s", want, r)
	}
}
