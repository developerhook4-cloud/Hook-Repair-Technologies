package main

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"hook-repair/auth"
	"hook-repair/db"
	h "hook-repair/handlers"
	"hook-repair/models"
)

// ⚠️ Ajusta "hook-repair" en los imports de arriba si cambias el nombre del
// módulo en go.mod (primera línea: "module xxxxx").

// buildID versiona los assets (?v=) para que el navegador los cachee sin
// quedarse con una versión vieja tras un despliegue: el SHA del commit en
// Railway, BUILD_ID si se define, o la hora de arranque.
var buildID = computeBuildID()

func computeBuildID() string {
	if sha := os.Getenv("RAILWAY_GIT_COMMIT_SHA"); sha != "" {
		if len(sha) > 8 {
			sha = sha[:8]
		}
		return sha
	}
	if id := os.Getenv("BUILD_ID"); id != "" {
		return id
	}
	return fmt.Sprintf("%d", time.Now().Unix())
}

func loadTemplates() *template.Template {
	funcs := template.FuncMap{
		// asset agrega la versión del build: {{asset "/static/js/core/ui.js"}}
		"asset":     func(path string) string { return path + "?v=" + buildID },
		"lower":     strings.ToLower,
		"hasPrefix": strings.HasPrefix,
		// initials: "Super Admin" → "SA" (avatar de la barra de usuario)
		"initials": func(name string) string {
			out := ""
			for _, w := range strings.Fields(name) {
				for _, r := range w {
					out += strings.ToUpper(string(r))
					break
				}
				if len([]rune(out)) == 2 {
					break
				}
			}
			if out == "" {
				return "?"
			}
			return out
		},
		// dict arma un mapa para pasarle varios valores a un template:
		// {{template "input" dict "Label" "Nombre" "Name" "name"}}
		"dict": func(kv ...any) map[string]any {
			m := make(map[string]any, len(kv)/2)
			for i := 0; i+1 < len(kv); i += 2 {
				if k, ok := kv[i].(string); ok {
					m[k] = kv[i+1]
				}
			}
			return m
		},
	}
	tmpl := template.New("base").Funcs(funcs)
	for _, dir := range []string{"partials", "auth", "dashboard", "pages", "organizations", "settings", "inventory"} {
		tmpl = template.Must(tmpl.ParseGlob("templates/" + dir + "/*.html"))
	}
	return tmpl
}

func main() {
	// .env es opcional: en tu computadora lo usas para las credenciales de
	// Railway; en producción las variables ya vienen en el entorno.
	if err := godotenv.Load(); err != nil {
		log.Println("No se encontró .env — usando variables de entorno del sistema.")
	}

	db.Connect()
	defer db.DB.Close()

	// Crea esquemas/tablas si no existen (en la base actual no toca nada)
	// y el super administrador inicial si todavía no existe.
	db.EnsureSchema()
	models.SeedRootAdmin()
	models.EnsureDefaultRoles()

	// Catálogo SEPOMEX (KAN-102): si existe el archivo local (SEPOMEX_FILE)
	// se carga en segundo plano (tarda unos segundos) para no retrasar el
	// arranque ni el healthcheck; mientras la tabla esté vacía
	// GET /api/postal-codes/:cp responde 503.
	go db.EnsurePostalCatalog()

	auth.InitStore()
	models.InitTwoFactor()

	router := setupRouter()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	// Tiempos máximos contra conexiones lentas (slowloris) y colgadas.
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Apagado ordenado: Railway manda SIGTERM al desplegar; se termina lo que
	// está en curso antes de cerrar la base.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		log.Println("Apagando el servidor...")
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("Error al apagar: %v", err)
		}
	}()

	log.Printf("Hook Repair escuchando en :%s", port)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// setupRouter arma el router con todas las rutas (separado de main para poder
