package models

import (
	"database/sql"
	"errors"
	"strings"

	"hook-repair/db"
)

// ── Categorías ─────────────────────────────────────────────────────────

// Category — tabla categories.
type Category struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Icon   string `json:"icon"`
	Active bool   `json:"active"`
}

// CategoryRequest — nombre + clase del ícono de Font Awesome ("fas fa-mobile").
type CategoryRequest struct {
	Name string `json:"name"`
	Icon string `json:"icon"`
}

// validIcon — la clase del ícono cabe en la columna icon (100 caracteres).
func validIcon(icon string) (string, error) {
	i := strings.TrimSpace(icon)
	if runeLen(i) > 100 {
		return "", Invalid("El ícono no puede pasar de 100 caracteres.")
	}
	return i, nil
}

func validCatalogName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" || runeLen(n) > 150 {
		return "", Invalid("El nombre debe tener entre 1 y 150 caracteres.")
	}
	return n, nil
}

// GetCategories — todas las de la organización.
const categoryColumns = `id, name, icon, active`
const categoryFrom = `categories`
const categorySelect = "SELECT " + categoryColumns + " FROM " + categoryFrom

func scanCategory(row interface{ Scan(...any) error }) (*Category, error) {
	var item Category
	err := row.Scan(&item.ID, &item.Name, &item.Icon, &item.Active)
	return &item, err
}

func GetCategories(orgID string, opts ListOptions) (Page[Category], error) {

	return readPage(opts, listSource{
		columns: categoryColumns, from: categoryFrom,
		where:       "organization_id = ? AND deleted_at IS NULL",
		search:      likeColumns("name"),
		sorts:       map[string]string{"id": "id", "name": "name"},
		defaultSort: "name", id: "id", active: "active",
	}, scanCategory, orgID)
}

// GetCategory por id.
func GetCategory(orgID, id string) (*Category, error) {
	c, err := scanCategory(db.DB.QueryRow(categorySelect+` WHERE organization_id = ? AND id = ? AND deleted_at IS NULL`, orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// CreateCategory crea una categoría.
func CreateCategory(orgID string, r CategoryRequest) (*Category, error) {
	name, err := validCatalogName(r.Name)
	if err != nil {
		return nil, err
	}
	icon, err := validIcon(r.Icon)
	if err != nil {
		return nil, err
	}
	id, err := insert(db.DB, `INSERT INTO categories (organization_id, name, icon, active) VALUES (?,?,?,1)`,
		orgID, name, icon)
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, Conflict("La categoría ya existe.")
		}
		return nil, err
	}
	return GetCategory(orgID, id)
}

// UpdateCategory edita nombre e ícono.
func UpdateCategory(orgID, id string, r CategoryRequest) (*Category, error) {
	name, err := validCatalogName(r.Name)
	if err != nil {
		return nil, err
	}
	icon, err := validIcon(r.Icon)
	if err != nil {
		return nil, err
	}
	res, err := db.DB.Exec(`UPDATE categories SET name=?, icon=? WHERE organization_id=? AND id=? AND deleted_at IS NULL`,
		name, icon, orgID, id)
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, Conflict("La categoría ya existe.")
		}
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return GetCategory(orgID, id)
}

// ── Marcas ─────────────────────────────────────────────────────────────

// Brand — tabla brands.
type Brand struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

// BrandRequest — solo el nombre.
type BrandRequest struct {
	Name string `json:"name"`
}

// GetBrands — todas las de la organización.
const brandColumns = `id, name, active`
const brandFrom = `brands`
const brandSelect = "SELECT " + brandColumns + " FROM " + brandFrom

func scanBrand(row interface{ Scan(...any) error }) (*Brand, error) {
	var item Brand
	err := row.Scan(&item.ID, &item.Name, &item.Active)
	return &item, err
}

