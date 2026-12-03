package models

import "hook-repair/db"

// orgNameOrEmailTaken da 409 si otra organización ya usa ese nombre o ese email
// (la colación _ci ignora mayúsculas y acentos). exceptID excluye a la propia
// organización al editar.
func orgNameOrEmailTaken(name, email, exceptID string) error {
	var nameTaken, emailTaken bool
	err := db.DB.QueryRow(`SELECT
			EXISTS(SELECT 1 FROM organizations WHERE name = ? AND (? = '' OR id <> ?)),
			EXISTS(SELECT 1 FROM organizations WHERE email = ? AND (? = '' OR id <> ?))`,
		name, exceptID, exceptID, email, exceptID, exceptID).Scan(&nameTaken, &emailTaken)
	if err != nil {
		return err
	}
	if nameTaken {
		return Conflict("Ya existe una organización con ese nombre.")
	}
	if emailTaken {
		return Conflict("Ya existe una organización con ese email.")
	}
	return nil
}
