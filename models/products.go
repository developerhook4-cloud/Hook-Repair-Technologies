package models

import (
	"database/sql"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hook-repair/db"
)

// Product — tabla products con nombres de categoría, marca, proveedor,
// modelos compatibles y números de serie.
type Product struct {
	ID                   string   `json:"id"`
	ProductNumber        int      `json:"productNumber"`
	Name                 string   `json:"name"`
	CategoryID           *string  `json:"categoryId"`
	CategoryName         *string  `json:"categoryName"`
	BrandID              *string  `json:"brandId"`
	BrandName            *string  `json:"brandName"`
	ModelID              *string  `json:"modelId"`
	ModelName            *string  `json:"modelName"`
	ModelIDs             []string `json:"modelIds"`
	ModelNames           []string `json:"modelNames"`
	SupplierID           *string  `json:"supplierId"`
	SupplierName         *string  `json:"supplierName"`
	Upc                  string   `json:"upc"`
	ImageURL             *string  `json:"imageUrl"`
	Condition            *string  `json:"condition"`
	InStock              int      `json:"inStock"`
	StockWarning         int      `json:"stockWarning"`
	MinimumReorderPoint  int      `json:"minimumReorderPoint"`
	Price                float64  `json:"price"`
	GeneralSalePrice     float64  `json:"generalSalePrice"`
	DistributorSalePrice float64  `json:"distributorSalePrice"`
	IsSerialized         bool     `json:"isSerialized"`
	SerialNumbers        []string `json:"serialNumbers"`
	Active               bool     `json:"active"`
	StockStatus          string   `json:"stockStatus"`
	Status               string   `json:"status"` // alias de stockStatus (lo usa la tabla)
}

// ProductRequest — cuerpo para crear/editar. "upc" se ignora: lo calcula la base.
type ProductRequest struct {
	Name                 *string  `json:"name"`
	CategoryID           *string  `json:"categoryId"`
	BrandID              *string  `json:"brandId"`
	ModelID              *string  `json:"modelId"`
	ModelIDs             []string `json:"modelIds"`
	SupplierID           *string  `json:"supplierId"`
	ImageURL             *string  `json:"imageUrl"`
	Condition            *string  `json:"condition"`
	InStock              *int     `json:"inStock"`
	StockWarning         *int     `json:"stockWarning"`
	MinimumReorderPoint  *int     `json:"minimumReorderPoint"`
	Price                *float64 `json:"price"`
	GeneralSalePrice     *float64 `json:"generalSalePrice"`
	DistributorSalePrice *float64 `json:"distributorSalePrice"`
	IsSerialized         *bool    `json:"isSerialized"`
	Active               *bool    `json:"active"`
	SerialNumbers        []string `json:"serialNumbers"`
}

// allModelIDs une modelId (frontend) + modelIds, sin repetidos ni vacíos.
func (r *ProductRequest) allModelIDs() []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(id string) {
		id = strings.TrimSpace(id)
		if IsID(id) && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range r.ModelIDs {
		add(id)
	}
	if r.ModelID != nil {
		add(*r.ModelID)
	}
	return out
}

