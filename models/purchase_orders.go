package models

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"hook-repair/db"
)

// Estados de la orden y del pago (se guardan como texto).
const (
	POPending           = "Pending"
	POWaiting           = "Waiting"
	POInProgress        = "InProgress"
	POReceivedPartially = "ReceivedPartially"
	POReceived          = "Received"
	POInRma             = "InRma"
	POCanceled          = "Canceled"

	PaymentUnpaid = "Unpaid"
	PaymentPaid   = "Paid"
)

// PurchaseOrderLine — renglón de la orden.
type PurchaseOrderLine struct {
	ID          string  `json:"id"`
	ProductID   string  `json:"productId"`
	ProductName string  `json:"productName"`
	Quantity    int     `json:"quantity"`
	UnitCost    float64 `json:"unitCost"`
	Subtotal    float64 `json:"subtotal"`
	LineTotal   float64 `json:"lineTotal"` // alias de subtotal (lo usa el modal de detalle)
	// IsSerialized y PendingQuantity: el modal de recepción pide un IMEI por pieza pendiente (KAN-137).
	IsSerialized    bool `json:"isSerialized"`
	PendingQuantity int  `json:"pendingQuantity"`
}

// PurchaseOrder — tabla purchase_orders con proveedor, usuario y renglones.
// El número de la orden es su id.
type PurchaseOrder struct {
	ID                  string              `json:"id"`
	PurchaseOrderNumber int                 `json:"purchaseOrderNumber"`
	SupplierID          string              `json:"supplierId"`
	SupplierName        string              `json:"supplierName"`
	CreatedByUserID     string              `json:"createdByUserId"`
	UserName            string              `json:"userName"`
	CreatedAtUtc        time.Time           `json:"createdAtUtc"`
	Status              string              `json:"status"`
	PaymentStatus       string              `json:"paymentStatus"`
	Total               float64             `json:"total"`
	Lines               []PurchaseOrderLine `json:"lines"`
}

// PurchaseOrderProduct — producto pedido (el costo sale del producto).
type PurchaseOrderProduct struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

// PurchaseOrderRequest — nueva orden.
type PurchaseOrderRequest struct {
	SupplierID    string                 `json:"supplierId"`
	Products      []PurchaseOrderProduct `json:"products"`
	Status        string                 `json:"status"`        // opcional: Pending (default), Waiting, InProgress
	PaymentStatus string                 `json:"paymentStatus"` // opcional: Unpaid (default), Paid
}

// manualStatuses — estados que se eligen a mano. Recibido y Recibido
// parcialmente los pone la recepción de mercancía.
var manualStatuses = map[string]bool{POPending: true, POWaiting: true, POInProgress: true, POCanceled: true}

// poTransitions — cambios de estado válidos a mano (KAN-145). Cancelada y
// Recibida son estados finales: no tienen salida. Recibida parcialmente solo
// avanza con otra recepción de mercancía, y En RMA no se elige ni se deja a mano.
var poTransitions = map[string]map[string]bool{
	POPending:    {POWaiting: true, POInProgress: true, POCanceled: true},
	POWaiting:    {POPending: true, POInProgress: true, POCanceled: true},
	POInProgress: {POPending: true, POWaiting: true, POCanceled: true},
}

var paymentStatuses = map[string]bool{PaymentUnpaid: true, PaymentPaid: true}

// PurchaseOrderStatusRequest — cambiar estado y/o pago de una orden.
type PurchaseOrderStatusRequest struct {
	Status        string `json:"status"`
	PaymentStatus string `json:"paymentStatus"`
}

type purchaseOrderState struct {
	number  int
	status  string
	payment string
}

func lockPurchaseOrder(tx *sql.Tx, orgID, id string) (purchaseOrderState, error) {
	var order purchaseOrderState
	err := tx.QueryRow(`SELECT id, status, payment_status FROM purchase_orders
		WHERE organization_id = ? AND id = ? FOR UPDATE`, orgID, id).
		Scan(&order.number, &order.status, &order.payment)
	if errors.Is(err, sql.ErrNoRows) {
		return order, ErrNotFound
	}
	return order, err
}