// probarlo con httptest). Requiere que db y auth ya estén inicializados.
func setupRouter() *gin.Engine {
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.New()
	router.Use(gin.Logger(), gin.CustomRecovery(h.RecoverRequest), h.BodyLimit(h.MaxBodyBytes))
	// Railway (y cualquier proxy) termina el HTTPS y reenvía la IP original.
	if err := router.SetTrustedProxies(h.TrustedProxies); err != nil {
		log.Printf("Configuración de proxies de confianza: %v", err)
	}
	// SameOrigin (anti-CSRF) va antes de LoadUser: rechaza sin tocar la base.
	router.Use(h.SecurityHeaders(), h.SameOrigin())

	router.SetHTMLTemplate(loadTemplates())
	// gzip solo para /static y /api; los formatos ya comprimidos se excluyen.
	compress := gzip.Gzip(gzip.DefaultCompression,
		gzip.WithExcludedPaths([]string{"/api/auth/logout"}),
		gzip.WithExcludedExtensions([]string{".woff", ".woff2", ".png", ".jpg", ".jpeg", ".webp", ".ico"}))
	router.Group("/static", h.StaticCache(), compress).Static("/", "./static")
	router.StaticFile("/favicon.ico", "./static/img/favicon.ico")

	router.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	// Solo las páginas y la API necesitan cargar al usuario.
	// Sus respuestas (páginas HTML y API) llevan datos de la sesión: no-store.
	sessionRoutes := router.Group("/", h.NoStore(), h.LoadUser())

	registerPages(router, sessionRoutes)
	api := registerAuthAPI(sessionRoutes, compress)
	registerOrganizationAPI(api)
	registerTenantAPI(api)

	notFound := func(c *gin.Context) {
		if h.IsAPIPath(c.Request.URL.Path) {
			h.APINotFound(c)
			return
		}
		// Un archivo estático que no existe es un 404, no una redirección al inicio.
		if strings.HasPrefix(c.Request.URL.Path, "/static/") {
			c.String(http.StatusNotFound, "404 not found")
			return
		}
		c.Redirect(http.StatusFound, "/")
	}
	router.NoRoute(notFound)
	router.HandleMethodNotAllowed = true
	router.NoMethod(func(c *gin.Context) {
		if h.IsAPIPath(c.Request.URL.Path) {
			h.APIMethodNotAllowed(c)
			return
		}
		notFound(c)
	})

	return router
}

func registerPages(router *gin.Engine, sessionRoutes *gin.RouterGroup) {
	sessionRoutes.GET("/", h.Home)
	sessionRoutes.GET("/login", h.LoginPage)
	// GET /logout no cierra sesión (CSRF): solo redirige. Salir es POST /logout.
	router.GET("/logout", h.LogoutRedirect)
	sessionRoutes.POST("/logout", h.LogoutPage)

	pages := sessionRoutes.Group("/", h.RequirePage())
	pages.GET("/dashboard", h.Page("dashboard", "Resumen", "/static/js/dashboard/dashboard.js"))
	pages.GET("/organizations", h.RequirePagePlatform(), h.RequirePagePermission(models.ViewOrganizations),
		h.Page("organizations", "Organizaciones", "/static/js/organizations/organizations.js"))
	pages.GET("/point-of-sale", h.RequirePagePermission(models.ViewPos), h.ComingSoon("Punto de venta", ""))
	pages.GET("/repairs", h.RequirePagePermission(models.ViewRepairs), h.ComingSoon("Reparaciones", ""))
	pages.GET("/reports", h.RequirePagePermission(models.ViewReports), h.ComingSoon("Reportes", ""))

	registerInventoryPages(pages)
	registerSettingsPages(pages)
}