func intVal(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// validateCommon — reglas comunes de crear y editar.
func (r *ProductRequest) validateCommon() error {
	name := strVal(r.Name)
	if name == "" || runeLen(name) > 250 {
		return Invalid("El nombre es obligatorio (1 a 250 caracteres).")
	}
	for _, p := range []struct {
		label string
		v     *float64
	}{{"costo", r.Price}, {"precio general", r.GeneralSalePrice}, {"precio distribuidor", r.DistributorSalePrice}} {
		if p.v == nil || *p.v < 0 || *p.v > maxPrice || !has2Decimals(*p.v) {
			return Invalid("El %s es obligatorio y debe estar entre 0 y 999,999,999.99 con máximo 2 decimales.", p.label)
		}
	}
	if idOrNil(r.BrandID) == nil {
		return Invalid("La marca es obligatoria.")
	}
	if v := intVal(r.StockWarning); v < 0 || v > maxStock {
		return Invalid("El stock mínimo debe estar entre 0 y 1,000,000.")
	}
	if v := intVal(r.MinimumReorderPoint); v < 0 || v > maxStock {
		return Invalid("El punto de reorden debe estar entre 0 y 1,000,000.")
	}
	if runeLen(strVal(r.Condition)) > 100 {
		return Invalid("La condición no puede pasar de 100 caracteres.")
	}
	if img := strVal(r.ImageURL); img != "" {
		u, err := url.Parse(img)
		if err != nil || len(img) > 2048 || !u.IsAbs() || (u.Scheme != "http" && u.Scheme != "https") {
			return Invalid("La URL de la imagen no es válida. Usa http o https y hasta 2048 caracteres.")
		}
	}
	return nil
}

// validateReferences revisa que categoría, marca, proveedor y modelos existan
// y estén activos en la organización (y que los modelos sean de esa marca).
func (r *ProductRequest) validateReferences(orgID string, modelIDs []string) error {
	// Cada mensaje nombra el campo que falla (KAN-94): un registro eliminado ya
	// no existe para la validación, y uno inactivo no se puede elegir.
	if id := idOrNil(r.CategoryID); id != nil {
		c, err := GetCategory(orgID, id.(string))
		switch {
		case errors.Is(err, ErrNotFound):
			return Invalid("La categoría seleccionada ya no existe; elige otra.")
		case err != nil:
			return err
		case !c.Active:
			return Invalid("La categoría seleccionada está inactiva; elige otra.")
		}
	}
	if id := idOrNil(r.BrandID); id != nil {
		b, err := GetBrand(orgID, id.(string))
		switch {
		case errors.Is(err, ErrNotFound):
			return Invalid("La marca seleccionada ya no existe; elige otra.")
		case err != nil:
			return err
		case !b.Active:
			return Invalid("La marca seleccionada está inactiva; elige otra.")
		}
	}
	if id := idOrNil(r.SupplierID); id != nil {
		s, err := GetSupplier(orgID, id.(string))
		switch {
		case errors.Is(err, ErrNotFound):
			return Invalid("El proveedor seleccionado ya no existe; elige otro.")
		case err != nil:
			return err
		case !s.Active:
			return Invalid("El proveedor seleccionado está inactivo; elige otro.")
		}
	}
	for _, mid := range modelIDs {
		m, err := GetDeviceModel(orgID, mid)
		switch {
		case errors.Is(err, ErrNotFound):
			return Invalid("Un modelo seleccionado ya no existe; quítalo o elige otro.")
		case err != nil:
			return err
		case !m.Active:
			return Invalid("El modelo %s está inactivo; quítalo o elige otro.", m.Name)
		}
		if b := idOrNil(r.BrandID); b != nil && m.BrandID != b.(string) {
			return Invalid("El modelo %s no pertenece a la marca seleccionada.", m.Name)
		}
	}
	return nil
}

func stockStatus(inStock, warning int) string {
	switch {
	case inStock == 0:
		return "Agotado"
	case inStock <= warning:
		return "Bajo Stock"
	default:
		return "En Stock"
	}
}

const productColumns = `p.id, p.name,
	       c.id, c.name, b.id, b.name,
	       s.id, s.name, COALESCE(p.upc, ''), p.image_url, p.item_condition,
	       p.in_stock, p.stock_warning, p.reorder_point,
	       p.cost_price, p.general_price, p.distributor_price, p.is_serialized, p.active`
const productTable = "products p"
const productJoins = ` LEFT JOIN categories c ON c.id = p.category_id AND c.deleted_at IS NULL
	LEFT JOIN brands b ON b.id = p.brand_id AND b.deleted_at IS NULL
	LEFT JOIN suppliers s ON s.id = p.supplier_id AND s.deleted_at IS NULL`
const productFrom = productTable + productJoins
const productSelect = "SELECT " + productColumns + " FROM " + productFrom

func scanProduct(sc interface{ Scan(...any) error }) (*Product, error) {
	var p Product
	var cat, catName, brand, brandName, sup, supName, img, cond sql.NullString
	if err := sc.Scan(&p.ProductNumber, &p.Name, &cat, &catName, &brand, &brandName, &sup, &supName,
		&p.Upc, &img, &cond, &p.InStock, &p.StockWarning, &p.MinimumReorderPoint,
		&p.Price, &p.GeneralSalePrice, &p.DistributorSalePrice, &p.IsSerialized, &p.Active); err != nil {
		return nil, err
	}
	p.ID = strconv.Itoa(p.ProductNumber)
	p.CategoryID, p.CategoryName = nullStr(cat), nullStr(catName)
	p.BrandID, p.BrandName = nullStr(brand), nullStr(brandName)
	p.SupplierID, p.SupplierName = nullStr(sup), nullStr(supName)
	p.ImageURL, p.Condition = nullStr(img), nullStr(cond)
	p.ModelIDs, p.ModelNames, p.SerialNumbers = []string{}, []string{}, []string{}
	p.StockStatus = stockStatus(p.InStock, p.StockWarning)
	p.Status = p.StockStatus
	return &p, nil
}

// fillProductDetails carga modelos compatibles en lote y añade las series al consultar el detalle.
func fillProductDetails(list []*Product, includeSerials bool) error {
	if len(list) == 0 {
		return nil
	}
	byID := map[string]*Product{}
	ids := make([]string, 0, len(list))
	for _, p := range list {
		byID[p.ID] = p
		ids = append(ids, p.ID)
	}
	in := placeholders(len(ids))

	rows, err := db.DB.Query(`SELECT pm.product_id, m.id, m.name
		FROM product_models pm JOIN device_models m ON m.id = pm.model_id AND m.deleted_at IS NULL
		WHERE pm.product_id IN (`+in+`) ORDER BY m.name`, anySlice(ids)...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var pid, mid, name string
		if err := rows.Scan(&pid, &mid, &name); err != nil {
			rows.Close()
			return err
		}
		if p := byID[pid]; p != nil {
			p.ModelIDs = append(p.ModelIDs, mid)
			p.ModelNames = append(p.ModelNames, name)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, p := range list {
		if len(p.ModelIDs) > 0 {
			p.ModelID, p.ModelName = &p.ModelIDs[0], &p.ModelNames[0]
		}
	}
	if !includeSerials {
		return nil
	}

	rows, err = db.DB.Query(`SELECT product_id, imei FROM product_serials WHERE product_id IN (`+in+`) AND deleted_at IS NULL AND status = 'Disponible' ORDER BY imei`, anySlice(ids)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid, imei string
		if err := rows.Scan(&pid, &imei); err != nil {
			return err
		}
		if p := byID[pid]; p != nil {
			p.SerialNumbers = append(p.SerialNumbers, imei)
		}
	}
	return rows.Err()
}

// Categoría, marca, proveedor y modelos eliminados no se muestran en la lectura
// (el producto conserva el id guardado; solo deja de verse): KAN-145.

const productScope = `p.organization_id = ? AND p.deleted_at IS NULL`
const productStockStatus = `CASE WHEN p.in_stock = 0 THEN 'Agotado'
	WHEN p.in_stock <= p.stock_warning THEN 'Bajo Stock' ELSE 'En Stock' END`
const productModelQuery = `FROM product_models pm JOIN device_models m ON m.id = pm.model_id AND m.deleted_at IS NULL
	WHERE pm.product_id = p.id`

var productModelMatch = `EXISTS (SELECT 1 ` + productModelQuery + ` AND ` + listLike("m.name") + `)`

type ProductFilters struct {
	Name, Model, Status             string
	CategoryID, BrandID, SupplierID string
}

func GetProducts(orgID string, opts ListOptions, filters ProductFilters) (Page[Product], error) {
	where, args := productScope, []any{orgID}
	from := productFrom
	countFrom := productTable + " FORCE INDEX (idx_products_list_name)"
	if filters.CategoryID != "" || filters.BrandID != "" || filters.SupplierID != "" {
		countFrom = productFrom
	}
	if filters == (ProductFilters{}) && opts.Query == "" && (opts.Sort == "" || opts.Sort == "name" || opts.Sort == "-name") {
		// Evita ordenar todo el catálogo cuando se puede leer en orden de nombre e ID.
		from = countFrom + productJoins
	}
	for _, filter := range []struct{ condition, value string }{
		{"c.id = ?", filters.CategoryID}, {"b.id = ?", filters.BrandID}, {"s.id = ?", filters.SupplierID},
		{listLike("p.name"), filterPattern(filters.Name)}, {productModelMatch, filterPattern(filters.Model)},
		{productStockStatus + " = ?", filters.Status},
	} {
		if filter.value != "" {
			where += " AND " + filter.condition
			args = append(args, filter.value)
		}
	}
	search := append(likeColumns("CAST(p.id AS CHAR)", "p.upc", "p.name", "c.name", "b.name", "s.name"),
		productModelMatch, `EXISTS (SELECT 1 FROM product_serials ps WHERE ps.product_id = p.id
		AND ps.deleted_at IS NULL AND ps.status = 'Disponible' AND `+listLike("ps.imei")+`)`)
	out, err := readPage(opts, listSource{
		columns: productColumns, from: from, countFrom: countFrom, where: where, search: search,
		sorts: map[string]string{
			"id": "p.id", "name": "p.name", "upc": "p.upc", "category": "c.name", "brand": "b.name",
			"models": "(SELECT MIN(m.name) " + productModelQuery + ")", "status": productStockStatus, "stock": "p.in_stock",
		},
		defaultSort: "name", id: "p.id", active: "p.active",
	}, scanProduct, args...)
	if err != nil {
		return out, err
	}
	return out, fillProductDetails(itemPointers(out.Items), false)
}

func filterPattern(term string) string {
	if term == "" {
		return ""
	}
	return likePattern(term)
}

type ProductOption struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	IsSerialized bool   `json:"isSerialized"`
}

func scanProductOption(row interface{ Scan(...any) error }) (*ProductOption, error) {
	var option ProductOption
	err := row.Scan(&option.ID, &option.Name, &option.IsSerialized)
	return &option, err
}

func GetProductOptions(orgID string, opts ListOptions) (Page[ProductOption], error) {
	return readPage(opts, listSource{
		columns: "p.id, p.name, p.is_serialized", from: "products p", where: productScope,
		search: likeColumns("p.name", "p.upc", "CAST(p.id AS CHAR)"),
		sorts:  map[string]string{"name": "p.name", "id": "p.id"}, defaultSort: "name", id: "p.id", active: "p.active",
	}, scanProductOption, orgID)
}

type ProductStats struct {
	Products int64   `json:"products"`
	Pieces   int64   `json:"pieces"`
	Value    float64 `json:"value"`
	Low      int64   `json:"low"`
	Out      int64   `json:"out"`
}

func GetProductStats(orgID string) (ProductStats, error) {
	var stats ProductStats
	err := db.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(p.in_stock), 0),
		COALESCE(SUM(p.in_stock * p.cost_price), 0),
		COUNT(CASE WHEN p.in_stock <> 0 AND p.in_stock <= p.stock_warning THEN 1 END),
		COUNT(CASE WHEN p.in_stock = 0 THEN 1 END)
		FROM products p WHERE `+productScope+` AND p.active = 1`, orgID).
		Scan(&stats.Products, &stats.Pieces, &stats.Value, &stats.Low, &stats.Out)
	return stats, err
}

// GetProduct por id.
func GetProduct(orgID, id string) (*Product, error) {
	p, err := scanProduct(db.DB.QueryRow(productSelect+` WHERE p.organization_id = ? AND p.id = ? AND p.deleted_at IS NULL`, orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return p, fillProductDetails([]*Product{p}, true)
}

// maxStock — tope de piezas por captura de stock inicial o movimiento.
const maxStock = 1_000_000

// serialPattern — IMEI / serie: solo letras y números, sin espacios ni símbolos.
var serialPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,100}$`)

// imeiLength — un IMEI solo de dígitos tiene exactamente 15 (sin validar Luhn).
const imeiLength = 15

// validSerial dice si el IMEI / serie tiene formato válido: 1 a 100 caracteres
// alfanuméricos y, si son todos dígitos, exactamente 15.
func validSerial(s string) bool {
	if !serialPattern.MatchString(s) {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return true
		}
	}
	return len(s) == imeiLength
}