func orderTarget(number int) string { return fmt.Sprintf("Orden de compra #%d", number) }

// UpdatePurchaseOrderStatus cambia el estado de la orden y/o el del pago.
func UpdatePurchaseOrderStatus(actor *SessionUser, orgID, id string, r PurchaseOrderStatusRequest) (*PurchaseOrder, error) {
	err := withTx(func(tx *sql.Tx) error {
		order, err := lockPurchaseOrder(tx, orgID, id)
		if err != nil {
			return err
		}
		status, payment := order.status, order.payment
		if r.Status != "" && r.Status != order.status {
			if !manualStatuses[r.Status] {
				return Invalid("Ese estado no se puede elegir a mano.")
			}
			switch order.status {
			case POCanceled:
				return Invalid("La orden ya está cancelada y no se puede cambiar.")
			case POReceived:
				return Invalid("La orden ya está recibida y no se puede cambiar.")
			case POReceivedPartially:
				return Invalid("La orden ya tiene mercancía recibida; su estado ya no se puede cambiar.")
			}
			if !poTransitions[order.status][r.Status] {
				return Invalid("Ese cambio de estado no es válido para esta orden.")
			}
			status = r.Status
		}
		if r.PaymentStatus != "" && r.PaymentStatus != order.payment {
			if status == POCanceled {
				return Invalid("No se puede cambiar el pago de una orden cancelada.")
			}
			if !paymentStatuses[r.PaymentStatus] {
				return Invalid("El estado del pago no es válido.")
			}
			payment = r.PaymentStatus
		}
		_, err = tx.Exec(`UPDATE purchase_orders SET status = ?, payment_status = ? WHERE organization_id = ? AND id = ?`,
			status, payment, orgID, order.number)
		if err != nil {
			return err
		}
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditUpdate, entity: auditPurchaseOrders, id: id, target: orderTarget(order.number),
			detail: auditDiff(map[string]any{"status": order.status, "paymentStatus": order.payment}, map[string]any{"status": status, "paymentStatus": payment})})
	})
	if err != nil {
		return nil, err
	}
	return GetPurchaseOrder(orgID, id)
}

const (
	poMaxProducts = 100
	poMaxQuantity = 100000
)

func (r *PurchaseOrderRequest) validate() error {
	if r.Status == "" {
		r.Status = POPending
	}
	if r.PaymentStatus == "" {
		r.PaymentStatus = PaymentUnpaid
	}
	if r.Status != POPending && r.Status != POWaiting && r.Status != POInProgress {
		return Invalid("Una orden nueva solo puede estar Pendiente, En espera o En progreso.")
	}
	if !paymentStatuses[r.PaymentStatus] {
		return Invalid("El estado del pago no es válido.")
	}
	if !IsID(r.SupplierID) {
		return Invalid("El proveedor es obligatorio.")
	}
	if len(r.Products) == 0 || len(r.Products) > poMaxProducts {
		return Invalid("La orden debe tener entre 1 y %d productos.", poMaxProducts)
	}
	seen := map[string]bool{}
	for _, p := range r.Products {
		if !IsID(p.ProductID) {
			return Invalid("Cada renglón debe tener un producto.")
		}
		if seen[p.ProductID] {
			return Invalid("La orden no puede repetir productos.")
		}
		seen[p.ProductID] = true
		if p.Quantity < 1 || p.Quantity > poMaxQuantity {
			return Invalid("La cantidad debe estar entre 1 y %d.", poMaxQuantity)
		}
	}
	return nil
}

const poColumns = `po.id, po.supplier_id, COALESCE(s.name, ''), po.created_by, COALESCE(u.name, ''),
	       po.created_at, po.status, po.payment_status, po.total`