func GetBrands(orgID string, opts ListOptions) (Page[Brand], error) {

	return readPage(opts, listSource{
		columns: brandColumns, from: brandFrom,
		where:       "organization_id = ? AND deleted_at IS NULL",
		search:      likeColumns("name"),
		sorts:       map[string]string{"id": "id", "name": "name"},
		defaultSort: "name", id: "id", active: "active",
	}, scanBrand, orgID)
}

// GetBrand por id.
func GetBrand(orgID, id string) (*Brand, error) {
	b, err := scanBrand(db.DB.QueryRow(brandSelect+` WHERE organization_id = ? AND id = ? AND deleted_at IS NULL`, orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

// CountBrandModels cuenta los modelos que se darían de baja al eliminar la marca.
func CountBrandModels(orgID, id string) (int64, error) {
	var count int64
	err := db.DB.QueryRow(`SELECT (
		SELECT COUNT(*) FROM device_models m
		WHERE m.organization_id = b.organization_id AND m.brand_id = b.id AND m.deleted_at IS NULL
	) FROM brands b WHERE b.organization_id = ? AND b.id = ? AND b.deleted_at IS NULL`, orgID, id).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return count, err
}

// CreateBrand crea una marca.
func CreateBrand(orgID string, r BrandRequest) (*Brand, error) {
	name, err := validCatalogName(r.Name)
	if err != nil {
		return nil, err
	}
	id, err := insert(db.DB, `INSERT INTO brands (organization_id, name, active) VALUES (?,?,1)`, orgID, name)
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, Conflict("La marca ya existe.")
		}
		return nil, err
	}
	return GetBrand(orgID, id)
}

// UpdateBrand cambia el nombre.
func UpdateBrand(orgID, id string, r BrandRequest) (*Brand, error) {
	name, err := validCatalogName(r.Name)
	if err != nil {
		return nil, err
	}
	res, err := db.DB.Exec(`UPDATE brands SET name=? WHERE organization_id=? AND id=? AND deleted_at IS NULL`, name, orgID, id)
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, Conflict("La marca ya existe.")
		}
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return GetBrand(orgID, id)
}

// ── Modelos (dispositivos) ─────────────────────────────────────────────

// DeviceModel — tabla device_models (con el nombre de su marca).
type DeviceModel struct {
	ID        string `json:"id"`
	BrandID   string `json:"brandId"`
	BrandName string `json:"brandName"`
	Name      string `json:"name"`
	Active    bool   `json:"active"`
}

// ModelRequest — nombre + marca.
type ModelRequest struct {
	Name    string `json:"name"`
	BrandID string `json:"brandId"`
}

const modelColumns = `m.id, m.brand_id, COALESCE(b.name, ''), m.name, m.active`
const modelFrom = `device_models m LEFT JOIN brands b ON b.id = m.brand_id`
const modelSelect = "SELECT " + modelColumns + " FROM " + modelFrom

func scanDeviceModel(row interface{ Scan(...any) error }) (*DeviceModel, error) {
	var item DeviceModel
	err := row.Scan(&item.ID, &item.BrandID, &item.BrandName, &item.Name, &item.Active)
	return &item, err
}

func GetDeviceModels(orgID string, opts ListOptions) (Page[DeviceModel], error) {

	return readPage(opts, listSource{
		columns: modelColumns, from: modelFrom,
		where:       "m.organization_id = ? AND m.deleted_at IS NULL",
		search:      likeColumns("m.name", "b.name"),
		sorts:       map[string]string{"id": "m.id", "name": "m.name", "brand": "b.name"},
		defaultSort: "name", id: "m.id", active: "m.active",
	}, scanDeviceModel, orgID)
}