// cleanSerials quita espacios, rechaza IMEI vacíos o con formato inválido
// (validSerial) y valida que no se repitan.
func cleanSerials(in []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, Invalid("Hay un IMEI / serie vacío; captura todos o quita el campo.")
		}
		if !validSerial(s) {
			return nil, Invalid("El IMEI / serie %s no es válido: solo letras y números (sin espacios ni símbolos) y, si es numérico, de 15 dígitos.", s)
		}
		if seen[strings.ToLower(s)] {
			return nil, Invalid("El IMEI / serie %s está repetido.", s)
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
	}
	return out, nil
}

// insertSerials da de alta series como 'Disponible'. Si el IMEI ya está
// registrado (vivo) en la organización responde 409.
func insertSerials(tx *sql.Tx, orgID, productID string, serials []string) error {
	for _, s := range serials {
		if _, err := tx.Exec(`INSERT INTO product_serials (organization_id, product_id, imei, status) VALUES (?,?,?,'Disponible')`,
			orgID, productID, s); err != nil {
			if IsUniqueViolation(err) {
				return Conflict("El IMEI / serie %s ya está registrado en otro producto.", s)
			}
			return err
		}
	}
	return nil
}

func serialCount(quantity int) string {
	if quantity == 1 {
		return "1 IMEI o número de serie"
	}
	return strconv.Itoa(quantity) + " IMEI o números de serie"
}