const poFrom = `purchase_orders po
	LEFT JOIN suppliers s ON s.id = po.supplier_id
	LEFT JOIN users u ON u.id = po.created_by`
const poSelect = "SELECT " + poColumns + " FROM " + poFrom

func scanPurchaseOrder(sc interface{ Scan(...any) error }) (*PurchaseOrder, error) {
	var o PurchaseOrder
	if err := sc.Scan(&o.PurchaseOrderNumber, &o.SupplierID, &o.SupplierName, &o.CreatedByUserID, &o.UserName,
		&o.CreatedAtUtc, &o.Status, &o.PaymentStatus, &o.Total); err != nil {
		return nil, err
	}
	o.ID = strconv.Itoa(o.PurchaseOrderNumber)
	o.Lines = []PurchaseOrderLine{}
	return &o, nil
}

// fillPurchaseOrderLines carga los renglones de varias órdenes en una consulta.
func fillPurchaseOrderLines(list []*PurchaseOrder) error {
	if len(list) == 0 {
		return nil
	}
	byID := map[string]*PurchaseOrder{}
	ids := make([]string, 0, len(list))
	for _, o := range list {
		byID[o.ID] = o
		ids = append(ids, o.ID)
	}
	rows, err := db.DB.Query(`SELECT l.purchase_order_id, l.id, l.product_id, COALESCE(p.name, ''), l.quantity, l.unit_cost,
		       COALESCE(p.is_serialized, 0),
		       l.quantity - COALESCE((SELECT SUM(g.received_quantity) FROM goods_receipt_lines g WHERE g.purchase_order_line_id = l.id), 0)
		FROM purchase_order_lines l LEFT JOIN products p ON p.id = l.product_id
		WHERE l.purchase_order_id IN (`+placeholders(len(ids))+`) ORDER BY p.name`, anySlice(ids)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var poID string
		var l PurchaseOrderLine
		if err := rows.Scan(&poID, &l.ID, &l.ProductID, &l.ProductName, &l.Quantity, &l.UnitCost, &l.IsSerialized, &l.PendingQuantity); err != nil {
			return err
		}
		sub := math.Round(float64(l.Quantity)*l.UnitCost*100) / 100
		l.Subtotal, l.LineTotal = sub, sub
		if o := byID[poID]; o != nil {
			o.Lines = append(o.Lines, l)
		}
	}
	return rows.Err()
}

func GetPurchaseOrders(orgID string, opts ListOptions) (Page[PurchaseOrder], error) {

	out, err := readPage(opts, listSource{
		columns: poColumns, from: poFrom,
		where:       "po.organization_id = ?",
		search:      likeColumns("CAST(po.id AS CHAR)", "s.name", "u.name"),
		sorts:       map[string]string{"id": "po.id", "date": "po.created_at", "supplierName": "COALESCE(s.name, '')", "user": "COALESCE(u.name, '')", "paymentStatus": "po.payment_status", "total": "po.total", "status": "po.status"},
		defaultSort: "-date", id: "po.id", active: "",
	}, scanPurchaseOrder, orgID)
	if err != nil {
		return out, err
	}
	return out, fillPurchaseOrderLines(itemPointers(out.Items))
}