// GetDeviceModel por id.
func GetDeviceModel(orgID, id string) (*DeviceModel, error) {
	m, err := scanDeviceModel(db.DB.QueryRow(modelSelect+` WHERE m.organization_id = ? AND m.id = ? AND m.deleted_at IS NULL`, orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return m, err
}

func (r *ModelRequest) validate() (string, error) {
	name, err := validCatalogName(r.Name)
	if err != nil {
		return "", err
	}
	if !IsID(r.BrandID) {
		return "", Invalid("La marca es obligatoria.")
	}
	return name, nil
}

func lockModelBrand(tx *sql.Tx, orgID, brandID string) error {
	// La baja de una marca mantiene el bloqueo exclusivo hasta terminar la cascada.
	var found int
	err := tx.QueryRow(`SELECT 1 FROM brands
		WHERE organization_id = ? AND id = ? AND deleted_at IS NULL FOR SHARE`, orgID, brandID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return Invalid("La marca no pertenece a esta organización.")
	}
	return err
}

// CreateDeviceModel crea un modelo.
func CreateDeviceModel(orgID string, r ModelRequest) (*DeviceModel, error) {
	name, err := r.validate()
	if err != nil {
		return nil, err
	}
	var id string
	err = withTx(func(tx *sql.Tx) error {
		if err := lockModelBrand(tx, orgID, r.BrandID); err != nil {
			return err
		}
		var err error
		id, err = insert(tx, `INSERT INTO device_models (organization_id, brand_id, name, active) VALUES (?,?,?,1)`,
			orgID, r.BrandID, name)
		return err
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, Conflict("El modelo ya existe para esta marca.")
		}
		return nil, err
	}
	return GetDeviceModel(orgID, id)
}

// UpdateDeviceModel cambia nombre y marca.
func UpdateDeviceModel(orgID, id string, r ModelRequest) (*DeviceModel, error) {
	name, err := r.validate()
	if err != nil {
		return nil, err
	}
	err = withTx(func(tx *sql.Tx) error {
		if err := lockModelBrand(tx, orgID, r.BrandID); err != nil {
			return err
		}
		res, err := tx.Exec(`UPDATE device_models SET name=?, brand_id=? WHERE organization_id=? AND id=? AND deleted_at IS NULL`, name, r.BrandID, orgID, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, Conflict("El modelo ya existe para esta marca.")
		}
		return nil, err
	}
	return GetDeviceModel(orgID, id)
}

// ── Estado (activar / desactivar) de cualquier catálogo ────────────────

// catalogTables — tablas que se pueden activar/desactivar con SetCatalogStatus.
var catalogTables = map[string]string{
	"categories": "categories",
	"brands":     "brands",
	"models":     "device_models",
	"services":   "repair_services",
	"clients":    "customers",
	"suppliers":  "suppliers",
	"products":   "products",
}

// SetCatalogStatus activa o desactiva un registro de una de las tablas de arriba.
func SetCatalogStatus(kind, orgID, id string, active bool) error {
	table, ok := catalogTables[kind]
	if !ok {
		return errors.New("catálogo desconocido: " + kind)
	}
	if kind == "models" && active {
		return reactivateModel(orgID, id)
	}
	res, err := db.DB.Exec(`UPDATE `+table+` SET active=? WHERE organization_id=? AND id=? AND deleted_at IS NULL`, active, orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// reactivateModel — un modelo solo vuelve a estar activo si su marca lo está.
// La condición va en el mismo UPDATE para no competir con una baja de la marca.
func reactivateModel(orgID, id string) error {
	res, err := db.DB.Exec(`
		UPDATE device_models m
		JOIN brands b ON b.id = m.brand_id AND b.organization_id = m.organization_id
		SET m.active = 1
		WHERE m.organization_id = ? AND m.id = ? AND m.deleted_at IS NULL
		  AND b.active = 1 AND b.deleted_at IS NULL`, orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	var brandActive bool
	err = db.DB.QueryRow(`
		SELECT b.active AND b.deleted_at IS NULL
		FROM device_models m
		JOIN brands b ON b.id = m.brand_id
		WHERE m.organization_id = ? AND m.id = ? AND m.deleted_at IS NULL`, orgID, id).Scan(&brandActive)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !brandActive {
		return Conflict("Reactiva primero la marca del modelo.")
	}
	return nil
}
