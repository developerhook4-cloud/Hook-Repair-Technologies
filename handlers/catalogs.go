package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"hook-repair/models"
)

func catalogHandlers[T, Input any](resource, created, updated string, createStatus int,
	list func(string, models.ListOptions) (models.Page[T], error), get func(string, string) (*T, error),
	create func(string, Input) (*T, error), update func(string, string, Input) (*T, error),
	itemID func(*T) string,
) (gin.HandlerFunc, gin.HandlerFunc, gin.HandlerFunc, gin.HandlerFunc) {
	listHandler := func(c *gin.Context) {
		listResponse(c, resource, func(opts models.ListOptions) (models.Page[T], error) {
			return list(orgOf(c), opts)
		})
	}
	getHandler := func(c *gin.Context) {
		id, ok := idParam(c, "id")
		if !ok {
			return
		}
		out, err := get(orgOf(c), id)
		if err != nil {
			respondError(c, err, resource)
			return
		}
		c.JSON(http.StatusOK, out)
	}
	createHandler := func(c *gin.Context) {
		var in Input
		if !bindJSON(c, &in) {
			return
		}
		out, err := create(orgOf(c), in)
		if err != nil {
			respondError(c, err, resource)
			return
		}
		mutation(c, createStatus, itemID(out), created)
	}
	updateHandler := func(c *gin.Context) {
		id, ok := idParam(c, "id")
		if !ok {
			return
		}
		var in Input
		if !bindJSON(c, &in) {
			return
		}
		out, err := update(orgOf(c), id, in)
		if err != nil {
			respondError(c, err, resource)
			return
		}
		mutation(c, http.StatusOK, itemID(out), updated)
	}
	return listHandler, getHandler, createHandler, updateHandler
}

// catalogStatus — PATCH .../:id/status para catálogos, clientes, proveedores,
// servicios y productos. Sin cuerpo desactiva;
// con {"active": true} vuelve a activar.
func catalogStatus(kind, what, message string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := idParam(c, "id")
		if !ok {
			return
		}
		active, ok := statusFromRequest(c, false)
		if !ok {
			return
		}
		if err := models.SetCatalogStatus(kind, orgOf(c), id, active); err != nil {
			respondError(c, err, what)
			return
		}
		mutation(c, http.StatusOK, id, message)
	}
}

// ── Categorías: /api/:orgId/categories ─────────────────────────────────

var ListCategories, GetCategory, CreateCategory, UpdateCategory = catalogHandlers(
	"category", "Categoría creada exitosamente.", "Categoría actualizada exitosamente.", http.StatusOK,
	models.GetCategories, models.GetCategory, models.CreateCategory, models.UpdateCategory,
	func(item *models.Category) string { return item.ID },
)

var UpdateCategoryStatus = catalogStatus("categories", "category", "Estado de la categoría actualizado exitosamente.")

// ── Marcas: /api/:orgId/brands ─────────────────────────────────────────

var ListBrands, GetBrand, CreateBrand, UpdateBrand = catalogHandlers(
	"brand", "Marca creada exitosamente.", "Marca actualizada exitosamente.", http.StatusOK,
	models.GetBrands, models.GetBrand, models.CreateBrand, models.UpdateBrand,
	func(item *models.Brand) string { return item.ID },
)

var UpdateBrandStatus = catalogStatus("brands", "brand", "Estado de la marca actualizado exitosamente.")

// ── Modelos: /api/:orgId/models ────────────────────────────────────────

var ListModels, GetModel, CreateModel, UpdateModel = catalogHandlers(
	"model", "Modelo creado exitosamente.", "Modelo actualizado exitosamente.", http.StatusOK,
	models.GetDeviceModels, models.GetDeviceModel, models.CreateDeviceModel, models.UpdateDeviceModel,
	func(item *models.DeviceModel) string { return item.ID },
)

var UpdateModelStatus = catalogStatus("models", "model", "Estado del modelo actualizado exitosamente.")

// ── Servicios: /api/:orgId/services ────────────────────────────────────

var ListServices, GetService, CreateService, UpdateService = catalogHandlers(
	"service", "Servicio creado exitosamente.", "Servicio actualizado exitosamente.", http.StatusCreated,
	models.GetServices, models.GetService, models.CreateService, models.UpdateService,
	func(item *models.Service) string { return item.ID },
)

var UpdateServiceStatus = catalogStatus("services", "service", "Estatus del servicio actualizado exitosamente.")

// ── Clientes: /api/:orgId/clients ──────────────────────────────────────

var ListClients, GetClient, CreateClient, UpdateClient = catalogHandlers(
	"client", "Cliente creado exitosamente.", "Cliente actualizado exitosamente.", http.StatusOK,
	models.GetClients, models.GetClient, models.CreateClient, models.UpdateClient,
	func(item *models.Client) string { return item.ID },
)

var UpdateClientStatus = catalogStatus("clients", "client", "Estado del cliente actualizado exitosamente.")

// ── Proveedores: /api/:orgId/suppliers ─────────────────────────────────

var ListSuppliers, GetSupplier, CreateSupplier, UpdateSupplier = catalogHandlers(
	"supplier", "Proveedor creado exitosamente.", "Proveedor actualizado exitosamente.", http.StatusOK,
	models.GetSuppliers, models.GetSupplier, models.CreateSupplier, models.UpdateSupplier,
	func(item *models.Supplier) string { return item.ID },
)

var UpdateSupplierStatus = catalogStatus("suppliers", "supplier", "Estado del proveedor actualizado exitosamente.")