// GetPurchaseOrder por id.
func GetPurchaseOrder(orgID, id string) (*PurchaseOrder, error) {
	o, err := scanPurchaseOrder(db.DB.QueryRow(poSelect+` WHERE po.organization_id = ? AND po.id = ?`, orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return o, fillPurchaseOrderLines([]*PurchaseOrder{o})
}

// CreatePurchaseOrder — crea la orden (por defecto Pendiente y Sin pagar); no mueve stock.
// El costo unitario de cada renglón es el costo actual del producto.
func CreatePurchaseOrder(actor *SessionUser, orgID string, r PurchaseOrderRequest) (*PurchaseOrder, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	var id string
	err := withTx(func(tx *sql.Tx) error {
		// Las bajas adquieren un bloqueo exclusivo antes de buscar órdenes abiertas.
		var supplierActive bool
		var supplier string
		err := tx.QueryRow(`SELECT active, name FROM suppliers
			WHERE organization_id = ? AND id = ? AND deleted_at IS NULL FOR SHARE`, orgID, r.SupplierID).
			Scan(&supplierActive, &supplier)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !supplierActive) {
			return Invalid("El proveedor no existe o está inactivo.")
		}
		if err != nil {
			return err
		}

		type line struct {
			productID string
			qty       int
			cost      float64
		}
		total := 0.0
		lines := make([]line, 0, len(r.Products))
		for _, p := range r.Products {
			var cost float64
			var active bool
			err := tx.QueryRow(`SELECT cost_price, active FROM products
				WHERE organization_id = ? AND id = ? AND deleted_at IS NULL FOR SHARE`, orgID, p.ProductID).
				Scan(&cost, &active)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
				return Invalid("El producto %s no existe o está inactivo.", p.ProductID)
			}
			if err != nil {
				return err
			}
			lines = append(lines, line{p.ProductID, p.Quantity, cost})
			total += float64(p.Quantity) * cost
		}
		total = math.Round(total*100) / 100
		id, err = insert(tx, `INSERT INTO purchase_orders
			(organization_id, supplier_id, created_by, created_at, status, payment_status, total)
			VALUES (?,?,?,?,?,?,?)`,
			orgID, r.SupplierID, actor.ID, time.Now().UTC(), r.Status, r.PaymentStatus, total)
		if err != nil {
			return err
		}
		for _, l := range lines {
			if _, err := tx.Exec(`INSERT INTO purchase_order_lines (purchase_order_id, product_id, quantity, unit_cost)
				VALUES (?,?,?,?)`, id, l.productID, l.qty, l.cost); err != nil {
				return err
			}
		}
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditCreate, entity: auditPurchaseOrders, id: id, target: "Orden de compra #" + id,
			detail: map[string]any{"supplier": supplier, "products": len(lines), "total": total, "status": r.Status, "paymentStatus": r.PaymentStatus}})
	})
	if err != nil {
		return nil, err
	}
	return GetPurchaseOrder(orgID, id)
}

// ── Recepciones de mercancía (GRN) ─────────────────────────────────────

// GoodsReceiptLine — renglón recibido.
type GoodsReceiptLine struct {
	ID                  string `json:"id"`
	PurchaseOrderLineID string `json:"purchaseOrderLineId"`
	ProductID           string `json:"productId"`
	ProductName         string `json:"productName"`
	OrderedQuantity     int    `json:"orderedQuantity"`
	ReceivedQuantity    int    `json:"receivedQuantity"`
}

// GoodsReceipt — tabla goods_receipts. El número de la recepción es su id.
type GoodsReceipt struct {
	ID                  string             `json:"id"`
	GoodsReceiptNumber  int                `json:"goodsReceiptNumber"`
	PurchaseOrderID     string             `json:"purchaseOrderId"`
	ReceivedByUserID    string             `json:"receivedByUserId"`
	CreatedAtUtc        time.Time          `json:"createdAtUtc"`
	Notes               *string            `json:"notes"`
	PurchaseOrderStatus string             `json:"purchaseOrderStatus"`
	Lines               []GoodsReceiptLine `json:"lines"`
}

// GoodsReceiptLineRequest — cantidad recibida de un renglón. Null toma su pendiente.
type GoodsReceiptLineRequest struct {
	PurchaseOrderLineID string `json:"purchaseOrderLineId"`
	ReceivedQuantity    *int   `json:"receivedQuantity"`
	// Serials — un IMEI por pieza recibida; obligatorio en productos serializados (KAN-137).
	Serials []string `json:"serials"`
}