// serialsForQuantity limpia los IMEI y exige uno por pieza.
func serialsForQuantity(in []string, qty int, productName string) ([]string, error) {
	serials, err := cleanSerials(in)
	if err != nil {
		return nil, err
	}
	if len(serials) != qty {
		return nil, Invalid("%s es un producto serializado. Captura %s (llevas %d).", productName, serialCount(qty), len(serials))
	}
	return serials, nil
}

// makeUPC — '4' + (1 si es serializado, 0 si no) + el id con 10 dígitos.
func makeUPC(id string, serialized bool) string {
	flag := "0"
	if serialized {
		flag = "1"
	}
	return "4" + flag + strings.Repeat("0", max(0, 10-len(id))) + id
}

// productAuditFields lee los datos del producto que van a la bitácora y deja la
// fila bloqueada, para que el valor anterior sea el que realmente se reemplaza.
func productAuditFields(tx *sql.Tx, orgID, id string) (map[string]any, error) {
	var name, category, brand, supplier, condition, models string
	var cost, general, distributor float64
	var warning, reorder int
	err := tx.QueryRow(`SELECT p.name, COALESCE(c.name, ''), COALESCE(b.name, ''), COALESCE(s.name, ''), COALESCE(p.item_condition, ''),
			COALESCE((SELECT GROUP_CONCAT(m.name ORDER BY m.name SEPARATOR ', ') FROM product_models pm
				JOIN device_models m ON m.id = pm.model_id WHERE pm.product_id = p.id), ''),
			p.cost_price, p.general_price, p.distributor_price, p.stock_warning, p.reorder_point
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN brands b ON b.id = p.brand_id
		LEFT JOIN suppliers s ON s.id = p.supplier_id
		WHERE p.organization_id = ? AND p.id = ? FOR UPDATE OF p`, orgID, id).
		Scan(&name, &category, &brand, &supplier, &condition, &models, &cost, &general, &distributor, &warning, &reorder)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return map[string]any{
		"name": name, "category": category, "brand": brand, "supplier": supplier, "condition": condition, "models": models,
		"price": cost, "generalSalePrice": general, "distributorSalePrice": distributor,
		"stockWarning": warning, "minimumReorderPoint": reorder,
	}, err
}