func registerInventoryPages(pages *gin.RouterGroup) {
	// Inventario
	pages.GET("/inventory", h.Redirect("/inventory/products"))
	inv := pages.Group("/inventory", h.RequirePagePermission(models.ViewInventory))
	inv.GET("/products", h.InventoryPage("inventory-products", "Productos",
		"/static/js/inventory/product-form.js", "/static/js/inventory/product-panels.js", "/static/js/inventory/products.js"))
	inv.GET("/movements", h.InventoryPage("inventory-movements", "Movimientos",
		"/static/js/inventory/movement-dialogs.js", "/static/js/inventory/movements.js"))
	inv.GET("/purchase-orders", h.InventoryPage("inventory-purchase-orders", "Órdenes de compra",
		"/static/js/inventory/purchase-order-dialogs.js", "/static/js/inventory/purchase-orders.js"))
	inv.GET("/grn", h.ComingSoon(h.InventoryReceiptsTitle, "inventory"))
	inv.GET("/rma", h.ComingSoon(h.InventoryReturnsTitle, "inventory"))
	inv.GET("/special-orders", h.ComingSoon("Órdenes especiales", "inventory"))
	inv.GET("/bundles", h.ComingSoon(h.InventoryBundlesTitle, "inventory"))
	inv.GET("/stock-count", h.ComingSoon("Conteo de inventario", "inventory"))
}

func registerSettingsPages(pages *gin.RouterGroup) {
	// Configuración
	pages.GET("/settings", h.Redirect("/settings/organization"))
	st := pages.Group("/settings")
	st.GET("/profile", h.SettingsPage("settings-profile", "Perfil",
		"/static/js/core/two-factor.js", "/static/js/settings/profile.js", "/static/js/settings/profile-two-factor.js"))
	st.GET("/organization", h.SettingsPage("settings-organization", "Organización", "/static/js/settings/organization.js"))
	st.GET("/organization/users", h.RequirePagePermission(models.ViewUsers),
		h.SettingsPage("settings-users", "Empleados",
			"/static/js/settings/users-form.js", "/static/js/settings/users.js"))
	st.GET("/organization/roles", h.RequirePagePermission(models.ViewRoles),
		h.SettingsPage("settings-roles", "Roles y permisos",
			"/static/js/settings/role-permissions.js", "/static/js/settings/roles.js"))
	st.GET("/organization/audit", h.RequirePagePermission(models.ViewAudit),
		h.SettingsPage("settings-audit", "Bitácora",
			"/static/js/settings/audit-labels.js", "/static/js/settings/audit.js"))
	st.GET("/crm/clients", h.RequirePagePermission(models.ViewCustomers),
		h.SettingsPage("settings-clients", "Clientes",
			"/static/js/settings/clients-form.js", "/static/js/settings/clients.js"))
	st.GET("/crm/suppliers", h.RequirePagePermission(models.ViewSuppliers),
		h.SettingsPage("settings-suppliers", "Proveedores",
			"/static/js/settings/suppliers-form.js", "/static/js/settings/suppliers.js"))
	st.GET("/inventory/categories", h.RequirePagePermission(models.ViewCatalogs),
		h.SettingsPage("settings-categories", "Categorías",
			"/static/js/settings/categories-form.js", "/static/js/settings/categories.js"))
	st.GET("/inventory/brands", h.RequirePagePermission(models.ViewCatalogs),
		h.SettingsPage("settings-brands", "Marcas", "/static/js/settings/brands.js"))
	st.GET("/inventory/models", h.RequirePagePermission(models.ViewCatalogs),
		h.SettingsPage("settings-models", "Modelos",
			"/static/js/settings/models-form.js", "/static/js/settings/models.js"))
	st.GET("/repairs/services", h.RequirePagePermission(models.ViewServices),
		h.SettingsPage("settings-services", "Servicios",
			"/static/js/settings/services-form.js", "/static/js/settings/services.js"))
	st.GET("/repairs/statuses", h.RequirePagePermission(models.ViewRepairStatus), h.ComingSoon("Estados de reparación", "settings"))
	st.GET("/registers", h.RequirePagePermission(models.ViewPos), h.ComingSoon("Cajas", "settings"))
}