// GoodsReceiptRequest — Lines omitido o null recibe todo lo pendiente.
// Un arreglo recibe únicamente los renglones incluidos.
type GoodsReceiptRequest struct {
	PurchaseOrderID string                    `json:"purchaseOrderId"`
	Lines           []GoodsReceiptLineRequest `json:"lines"`
	Notes           *string                   `json:"notes"`
}

func (r *GoodsReceiptRequest) validate() error {
	if !IsID(r.PurchaseOrderID) {
		return Invalid("La orden de compra es obligatoria.")
	}
	if runeLen(strVal(r.Notes)) > 500 {
		return Invalid("Las notas no pueden pasar de 500 caracteres.")
	}
	if len(r.Lines) > poMaxProducts {
		return Invalid("No puede haber más de %d renglones.", poMaxProducts)
	}
	seen := map[string]bool{}
	for _, l := range r.Lines {
		if !IsID(l.PurchaseOrderLineID) {
			return Invalid("Cada renglón necesita su purchaseOrderLineId.")
		}
		if seen[l.PurchaseOrderLineID] {
			return Invalid("Los renglones no se pueden repetir.")
		}
		seen[l.PurchaseOrderLineID] = true
		if l.ReceivedQuantity != nil && (*l.ReceivedQuantity < 0 || *l.ReceivedQuantity > poMaxQuantity) {
			return Invalid("La cantidad recibida debe estar entre 0 y %d.", poMaxQuantity)
		}
	}
	return nil
}

const grColumns = `gr.id, gr.purchase_order_id, gr.received_by, gr.created_at, gr.notes, COALESCE(po.status, '')`
const grFrom = `goods_receipts gr
	LEFT JOIN purchase_orders po ON po.id = gr.purchase_order_id`
const grSelect = "SELECT " + grColumns + " FROM " + grFrom

func scanGoodsReceipt(sc interface{ Scan(...any) error }) (*GoodsReceipt, error) {
	var g GoodsReceipt
	var notes sql.NullString
	if err := sc.Scan(&g.GoodsReceiptNumber, &g.PurchaseOrderID, &g.ReceivedByUserID, &g.CreatedAtUtc, &notes, &g.PurchaseOrderStatus); err != nil {
		return nil, err
	}
	g.ID = strconv.Itoa(g.GoodsReceiptNumber)
	g.Notes = nullStr(notes)
	g.Lines = []GoodsReceiptLine{}
	return &g, nil
}

// fillGoodsReceiptLines carga los renglones de varias recepciones en una consulta.
func fillGoodsReceiptLines(list []*GoodsReceipt) error {
	if len(list) == 0 {
		return nil
	}
	byID := map[string]*GoodsReceipt{}
	ids := make([]string, 0, len(list))
	for _, g := range list {
		byID[g.ID] = g
		ids = append(ids, g.ID)
	}
	rows, err := db.DB.Query(`SELECT l.goods_receipt_id, l.id, l.purchase_order_line_id, l.product_id, COALESCE(p.name, ''),
		       l.ordered_quantity, l.received_quantity
		FROM goods_receipt_lines l LEFT JOIN products p ON p.id = l.product_id
		WHERE l.goods_receipt_id IN (`+placeholders(len(ids))+`) ORDER BY p.name`, anySlice(ids)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var grID string
		var l GoodsReceiptLine
		if err := rows.Scan(&grID, &l.ID, &l.PurchaseOrderLineID, &l.ProductID, &l.ProductName, &l.OrderedQuantity, &l.ReceivedQuantity); err != nil {
			return err
		}
		if g := byID[grID]; g != nil {
			g.Lines = append(g.Lines, l)
		}
	}
	return rows.Err()
}