// CreateProduct crea el producto, su UPC, sus modelos, sus series (si es
// serializado) y el movimiento de "Stock inicial", todo en una transacción.
func CreateProduct(actor *SessionUser, orgID string, r ProductRequest) (*Product, error) {
	if err := r.validateCommon(); err != nil {
		return nil, err
	}
	inStock := intVal(r.InStock)
	if inStock < 0 || inStock > maxStock {
		return nil, Invalid("El stock inicial debe estar entre 0 y 1,000,000 piezas.")
	}
	serialized := r.IsSerialized != nil && *r.IsSerialized
	serials, err := cleanSerials(r.SerialNumbers)
	if err != nil {
		return nil, err
	}
	// En un producto serializado hay un IMEI por cada pieza del stock, siempre
	// (también con stock 0: cero IMEI). KAN-144.
	if serialized && inStock == 0 && len(serials) > 0 {
		return nil, Invalid("Con stock inicial 0 no se pueden registrar IMEI / series (llevas %d).", len(serials))
	}
	if serialized && inStock > 0 && len(serials) != inStock {
		return nil, Invalid("Captura %s para el stock inicial (llevas %d).", serialCount(inStock), len(serials))
	}
	modelIDs := r.allModelIDs()
	if err := r.validateReferences(orgID, modelIDs); err != nil {
		return nil, err
	}
	active := true
	if r.Active != nil {
		active = *r.Active
	}
	var id string
	err = withTx(func(tx *sql.Tx) error {
		var err error
		id, err = insert(tx, `INSERT INTO products
			(organization_id, name, category_id, brand_id, supplier_id, image_url, item_condition,
			 in_stock, stock_warning, reorder_point, cost_price, general_price, distributor_price, is_serialized, active)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			orgID, strVal(r.Name), idOrNil(r.CategoryID), idOrNil(r.BrandID), idOrNil(r.SupplierID),
			trimOrNil(r.ImageURL), trimOrNil(r.Condition), inStock, intVal(r.StockWarning), intVal(r.MinimumReorderPoint),
			*r.Price, *r.GeneralSalePrice, *r.DistributorSalePrice, serialized, active)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE products SET upc = ? WHERE id = ?`, makeUPC(id, serialized), id); err != nil {
			return err
		}
		for _, mid := range modelIDs {
			if _, err := tx.Exec(`INSERT INTO product_models (product_id, model_id) VALUES (?,?)`, id, mid); err != nil {
				return err
			}
		}
		if serialized {
			for _, s := range serials {
				if _, err := tx.Exec(`INSERT INTO product_serials (organization_id, product_id, imei, status) VALUES (?,?,?,'Disponible')`,
					orgID, id, s); err != nil {
					if IsUniqueViolation(err) {
						return Conflict("El IMEI / serie %s ya está registrado en otro producto.", s)
					}
					return err
				}
			}
		}
		if inStock > 0 {
			if _, err := insertMovement(tx, stockMovement{
				orgID: orgID, productID: id, userID: actor.ID, kind: MovementEntry,
				quantity: inStock, previous: 0, current: inStock, reason: "Stock inicial", at: time.Now().UTC(),
			}); err != nil {
				return err
			}
		}
		created, err := productAuditFields(tx, orgID, id)
		if err != nil {
			return err
		}
		created["stock"] = inStock
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditCreate, entity: auditProducts, id: id, target: strVal(r.Name), detail: created})
	})
	if err != nil {
		return nil, err
	}
	return GetProduct(orgID, id)
}

