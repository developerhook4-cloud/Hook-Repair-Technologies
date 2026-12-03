package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"hook-repair/models"
)

const maxSearchQueryLength = 200

func listResponse[T any](c *gin.Context, entity string, query func(models.ListOptions) (models.Page[T], error)) {
	params := c.Request.URL.Query()
	opts := models.ListOptions{
		Page: 1, PageSize: models.DefaultPageSize,
		Query: strings.TrimSpace(params.Get("q")), Sort: params.Get("sort"),
	}
	if utf8.RuneCountInString(opts.Query) > maxSearchQueryLength {
		respondError(c, models.Invalid("La búsqueda no puede exceder %d caracteres.", maxSearchQueryLength), entity)
		return
	}
	for _, param := range []struct {
		name string
		dst  *int
	}{
		{"page", &opts.Page}, {"pageSize", &opts.PageSize},
	} {
		if params.Has(param.name) {
			value, err := strconv.Atoi(params.Get(param.name))
			if err != nil || value <= 0 {
				respondError(c, models.Invalid("%s debe ser un entero positivo.", param.name), entity)
				return
			}
			*param.dst = value
		}
	}
	if params.Has("active") {
		value := params.Get("active")
		if value != "true" && value != "false" {
			respondError(c, models.Invalid("active debe ser true o false."), entity)
			return
		}
		active := value == "true"
		opts.Active = &active
	}
	out, err := query(opts)
	if err != nil {
		respondError(c, err, entity)
		return
	}
	c.JSON(http.StatusOK, out)
}