func GetGoodsReceipts(orgID, purchaseOrderID string, opts ListOptions) (Page[GoodsReceipt], error) {
	where := "gr.organization_id = ?"
	args := []any{orgID}
	if purchaseOrderID != "" {
		where += " AND gr.purchase_order_id = ?"
		args = append(args, purchaseOrderID)
	}
	out, err := readPage(opts, listSource{
		columns: grColumns, from: grFrom,
		where:       where,
		search:      likeColumns("CAST(gr.id AS CHAR)", "CAST(gr.purchase_order_id AS CHAR)", "gr.notes", "po.status"),
		sorts:       map[string]string{"id": "gr.id", "date": "gr.created_at", "purchaseOrderId": "gr.purchase_order_id", "status": "po.status"},
		defaultSort: "-date", id: "gr.id", active: "",
	}, scanGoodsReceipt, args...)
	if err != nil {
		return out, err
	}
	return out, fillGoodsReceiptLines(itemPointers(out.Items))
}

// GetGoodsReceipt por id.
func GetGoodsReceipt(orgID, id string) (*GoodsReceipt, error) {
	g, err := scanGoodsReceipt(db.DB.QueryRow(grSelect+` WHERE gr.organization_id = ? AND gr.id = ?`, orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return g, fillGoodsReceiptLines([]*GoodsReceipt{g})
}

var receivableStatuses = map[string]bool{POPending: true, POWaiting: true, POInProgress: true, POReceivedPartially: true}

// CreateGoodsReceipt bloquea la orden, registra las cantidades recibidas y
// actualiza el stock y el estado de la orden en la misma transacción.
func CreateGoodsReceipt(actor *SessionUser, orgID string, r GoodsReceiptRequest) (*GoodsReceipt, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	var id string
	err := withTx(func(tx *sql.Tx) error {
		order, err := lockPurchaseOrder(tx, orgID, r.PurchaseOrderID)
		if err != nil {
			return err
		}
		if !receivableStatuses[order.status] {
			return Conflict("Una orden con estado %s no puede recibir mercancía.", order.status)
		}

		lines, err := loadReceiptLines(tx, orgID, order.number)
		if err != nil {
			return err
		}
		plan, err := planReceipt(lines, r.Lines)
		if err != nil {
			return err
		}
		id, err = recordReceipt(tx, actor, orgID, order.number, r.Notes, plan)
		return err
	})
	if err != nil {
		return nil, err
	}
	return GetGoodsReceipt(orgID, id)
}

type receiptOrderLine struct {
	id, productID, productName string
	qty, received, stock       int
	serialized                 bool
}

func loadReceiptLines(tx *sql.Tx, orgID string, orderNumber int) ([]receiptOrderLine, error) {
	rows, err := tx.Query(`
		SELECT l.id, l.product_id, COALESCE(p.name, ''), l.quantity,
		       COALESCE((SELECT SUM(g.received_quantity) FROM goods_receipt_lines g WHERE g.purchase_order_line_id = l.id), 0),
		       COALESCE(p.in_stock, 0), COALESCE(p.is_serialized, 0), p.id IS NOT NULL
		FROM purchase_order_lines l
		LEFT JOIN products p ON p.id = l.product_id AND p.organization_id = ? AND p.deleted_at IS NULL
		WHERE l.purchase_order_id = ?
		ORDER BY p.name
		FOR UPDATE`, orgID, orderNumber)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []receiptOrderLine
	for rows.Next() {
		var l receiptOrderLine
		var productExists bool
		if err := rows.Scan(&l.id, &l.productID, &l.productName, &l.qty, &l.received, &l.stock, &l.serialized, &productExists); err != nil {
			return nil, err
		}
		if !productExists {
			return nil, Conflict("No se puede recibir la orden #%d porque el producto #%s está eliminado o no pertenece a la organización.", orderNumber, l.productID)
		}
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

type receiptLine struct {
	receiptOrderLine
	quantity int
	serials  []string
}

func planReceipt(lines []receiptOrderLine, requests []GoodsReceiptLineRequest) ([]receiptLine, error) {
	known := make(map[string]bool, len(lines))
	for _, line := range lines {
		if pending := line.qty - line.received; requests == nil && line.serialized && pending > 0 {
			return nil, Invalid("%s es un producto serializado. Captura %s para recibirlo.", line.productName, serialCount(pending))
		}
		known[line.id] = true
	}
	requested := make(map[string]GoodsReceiptLineRequest, len(requests))
	for _, line := range requests {
		if !known[line.PurchaseOrderLineID] {
			return nil, Invalid("El renglón %s no pertenece a la orden de compra.", line.PurchaseOrderLineID)
		}
		requested[line.PurchaseOrderLineID] = line
	}

	// Una lista explícita solo recibe sus propios renglones.
	var plan []receiptLine
	for _, line := range lines {
		pending := line.qty - line.received
		if pending <= 0 {
			continue
		}
		request, listed := requested[line.id]
		quantity := 0
		if requests == nil || listed {
			quantity = pending
			if request.ReceivedQuantity != nil {
				quantity = *request.ReceivedQuantity
			}
		}
		plan = append(plan, receiptLine{receiptOrderLine: line, quantity: quantity, serials: request.Serials})
	}
	return plan, nil
}

func recordReceipt(tx *sql.Tx, actor *SessionUser, orgID string, orderNumber int, notes *string, plan []receiptLine) (string, error) {
	now := time.Now().UTC()
	id, err := insert(tx, `INSERT INTO goods_receipts (organization_id, purchase_order_id, received_by, notes, created_at)
		VALUES (?,?,?,?,?)`, orgID, orderNumber, actor.ID, trimOrNil(notes), now)
	if err != nil {
		return "", err
	}
	fully, units := true, 0
	reason := fmt.Sprintf("Recepción de orden de compra #%d", orderNumber)
	for _, line := range plan {
		pending := line.qty - line.received
		if line.quantity > pending {
			return "", Invalid("La cantidad recibida de %s no puede pasar de lo pendiente (%d).", line.productName, pending)
		}
		if line.quantity < pending {
			fully = false
		}
		if line.quantity == 0 {
			continue
		}
		if err := applyReceiptLine(tx, actor, orgID, id, line, reason, now); err != nil {
			return "", err
		}
		units += line.quantity
	}
	if units == 0 {
		return "", Invalid("La recepción debe recibir al menos una unidad.")
	}
	status := POReceivedPartially
	if fully {
		status = POReceived
	}
	if _, err := tx.Exec(`UPDATE purchase_orders SET status = ? WHERE id = ?`, status, orderNumber); err != nil {
		return "", err
	}
	return id, recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditCreate, entity: auditReceipts, id: id, target: "Recepción #" + id,
		detail: map[string]any{"order": orderTarget(orderNumber), "quantity": units, "status": status}})
}

func applyReceiptLine(tx *sql.Tx, actor *SessionUser, orgID, receiptID string, line receiptLine, reason string, now time.Time) error {
	if line.serialized {
		serials, err := serialsForQuantity(line.serials, line.quantity, line.productName)
		if err != nil {
			return err
		}
		if err := insertSerials(tx, orgID, line.productID, serials); err != nil {
			return err
		}
	} else if len(line.serials) > 0 {
		return Invalid("%s no es serializado; no lleva IMEI.", line.productName)
	}
	if _, err := tx.Exec(`INSERT INTO goods_receipt_lines
		(goods_receipt_id, purchase_order_line_id, product_id, ordered_quantity, received_quantity)
		VALUES (?,?,?,?,?)`, receiptID, line.id, line.productID, line.qty, line.quantity); err != nil {
		return err
	}
	next := line.stock + line.quantity
	if _, err := tx.Exec(`UPDATE products SET in_stock = ? WHERE id = ?`, next, line.productID); err != nil {
		return err
	}
	_, err := insertMovement(tx, stockMovement{
		orgID: orgID, productID: line.productID, userID: actor.ID, kind: MovementEntry,
		quantity: line.quantity, previous: line.stock, current: next, reason: reason, at: now,
	})
	return err
}
