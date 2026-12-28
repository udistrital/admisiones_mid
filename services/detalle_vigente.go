package services

import (
	"fmt"
	"math"

	"github.com/astaxie/beego/logs"
)

// Un detalle_evaluacion no tiene restricción de unicidad: una inscripción puede quedar con varios activos para el mismo
// requisito del programa (recargas, o la ventana entre crear la evaluación nueva y desactivar la anterior). En todo lo
// que decide o muestra notas vale uno solo: el de Id mayor.

// idDeRelacion devuelve el Id de una relación que el CRUD puede mandar como número o como objeto {"Id": n}.
func idDeRelacion(v interface{}) string {
	if m, ok := v.(map[string]interface{}); ok {
		v = m["Id"]
	}
	return fmt.Sprintf("%v", v)
}

// detallesVigentes deja, por cada inscripción y requisito del programa, solo el detalle activo de Id mayor, en el orden
// en que llegaron. Descarta las entradas sin Id (el CRUD responde [{}] cuando no hay datos) y las inactivas.
func detallesVigentes(detalles []map[string]interface{}) []map[string]interface{} {
	clave := func(d map[string]interface{}) string {
		return idDeRelacion(d["InscripcionId"]) + "|" + idDeRelacion(d["RequisitoProgramaAcademicoId"])
	}
	utiles := func(d map[string]interface{}) (float64, bool) {
		id, ok := d["Id"].(float64)
		return id, ok && d["Activo"] != false
	}
	mayor := map[string]float64{}
	for _, d := range detalles {
		if id, ok := utiles(d); ok && id > mayor[clave(d)] {
			mayor[clave(d)] = id
		}
	}
	vigentes := make([]map[string]interface{}, 0, len(mayor))
	var ignorados []int
	for _, d := range detalles {
		id, ok := utiles(d)
		if !ok {
			continue
		}
		if id == mayor[clave(d)] {
			vigentes = append(vigentes, d)
		} else {
			ignorados = append(ignorados, int(id))
		}
	}
	if len(ignorados) > 0 {
		logs.Info("detalle_evaluacion ignorados porque hay uno más reciente para el mismo requisito:", ignorados)
	}
	return vigentes
}

// comoDetalles convierte una respuesta del CRUD decodificada sin tipo.
func comoDetalles(v interface{}) []map[string]interface{} {
	lista, _ := v.([]interface{})
	res := make([]map[string]interface{}, 0, len(lista))
	for _, e := range lista {
		if m, ok := e.(map[string]interface{}); ok {
			res = append(res, m)
		}
	}
	return res
}

// detallesDeRequisitosActivos quita los detalles cuyo requisito del programa no está en la lista de activos.
func detallesDeRequisitosActivos(detalles, requisitosPrograma []map[string]interface{}) []map[string]interface{} {
	activos := map[string]bool{}
	for _, r := range requisitosPrograma {
		if r["Activo"] == true {
			activos[fmt.Sprintf("%v", r["Id"])] = true
		}
	}
	res := make([]map[string]interface{}, 0, len(detalles))
	for _, d := range detalles {
		if activos[idDeRelacion(d["RequisitoProgramaAcademicoId"])] {
			res = append(res, d)
		}
	}
	return res
}

// sumarNotaRequisito es la nota final: la suma de las notas de los detalles, a dos decimales.
func sumarNotaRequisito(detalles []map[string]interface{}) float64 {
	total := 0.0
	for _, d := range detalles {
		nota, _ := d["NotaRequisito"].(float64)
		total += nota
	}
	return math.Round(total*100) / 100
}