// UpdateProduct edita los campos editables. El stock, el UPC y si es
// serializado NO cambian aquí (el stock se mueve con movimientos).
func UpdateProduct(actor *SessionUser, orgID, id string, r ProductRequest) (*Product, error) {
	if err := r.validateCommon(); err != nil {
		return nil, err
	}
	current, err := GetProduct(orgID, id)
	if err != nil {
		return nil, err
	}
	if r.IsSerialized != nil && *r.IsSerialized != current.IsSerialized {
		return nil, Invalid("No se puede cambiar si el producto es serializado después de crearlo, porque define su UPC.")
	}
	modelIDs := r.allModelIDs()
	if err := r.validateReferences(orgID, modelIDs); err != nil {
		return nil, err
	}
	err = withTx(func(tx *sql.Tx) error {
		before, err := productAuditFields(tx, orgID, id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE products SET
				name=?, category_id=?, brand_id=?, supplier_id=?, image_url=?, item_condition=?,
				stock_warning=?, reorder_point=?, cost_price=?, general_price=?, distributor_price=?
			WHERE organization_id=? AND id=?`,
			strVal(r.Name), idOrNil(r.CategoryID), idOrNil(r.BrandID), idOrNil(r.SupplierID),
			trimOrNil(r.ImageURL), trimOrNil(r.Condition), intVal(r.StockWarning), intVal(r.MinimumReorderPoint),
			*r.Price, *r.GeneralSalePrice, *r.DistributorSalePrice, orgID, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM product_models WHERE product_id = ?`, id); err != nil {
			return err
		}
		for _, mid := range modelIDs {
			if _, err := tx.Exec(`INSERT INTO product_models (product_id, model_id) VALUES (?,?)`, id, mid); err != nil {
				return err
			}
		}
		after, err := productAuditFields(tx, orgID, id)
		if err != nil {
			return err
		}
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditUpdate, entity: auditProducts, id: id, target: strVal(r.Name), detail: auditDiff(before, after)})
	})
	if err != nil {
		return nil, err
	}
	return GetProduct(orgID, id)
}
