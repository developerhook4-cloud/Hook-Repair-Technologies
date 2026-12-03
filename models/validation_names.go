package models

import "regexp"

// personNamePattern — mismas letras que ui.rules.personName (ui.js): letras,
// marcas combinantes, espacios, puntos, apóstrofes y guiones. Rechaza <, >, dígitos, etc.
var personNamePattern = regexp.MustCompile(`^[\p{L}\p{M}\s.'’-]+$`)

// validPersonName dice si el nombre de una persona solo trae caracteres de nombre.
func validPersonName(name string) bool { return personNamePattern.MatchString(name) }
