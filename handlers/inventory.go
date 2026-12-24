package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"hook-repair/models"
)

// ── Productos: /api/:orgId/products ────────────────────────────────────

// ListProducts — GET (?active=true para solo los activos).
func ListProducts(c *gin.Context) {
	filters := models.ProductFilters{
		Name: strings.TrimSpace(c.Query("name")), Model: strings.TrimSpace(c.Query("model")), Status: c.Query("status"),
		CategoryID: c.Query("categoryId"), BrandID: c.Query("brandId"), SupplierID: c.Query("supplierId"),
	}
	for _, id := range []string{filters.CategoryID, filters.BrandID, filters.SupplierID} {
		if id != "" && !models.IsID(id) {
			respondError(c, models.Invalid("El identificador del filtro no es válido."), "product")
			return
		}
	}
	listResponse(c, "product", func(opts models.ListOptions) (models.Page[models.Product], error) {
		return models.GetProducts(orgOf(c), opts, filters)
	})
}

func ListProductOptions(c *gin.Context) {
	listResponse(c, "product", func(opts models.ListOptions) (models.Page[models.ProductOption], error) {
		return models.GetProductOptions(orgOf(c), opts)
	})
}

func GetProductStats(c *gin.Context) {
	out, err := models.GetProductStats(orgOf(c))
	if err != nil {
		respondError(c, err, "product")
		return
	}
	c.JSON(http.StatusOK, out)
}

func GetProduct(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	out, err := models.GetProduct(orgOf(c), id)
	if err != nil {
		respondError(c, err, "product")
		return
	}
	c.JSON(http.StatusOK, out)
}

func CreateProduct(c *gin.Context) {
	var in models.ProductRequest
	if !bindJSON(c, &in) {
		return
	}
	out, err := models.CreateProduct(currentUser(c), orgOf(c), in)
	if err != nil {
		respondError(c, err, "product")
		return
	}
	mutation(c, http.StatusCreated, out.ID, "Producto creado exitosamente.")
}

func UpdateProduct(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	var in models.ProductRequest
	if !bindJSON(c, &in) {
		return
	}
	out, err := models.UpdateProduct(currentUser(c), orgOf(c), id, in)
	if err != nil {
		respondError(c, err, "product")
		return
	}
	mutation(c, http.StatusOK, out.ID, "Producto actualizado exitosamente.")
}

var UpdateProductStatus = catalogStatus("products", "product", "Estatus del producto actualizado exitosamente.")

// ── Movimientos: /api/:orgId/inventory/movements ───────────────────────

// ListMovements — GET (?productId= para filtrar).
func ListMovements(c *gin.Context) {
	productID := c.Query("productId")
	if productID != "" && !models.IsID(productID) {
		problem(c, http.StatusBadRequest, "productId no es válido.")
		return
	}
	listResponse(c, "inventory movement", func(opts models.ListOptions) (models.Page[models.Movement], error) {
		return models.GetMovements(orgOf(c), productID, opts)
	})
}

func GetMovement(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	out, err := models.GetMovement(orgOf(c), id)
	if err != nil {
		respondError(c, err, "inventory movement")
		return
	}
	c.JSON(http.StatusOK, out)
}

func CreateMovement(c *gin.Context) {
	var in models.MovementRequest
	if !bindJSON(c, &in) {
		return
	}
	out, err := models.CreateMovement(currentUser(c), orgOf(c), in)
	if err != nil {
		respondError(c, err, "inventory movement")
		return
	}
	mutation(c, http.StatusCreated, out.ID, "Movimiento registrado correctamente.")
}

// ── Órdenes de compra: /api/:orgId/purchase-orders ─────────────────────

func ListPurchaseOrders(c *gin.Context) {
	listResponse(c, "purchase order", func(opts models.ListOptions) (models.Page[models.PurchaseOrder], error) {
		return models.GetPurchaseOrders(orgOf(c), opts)
	})
}

func GetPurchaseOrder(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	out, err := models.GetPurchaseOrder(orgOf(c), id)
	if err != nil {
		respondError(c, err, "purchase order")
		return
	}
	c.JSON(http.StatusOK, out)
}

func CreatePurchaseOrder(c *gin.Context) {
	var in models.PurchaseOrderRequest
	if !bindJSON(c, &in) {
		return
	}
	out, err := models.CreatePurchaseOrder(currentUser(c), orgOf(c), in)
	if err != nil {
		respondError(c, err, "purchase order")
		return
	}
	mutation(c, http.StatusCreated, out.ID, "Orden de compra creada exitosamente.")
}

// ── Recepciones (GRN): /api/:orgId/goods-receipts ──────────────────────

// ListGoodsReceipts — GET (?purchaseOrderId= para filtrar).
func ListGoodsReceipts(c *gin.Context) {
	poID := c.Query("purchaseOrderId")
	if poID != "" && !models.IsID(poID) {
		problem(c, http.StatusBadRequest, "purchaseOrderId no es válido.")
		return
	}
	listResponse(c, "goods receipt", func(opts models.ListOptions) (models.Page[models.GoodsReceipt], error) {
		return models.GetGoodsReceipts(orgOf(c), poID, opts)
	})
}

func GetGoodsReceipt(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	out, err := models.GetGoodsReceipt(orgOf(c), id)
	if err != nil {
		respondError(c, err, "goods receipt")
		return
	}
	c.JSON(http.StatusOK, out)
}

func CreateGoodsReceipt(c *gin.Context) {
	var in models.GoodsReceiptRequest
	if !bindJSON(c, &in) {
		return
	}
	out, err := models.CreateGoodsReceipt(currentUser(c), orgOf(c), in)
	if err != nil {
		respondError(c, err, "goods receipt")
		return
	}
	mutation(c, http.StatusCreated, out.ID, "Recepción registrada exitosamente.")
}

// GetDashboardSummary — resumen de inventario; incluye clientes activos solo con Customers.View.
func GetDashboardSummary(c *gin.Context) {
	orgID := orgOf(c)
	summary, err := models.GetDashboardSummary(orgID)
	if err != nil {
		respondError(c, err, "dashboard")
		return
	}

	if currentUser(c).Can(models.ViewCustomers) {
		count, err := models.CountActiveCustomers(orgID)
		if err != nil {
			respondError(c, err, "dashboard")
			return
		}
		summary.ActiveClientsCount = &count
	}

	c.JSON(http.StatusOK, summary)
}