func registerAuthAPI(sessionRoutes *gin.RouterGroup, compress gin.HandlerFunc) *gin.RouterGroup {
	// Recuperar el error antes de que gzip cierre su escritor y envíe los encabezados.
	recoverAPI := gin.CustomRecovery(h.RecoverRequest)
	authAPI := sessionRoutes.Group("/api/auth", compress, recoverAPI)
	authAPI.POST("/login", h.Login)
	authAPI.POST("/logout", h.Logout)
	authAPI.POST("/2fa/verify", h.VerifyTwoFactor)
	authAPI.POST("/2fa/setup", h.SetupTwoFactor)
	authAPI.POST("/2fa/confirm", h.ConfirmTwoFactor)
	authAPI.GET("/me", h.Me)
	authAPI.POST("/refresh-token", h.Me) // compatibilidad con el frontend anterior

	api := sessionRoutes.Group("/api", compress, recoverAPI, h.RequireAPIAuth())

	// Catálogo de códigos postales (KAN-102): global, solo pide sesión.
	api.GET("/postal-codes/:cp", h.GetPostalCode)

	// Perfil del usuario con sesión.
	api.PUT("/users/me", h.UpdateProfile)
	api.POST("/users/me/2fa/disable", h.DisableTwoFactor)
	api.POST("/users/me/2fa/backup-codes", h.RegenerateBackupCodes)
	return api
}

func registerOrganizationAPI(api *gin.RouterGroup) {
	// Organizaciones (plataforma). "mine" va antes que :id. GET /mine lo puede
	// leer cualquier usuario con sesión; PUT /mine solo los administradores.
	api.GET("/organizations/mine", h.GetMyOrganization)
	api.PUT("/organizations/mine", h.RequireOrgAdmin(), h.UpdateMyOrganization)
	// Solo la organización de plataforma (is_platform) puede usar estas rutas,
	// además del permiso Organizations.* de cada una.
	orgs := api.Group("/organizations", h.RequirePlatform())
	orgs.GET("", h.RequirePermission(models.ViewOrganizations), h.ListOrganizations)
	orgs.POST("", h.RequirePermission(models.UpdateOrganizations), h.CreateOrganization)
	orgs.GET("/:id", h.RequirePermission(models.ViewOrganizations), h.GetOrganization)
	orgs.PUT("/:id", h.RequirePermission(models.UpdateOrganizations), h.UpdateOrganization)
	orgs.PATCH("/:id/status", h.RequirePermission(models.DeleteOrganizations), h.UpdateOrganizationStatus)
	orgs.GET("/:id/users", h.RequirePermission(models.ViewOrganizations), h.ListOrganizationUsers)
	orgs.GET("/:id/roles", h.RequirePermission(models.ViewOrganizations), h.ListOrganizationRoles)
	orgs.POST("/:id/users", h.RequirePermission(models.UpdateOrganizations), h.CreateOrganizationUser)
	orgs.PUT("/:id/users/:userId", h.RequirePermission(models.UpdateOrganizations), h.UpdateOrganizationUser)
	orgs.PATCH("/:id/users/:userId/status", h.RequirePermission(models.DeleteOrganizations), h.UpdateOrganizationUserStatus)
	orgs.DELETE("/:id/users/:userId/2fa", h.RequirePermission(models.UpdateOrganizations), h.ResetOrganizationUserTwoFactor)
	orgs.DELETE("/:id/users/:userId", h.RequirePermission(models.DeleteOrganizations), h.DeleteOrganizationUser)
}

