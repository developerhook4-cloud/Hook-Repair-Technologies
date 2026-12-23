package models

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// ── Clientes ───────────────────────────────────────────────────────────

// CustomerType: 0 = Público ("public" en la base), 1 = Distribuidor ("distributor").
type CustomerType int

const (
	CustomerPublic      CustomerType = 0
	CustomerDistributor CustomerType = 1
)

// UnmarshalJSON acepta 0/1 o "Public"/"Distributor".
func (t *CustomerType) UnmarshalJSON(b []byte) error {
	var n int
	if err := json.Unmarshal(b, &n); err == nil {
		if n != 0 && n != 1 {
			return Invalid("customerType no es válido.")
		}
		*t = CustomerType(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return Invalid("customerType no es válido.")
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "public", "0":
		*t = CustomerPublic
	case "distributor", "1":
		*t = CustomerDistributor
	default:
		return Invalid("customerType no es válido.")
	}
	return nil
}

func (t CustomerType) dbValue() string {
	if t == CustomerDistributor {
		return "distributor"
	}
	return "public"
}

func customerTypeFromDB(s string) CustomerType {
	if strings.EqualFold(s, "distributor") {
		return CustomerDistributor
	}
	return CustomerPublic
}

// NullableAddress — dirección que puede venir en null.
type NullableAddress struct {
	Address *string `json:"address"`
	// Neighborhood — colonia (KAN-102).
	Neighborhood *string `json:"neighborhood"`
	City         *string `json:"city"`
	State        *string `json:"state"`
	PostCode     *string `json:"postCode"`
	Country      *string `json:"country"`
}

// Client — tabla customers.
type Client struct {
	ID               string           `json:"id"`
	Name             string           `json:"name"`
	CustomerType     CustomerType     `json:"customerType"`
	Phone1           string           `json:"phone1"`
	Phone2           *string          `json:"phone2"`
	Phones           []Phone          `json:"phones"` // todos los teléfonos (KAN-101)
	LegalName        *string          `json:"legalName"`
	Email            *string          `json:"email"`
	Address          *NullableAddress `json:"address"`
	TitularName      *string          `json:"titularName"`
	AuthorizedPeople []string         `json:"authorizedPeople"`
	Rfc              *string          `json:"rfc"`
	TaxRegime        *string          `json:"taxRegime"`
	ExpenseType      *string          `json:"expenseType"`
	Active           bool             `json:"active"`
}

// ClientRequest — cuerpo para crear/editar un cliente.
type ClientRequest struct {
	Name             *string          `json:"name"`
	CustomerType     CustomerType     `json:"customerType"`
	Phone1           *string          `json:"phone1"`
	Phone2           *string          `json:"phone2"`
	LegalName        *string          `json:"legalName"`
	Email            *string          `json:"email"`
	Address          *NullableAddress `json:"address"`
	TitularName      *string          `json:"titularName"`
	AuthorizedPeople []string         `json:"authorizedPeople"`
	Rfc              *string          `json:"rfc"`
	TaxRegime        *string          `json:"taxRegime"`
	ExpenseType      *string          `json:"expenseType"`
	// Phones — teléfonos múltiples (KAN-101). Si no viene, se usan phone1 / phone2.
	Phones []Phone `json:"phones"`

	phones       []Phone         // lista ya validada (la llena validate)
	storedPhones map[string]bool // teléfonos ya guardados (solo al editar)
}

func strVal(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// maxClientNameLen — igual que MAX_CLIENT_NAME en static/js/settings/clients-form.js.
const maxClientNameLen = 150

// Topes de las personas autorizadas de un cliente.
const (
	maxAuthorizedPeople    = 20
	maxAuthorizedPersonLen = 150
)

func validatePeople(people []string) error {
	if len(people) > maxAuthorizedPeople {
		return Invalid("Solo se permiten hasta %d personas autorizadas.", maxAuthorizedPeople)
	}
	for _, p := range people {
		if runeLen(strings.TrimSpace(p)) > maxAuthorizedPersonLen {
			return Invalid("El nombre de una persona autorizada no puede pasar de %d caracteres.", maxAuthorizedPersonLen)
		}
	}
	return nil
}

// validate — reglas del cliente.
func (r *ClientRequest) validate() error {
	name := strVal(r.Name)
	if name == "" || runeLen(name) > maxClientNameLen {
		return Invalid("El nombre debe tener entre 1 y %d caracteres.", maxClientNameLen)
	}
	// Los teléfonos se guardan solo con dígitos (y "+" al inicio): KAN-145.
	var err error
	r.phones, err = resolvePhones(r.Phones, strVal(r.Phone1), strVal(r.Phone2),
		phoneRules{required: true, label1: "teléfono", label2: "celular", kind2: "celular", stored: r.storedPhones})
	if err != nil {
		return err
	}
	// phone1 / phone2 se mantienen iguales a los dos primeros números.
	p1, p2 := legacyPhones(r.phones)
	r.Phone1, r.Phone2 = &p1, &p2
	if e := strVal(r.Email); e != "" && (runeLen(e) > 254 || !IsEmail(e)) {
		return Invalid("El email debe ser válido (máximo 254 caracteres).")
	}
	// Largos de las columnas de customers (db/schema.sql).
	for _, f := range []struct {
		label string
		v     *string
	}{
		{"La razón social", r.LegalName}, {"El titular", r.TitularName},
		{"El régimen fiscal", r.TaxRegime}, {"El uso de CFDI", r.ExpenseType},
	} {
		if runeLen(strVal(f.v)) > 200 {
			return Invalid("%s no puede pasar de 200 caracteres.", f.label)
		}
	}
	// Facturación: si trae cualquiera de los datos fiscales, se piden los tres.
	rfc := strings.ToUpper(strVal(r.Rfc))
	if rfc != "" || strVal(r.TaxRegime) != "" || strVal(r.ExpenseType) != "" {
		if rfc == "" || strVal(r.TaxRegime) == "" || strVal(r.ExpenseType) == "" {
			return Invalid("Para facturar se necesitan el RFC, el régimen fiscal y el uso de CFDI.")
		}
		if !ValidRFC(rfc) {
			return Invalid("El RFC no es válido: deben ser 12 caracteres (persona moral) o 13 (persona física), con el formato del SAT.")
		}
		r.Rfc = &rfc
	}
	if a := r.Address; a != nil {
		for _, v := range []*string{a.Address, a.Neighborhood, a.City, a.State, a.PostCode, a.Country} {
			if runeLen(strVal(v)) > 500 {
				return Invalid("Los campos de la dirección no pueden pasar de 500 caracteres.")
			}
		}
	}
	return validatePeople(r.AuthorizedPeople)
}

func cleanPeople(in []string) any {
	if in == nil {
		return nil
	}
	out := []string{}
	for _, p := range in {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return toJSON(out)
}

func addrField(a *NullableAddress, pick func(*NullableAddress) *string) any {
	if a == nil {
		return nil
	}
	return trimOrNil(pick(a))
}

const clientColumns = `id, name, customer_type, phone1, phone2, legal_name, email,
	       address, neighborhood, city, state, post_code, country,
	       titular_name, authorized_people, rfc, tax_regime, expense_type, active`
const clientFrom = `customers`

func scanClient(sc interface{ Scan(...any) error }) (*Client, error) {
	var c Client
	var ctype string
	var p2, legal, email, a, nb, ci, st, pc, co, titular, people, rfc, tax, exp sql.NullString
	if err := sc.Scan(&c.ID, &c.Name, &ctype, &c.Phone1, &p2, &legal, &email, &a, &nb, &ci, &st, &pc, &co,
		&titular, &people, &rfc, &tax, &exp, &c.Active); err != nil {
		return nil, err
	}
	c.CustomerType = customerTypeFromDB(ctype)
	c.Phone2, c.LegalName, c.Email = nullStr(p2), nullStr(legal), nullStr(email)
	c.TitularName, c.Rfc, c.TaxRegime, c.ExpenseType = nullStr(titular), nullStr(rfc), nullStr(tax), nullStr(exp)
	if people.Valid {
		c.AuthorizedPeople = jsonList(people)
	}
	if a.Valid || nb.Valid || ci.Valid || st.Valid || pc.Valid || co.Valid {
		c.Address = &NullableAddress{Address: nullStr(a), Neighborhood: nullStr(nb), City: nullStr(ci), State: nullStr(st), PostCode: nullStr(pc), Country: nullStr(co)}
	}
	return &c, nil
}

func loadContactPhones[T any](owner string, items []*T, fields func(*T) (string, *[]Phone)) error {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i], _ = fields(item)
	}
	phones, err := loadPhones(owner, ids)
	if err != nil {
		return err
	}
	for i, item := range items {
		_, destination := fields(item)
		*destination = phones[ids[i]]
	}
	return nil
}

func clientPhoneFields(item *Client) (string, *[]Phone) {
	return item.ID, &item.Phones
}

var clientSource = listSource{
	columns: clientColumns, from: clientFrom,
	where:       "organization_id = ? AND deleted_at IS NULL",
	search:      likeColumns("CAST(id AS CHAR)", "name", "phone1", "email"),
	sorts:       map[string]string{"id": "id", "name": "name", "type": "customer_type = 'distributor'", "email": "email"},
	defaultSort: "name", id: "id", active: "active",
}

func GetClients(orgID string, opts ListOptions) (Page[Client], error) {
	out, err := readPage(opts, clientSource, scanClient, orgID)
	if err != nil {
		return out, err
	}
	err = loadContactPhones(ownerCustomer, itemPointers(out.Items), clientPhoneFields)
	return out, err
}

// GetClient por id.
func GetClient(orgID, id string) (*Client, error) {
	c, err := getCatalogRow(clientSource, scanClient, orgID, id)
	if err != nil {
		return nil, err
	}
	if err := loadContactPhones(ownerCustomer, []*Client{c}, clientPhoneFields); err != nil {
		return nil, err
	}
	return c, nil
}

func (r *ClientRequest) args() []any {
	a := r.Address
	return []any{
		r.CustomerType.dbValue(), strVal(r.Name), strVal(r.Phone1), trimOrNil(r.Phone2), trimOrNil(r.LegalName), trimOrNil(r.Email),
		addrField(a, func(x *NullableAddress) *string { return x.Address }),
		addrField(a, func(x *NullableAddress) *string { return x.Neighborhood }),
		addrField(a, func(x *NullableAddress) *string { return x.City }),
		addrField(a, func(x *NullableAddress) *string { return x.State }),
		addrField(a, func(x *NullableAddress) *string { return x.PostCode }),
		addrField(a, func(x *NullableAddress) *string { return x.Country }),
		trimOrNil(r.TitularName), cleanPeople(r.AuthorizedPeople), trimOrNil(r.Rfc), trimOrNil(r.TaxRegime), trimOrNil(r.ExpenseType),
	}
}

type contactIdentity struct {
	table, field, conflict string
}

var (
	clientIdentity   = contactIdentity{"customers", "phone1", "Ya existe un cliente con el mismo nombre y teléfono principal."}
	supplierIdentity = contactIdentity{"suppliers", "email", "Ya existe un proveedor con el mismo nombre y correo electrónico."}
)

func (k contactIdentity) check(tx *sql.Tx, orgID, id, name, value string) error {
	// Las escrituras de contactos de una organización comparten este bloqueo.
	// Así dos peticiones concurrentes no validan el mismo par a la vez.
	var found int
	err := tx.QueryRow(`SELECT 1 FROM organizations WHERE id = ? FOR UPDATE`, orgID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	if id != "" {
		var unchanged bool
		err := tx.QueryRow(`SELECT name = ? AND `+k.field+` = ? FROM `+k.table+`
			WHERE organization_id = ? AND id = ? AND deleted_at IS NULL FOR UPDATE`,
			name, value, orgID, id).Scan(&unchanged)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		// Se pueden editar los otros campos de duplicados que ya existían.
		if unchanged {
			return nil
		}
	}

	var taken bool
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM `+k.table+`
		WHERE organization_id = ? AND deleted_at IS NULL AND name = ? AND `+k.field+` = ?)`,
		orgID, name, value).Scan(&taken)
	if err != nil {
		return err
	}
	if taken {
		return Conflict("%s", k.conflict)
	}
	return nil
}

// CreateClient crea un cliente.
func CreateClient(orgID string, r ClientRequest) (*Client, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	args := append([]any{orgID}, r.args()...)
	var id string
	err := withTx(func(tx *sql.Tx) error {
		if err := clientIdentity.check(tx, orgID, "", strVal(r.Name), strVal(r.Phone1)); err != nil {
			return err
		}
		var err error
		id, err = insert(tx, `INSERT INTO customers
			(organization_id, customer_type, name, phone1, phone2, legal_name, email,
			 address, neighborhood, city, state, post_code, country,
			 titular_name, authorized_people, rfc, tax_regime, expense_type, active)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`, args...)
		if err != nil {
			return err
		}
		return savePhones(tx, ownerCustomer, orgID, id, r.phones)
	})
	if err != nil {
		return nil, err
	}
	return GetClient(orgID, id)
}

// UpdateClient edita un cliente.
func UpdateClient(orgID, id string, r ClientRequest) (*Client, error) {
	var err error
	if r.storedPhones, err = storedPhoneDigits(ownerCustomer, orgID, id); err != nil {
		return nil, err
	}
	if err := r.validate(); err != nil {
		return nil, err
	}
	args := append(r.args(), id, orgID)
	err = withTx(func(tx *sql.Tx) error {
		if err := clientIdentity.check(tx, orgID, id, strVal(r.Name), strVal(r.Phone1)); err != nil {
			return err
		}
		if err := updateCatalogRow(tx, `UPDATE customers SET
			customer_type=?, name=?, phone1=?, phone2=?, legal_name=?, email=?,
			address=?, neighborhood=?, city=?, state=?, post_code=?, country=?,
			titular_name=?, authorized_people=?, rfc=?, tax_regime=?, expense_type=?
		WHERE id=? AND organization_id=? AND deleted_at IS NULL`, args...); err != nil {
			return err
		}
		return savePhones(tx, ownerCustomer, orgID, id, r.phones)
	})
	if err != nil {
		return nil, err
	}
	return GetClient(orgID, id)
}

// ── Proveedores ────────────────────────────────────────────────────────

// Supplier — tabla suppliers.
type Supplier struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Phone1 string  `json:"phone1"`
	Phone2 *string `json:"phone2"`
	Phones []Phone `json:"phones"` // todos los teléfonos (KAN-101)
	Email  string  `json:"email"`
	Active bool    `json:"active"`
}

// SupplierRequest — cuerpo para crear/editar un proveedor.
type SupplierRequest struct {
	Name   *string `json:"name"`
	Phone1 *string `json:"phone1"`
	Phone2 *string `json:"phone2"`
	Email  *string `json:"email"`
	// Phones — teléfonos múltiples (KAN-101). Si no viene, se usan phone1 / phone2.
	Phones []Phone `json:"phones"`

	phones       []Phone         // lista ya validada (la llena validate)
	storedPhones map[string]bool // teléfonos ya guardados (solo al editar)
}

func (r *SupplierRequest) validate() error {
	name := strVal(r.Name)
	if name == "" || runeLen(name) > 200 {
		return Invalid("El nombre debe tener entre 1 y 200 caracteres.")
	}
	// Los teléfonos se guardan solo con dígitos (y "+" al inicio): KAN-145.
	var err error
	r.phones, err = resolvePhones(r.Phones, strVal(r.Phone1), strVal(r.Phone2),
		phoneRules{required: true, label1: "teléfono", label2: "teléfono alternativo", kind2: "fijo", stored: r.storedPhones})
	if err != nil {
		return err
	}
	// phone1 / phone2 se mantienen iguales a los dos primeros números.
	p1, p2 := legacyPhones(r.phones)
	r.Phone1, r.Phone2 = &p1, &p2
	e := strVal(r.Email)
	if e == "" {
		return Invalid("El email es obligatorio.")
	}
	if runeLen(e) > 254 || !IsEmail(e) {
		return Invalid("El email debe ser válido (máximo 254 caracteres).")
	}
	return nil
}

const supplierColumns = `id, name, phone1, phone2, email, active`
const supplierFrom = `suppliers`

func scanSupplier(sc interface{ Scan(...any) error }) (*Supplier, error) {
	var s Supplier
	var p2 sql.NullString
	if err := sc.Scan(&s.ID, &s.Name, &s.Phone1, &p2, &s.Email, &s.Active); err != nil {
		return nil, err
	}
	s.Phone2 = nullStr(p2)
	return &s, nil
}

func supplierPhoneFields(item *Supplier) (string, *[]Phone) {
	return item.ID, &item.Phones
}

var supplierSource = listSource{
	columns: supplierColumns, from: supplierFrom,
	where:       "organization_id = ? AND deleted_at IS NULL",
	search:      likeColumns("CAST(id AS CHAR)", "name", "email", "phone1"),
	sorts:       map[string]string{"id": "id", "name": "name", "email": "email"},
	defaultSort: "name", id: "id", active: "active",
}

func GetSuppliers(orgID string, opts ListOptions) (Page[Supplier], error) {
	out, err := readPage(opts, supplierSource, scanSupplier, orgID)
	if err != nil {
		return out, err
	}
	err = loadContactPhones(ownerSupplier, itemPointers(out.Items), supplierPhoneFields)
	return out, err
}

// GetSupplier por id.
func GetSupplier(orgID, id string) (*Supplier, error) {
	s, err := getCatalogRow(supplierSource, scanSupplier, orgID, id)
	if err != nil {
		return nil, err
	}
	if err := loadContactPhones(ownerSupplier, []*Supplier{s}, supplierPhoneFields); err != nil {
		return nil, err
	}
	return s, nil
}

// CreateSupplier crea un proveedor.
func CreateSupplier(orgID string, r SupplierRequest) (*Supplier, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	var id string
	err := withTx(func(tx *sql.Tx) error {
		if err := supplierIdentity.check(tx, orgID, "", strVal(r.Name), strVal(r.Email)); err != nil {
			return err
		}
		var err error
		id, err = insert(tx, `INSERT INTO suppliers (organization_id, name, phone1, phone2, email, active)
			VALUES (?,?,?,?,?,1)`, orgID, strVal(r.Name), strVal(r.Phone1), trimOrNil(r.Phone2), strVal(r.Email))
		if err != nil {
			return err
		}
		return savePhones(tx, ownerSupplier, orgID, id, r.phones)
	})
	if err != nil {
		return nil, err
	}
	return GetSupplier(orgID, id)
}

// UpdateSupplier edita un proveedor.
func UpdateSupplier(orgID, id string, r SupplierRequest) (*Supplier, error) {
	var err error
	if r.storedPhones, err = storedPhoneDigits(ownerSupplier, orgID, id); err != nil {
		return nil, err
	}
	if err := r.validate(); err != nil {
		return nil, err
	}
	err = withTx(func(tx *sql.Tx) error {
		if err := supplierIdentity.check(tx, orgID, id, strVal(r.Name), strVal(r.Email)); err != nil {
			return err
		}
		if err := updateCatalogRow(tx, `UPDATE suppliers SET name=?, phone1=?, phone2=?, email=? WHERE organization_id=? AND id=? AND deleted_at IS NULL`,
			strVal(r.Name), strVal(r.Phone1), trimOrNil(r.Phone2), strVal(r.Email), orgID, id); err != nil {
			return err
		}
		return savePhones(tx, ownerSupplier, orgID, id, r.phones)
	})
	if err != nil {
		return nil, err
	}
	return GetSupplier(orgID, id)
}
