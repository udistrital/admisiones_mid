package services

import (
	"fmt"
	"strconv"
)

// faltanPorcentajesSubcriterios dice si el criterio tiene subcriterios y ninguno tiene porcentaje configurado. Con la
// misma regla que la pantalla de evaluación: con uno solo (o ninguno, que el CRUD responde como [{}]) se evalúa con una
// nota única.
func faltanPorcentajesSubcriterios(subcriterios []map[string]interface{}, porcentajeEspecifico map[string]interface{}) bool {
	if len(subcriterios) <= 1 {
		return false
	}
	areas, _ := porcentajeEspecifico["areas"].([]interface{})
	for _, area := range areas {
		datos, ok := area.(map[string]interface{})
		if !ok || datos["Id"] == nil {
			continue
		}
		if porcentaje, err := strconv.ParseFloat(fmt.Sprintf("%v", datos["Porcentaje"]), 64); err == nil && porcentaje > 0 {
			return false
		}
	}
	return true
}