func registerTenantAPI(api *gin.RouterGroup) {
	tenant := api.Group("/:orgId", h.RequireTenant())
	tenant.GET("/roles/permissions", h.RequirePermission(models.ViewRoles), h.ListPermissions)
	registerCRUD(tenant, "/roles", models.ViewRoles, models.UpdateRoles, models.DeleteRoles,
		h.ListRoles, h.GetRole, h.CreateRole, h.UpdateRole, h.UpdateRoleStatus, h.DeleteRole)
	registerCRUD(tenant, "/users", models.ViewUsers, models.UpdateUsers, models.DeleteUsers,
		h.ListUsers, h.GetUser, h.CreateUser, h.UpdateUser, h.UpdateUserStatus, h.DeleteUser)
	tenant.DELETE("/users/:id/2fa", h.RequirePermission(models.UpdateUsers), h.ResetUserTwoFactor)
	registerCRUD(tenant, "/categories", models.ViewCatalogs, models.UpdateCatalogs, models.DeleteCatalogs,
		h.ListCategories, h.GetCategory, h.CreateCategory, h.UpdateCategory, h.UpdateCategoryStatus, h.DeleteCategory)
	tenant.GET("/brands/:id/delete-impact", h.RequirePermission(models.DeleteCatalogs), h.GetBrandDeleteImpact)
	registerCRUD(tenant, "/brands", models.ViewCatalogs, models.UpdateCatalogs, models.DeleteCatalogs,
		h.ListBrands, h.GetBrand, h.CreateBrand, h.UpdateBrand, h.UpdateBrandStatus, h.DeleteBrand)
	registerCRUD(tenant, "/models", models.ViewCatalogs, models.UpdateCatalogs, models.DeleteCatalogs,
		h.ListModels, h.GetModel, h.CreateModel, h.UpdateModel, h.UpdateModelStatus, h.DeleteModel)
	registerCRUD(tenant, "/services", models.ViewServices, models.UpdateServices, models.DeleteServices,
		h.ListServices, h.GetService, h.CreateService, h.UpdateService, h.UpdateServiceStatus, h.DeleteService)
	registerCRUD(tenant, "/clients", models.ViewCustomers, models.UpdateCustomers, models.DeleteCustomers,
		h.ListClients, h.GetClient, h.CreateClient, h.UpdateClient, h.UpdateClientStatus, h.DeleteClient)
	registerCRUD(tenant, "/suppliers", models.ViewSuppliers, models.UpdateSuppliers, models.DeleteSuppliers,
		h.ListSuppliers, h.GetSupplier, h.CreateSupplier, h.UpdateSupplier, h.UpdateSupplierStatus, h.DeleteSupplier)
	tenant.GET("/products/options", h.RequirePermission(models.ViewInventory), h.ListProductOptions)
	tenant.GET("/products/stats", h.RequirePermission(models.ViewInventory), h.GetProductStats)
	registerCRUD(tenant, "/products", models.ViewInventory, models.UpdateInventory, models.DeleteInventory,
		h.ListProducts, h.GetProduct, h.CreateProduct, h.UpdateProduct, h.UpdateProductStatus, h.DeleteProduct)
	registerInventoryAPI(tenant)
	tenant.GET("/audit", h.RequirePermission(models.ViewAudit), h.ListAudit)
}

func registerCRUD(tenant *gin.RouterGroup, prefix, view, update, del string, list, get, create, edit, status, remove gin.HandlerFunc) {
	g := tenant.Group(prefix)
	g.GET("", h.RequirePermission(view), list)
	g.GET("/:id", h.RequirePermission(view), get)
	g.POST("", h.RequirePermission(update), create)
	g.PUT("/:id", h.RequirePermission(update), edit)
	g.PATCH("/:id/status", h.RequirePermission(del), status)
	g.DELETE("/:id", h.RequirePermission(del), remove)
}

func registerInventoryAPI(tenant *gin.RouterGroup) {
	tenant.GET("/dashboard/summary", h.RequirePermission(models.ViewInventory), h.GetDashboardSummary)
	mv := tenant.Group("/inventory/movements")
	mv.GET("", h.RequirePermission(models.ViewInventory), h.ListMovements)
	mv.GET("/:id", h.RequirePermission(models.ViewInventory), h.GetMovement)
	mv.POST("", h.RequirePermission(models.UpdateInventory), h.CreateMovement)

	po := tenant.Group("/purchase-orders")
	po.GET("", h.RequirePermission(models.ViewInventory), h.ListPurchaseOrders)
	po.GET("/:id", h.RequirePermission(models.ViewInventory), h.GetPurchaseOrder)
	po.POST("", h.RequirePermission(models.UpdateInventory), h.CreatePurchaseOrder)
	po.PATCH("/:id", h.RequirePermission(models.UpdateInventory), h.UpdatePurchaseOrderStatus)

	gr := tenant.Group("/goods-receipts")
	gr.GET("", h.RequirePermission(models.ViewInventory), h.ListGoodsReceipts)
	gr.GET("/:id", h.RequirePermission(models.ViewInventory), h.GetGoodsReceipt)
	gr.POST("", h.RequirePermission(models.UpdateInventory), h.CreateGoodsReceipt)
}
