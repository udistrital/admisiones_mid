package services

// Evaluación de pregrado: a quién se lista y qué puntaje global se conserva al calificar a mano — issue #398.

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/astaxie/beego/logs"
	"github.com/udistrital/utils_oas/requestresponse"
)

// listaEvaluacionPregrado es el tipo_lista de aspirantespor para pregrado; las demás listas son de posgrado.
const listaEvaluacionPregrado = 4

// ---------------------------------------------------------------------------------------------------------------
// Lista de aspirantes de la evaluación de pregrado (tipo_lista 4; las demás listas son de posgrado)

// inscritosPregrado son las inscripciones activas de pregrado en estado Inscrito, una por persona, en el orden en que llegan.
func inscritosPregrado(periodo, programa int, cli lectorInscritos) (personas []int, inscripcion map[int]map[string]interface{}, err error) {
	inscritos, err := cli.Inscritos(periodo, programa)
	if err != nil {
		return nil, nil, err
	}
	inscripcion = map[int]map[string]interface{}{}
	for _, i := range inscritos {
		if id, ok := entero(i["PersonaId"]); ok && esNuevoPregradoInscrito(i) && inscripcion[id] == nil {
			inscripcion[id] = i
			personas = append(personas, id)
		}
	}
	return personas, inscripcion, nil
}

type lectorInscritos interface {
	consultaPersonas
	Inscritos(periodo, programa int) ([]map[string]interface{}, error)
}

// nombresDe devuelve los nombres de las personas; si el servicio de terceros falla se listan sin nombre.
func nombresDe(cli consultaPersonas, ids []int) map[int]personaListado {
	personas, err := personasPorBloques(cli, ids)
	if err != nil {
		logs.Error("lista de evaluación de pregrado sin nombres:", err)
		return map[int]personaListado{}
	}
	return personas
}

// aspirantesPregrado son las personas con inscripción activa de pregrado en estado Inscrito, una vez cada una.
func aspirantesPregrado(periodo, programa int, cli lectorInscritos) ([]map[string]interface{}, error) {
	ids, _, err := inscritosPregrado(periodo, programa, cli)
	if err != nil {
		return nil, err
	}
	personas := nombresDe(cli, ids)
	var res []map[string]interface{}
	for _, id := range ids {
		res = append(res, map[string]interface{}{"Id": id, "Aspirantes": personas[id].Nombre})
	}
	return res, nil
}

// ---------------------------------------------------------------------------------------------------------------
// Tabla de evaluados de pregrado (GET aspirantes/evaluados con id_nivel 1; la de posgrado no pasa por aquí)

const nivelPregrado = 1

type lectorEvaluadosPregrado interface {
	lectorInscritos
	RequisitosPrograma(periodo, programa int) ([]map[string]interface{}, error)
	Detalles(periodo, programa int) ([]map[string]interface{}, error)
}

// evaluadosPregrado lista a los mismos inscritos que aspirantesPregrado, con la nota de cada criterio que tiene peso y
// la nota final. Quien no tiene ninguna evaluación sale sin criterios y sin nota final.
func evaluadosPregrado(periodo, programa int, cli lectorEvaluadosPregrado) requestresponse.APIResponse {
	requisitos, err := cli.RequisitosPrograma(periodo, programa)
	if err != nil {
		return respuesta502(err, "No se pudo consultar los criterios del programa.")
	}
	criterios := []map[string]interface{}{}
	pesos := map[string]map[string]interface{}{} // requisito del programa → datos de su columna
	for _, r := range requisitos {
		requisito, ok := r["RequisitoId"].(map[string]interface{})
		peso, _ := r["PorcentajeGeneral"].(float64)
		if r["Activo"] != true || !ok || peso <= 0 {
			continue
		}
		columna := map[string]interface{}{
			"Id": r["Id"], "Nombre": requisito["Nombre"], "CodigoAbreviacion": requisito["CodigoAbreviacion"],
			"Descripcion": requisito["Descripcion"], "Porcentaje": peso, "Asistencia": requisito["Asistencia"],
		}
		criterios = append(criterios, columna)
		pesos[fmt.Sprintf("%v", r["Id"])] = columna
	}
	if len(criterios) == 0 {
		return requestresponse.APIResponseDTO(false, 404, nil, "error: no se encontraron criterios de evaluación.")
	}
	ids, inscripcion, err := inscritosPregrado(periodo, programa, cli)
	if err != nil {
		return respuesta502(err, "No se pudo consultar las inscripciones.")
	}
	detalles, err := cli.Detalles(periodo, programa)
	if err != nil {
		return respuesta502(err, "No se pudo consultar las evaluaciones.")
	}
	detallesDe := map[string][]map[string]interface{}{}
	for _, d := range detallesDeRequisitosActivos(detallesVigentes(detalles), requisitos) {
		clave := idDeRelacion(d["InscripcionId"])
		detallesDe[clave] = append(detallesDe[clave], d)
	}
	nombres := nombresDe(cli, ids)
	evaluaciones := []map[string]interface{}{}
	for _, persona := range ids {
		propios := []map[string]interface{}{}
		for _, d := range detallesDe[idDeRelacion(inscripcion[persona]["Id"])] {
			columna := pesos[idDeRelacion(d["RequisitoProgramaAcademicoId"])]
			if columna == nil {
				continue
			}
			nota, _ := d["NotaRequisito"].(float64)
			propio := map[string]interface{}{"criterioId": columna["Id"], "NotaRequisito": nota, "porcentajeGeneral": columna["Porcentaje"]}
			if columna["Asistencia"] == true {
				var calificacion map[string]interface{}
				texto, _ := d["DetalleCalificacion"].(string)
				if json.Unmarshal([]byte(texto), &calificacion) == nil {
					if asistio, ok := calificacion["asistencia"].(bool); ok {
						propio["asistencia"] = asistio
					}
				}
			}
			propios = append(propios, propio)
		}
		var notaFinal interface{}
		if len(propios) > 0 {
			notaFinal = inscripcion[persona]["NotaFinal"]
		}
		evaluaciones = append(evaluaciones, map[string]interface{}{
			"terceroId": persona, "terceroNombre": nombres[persona].Nombre, "notaFinal": notaFinal, "criterios": propios,
		})
	}
	return requestresponse.APIResponseDTO(true, 200, map[string]interface{}{"criterios": criterios, "evaluaciones": evaluaciones})
}

// ---------------------------------------------------------------------------------------------------------------
// Conservar el puntaje global al calificar a mano

// globalAnterior devuelve el puntaje global de la evaluación previa más reciente que lo tenga; nil si ninguna.
func globalAnterior(previas []map[string]interface{}) interface{} {
	orden := append([]map[string]interface{}{}, previas...)
	id := func(d map[string]interface{}) float64 { n, _ := d["Id"].(float64); return n }
	sort.SliceStable(orden, func(a, b int) bool { return id(orden[a]) > id(orden[b]) })
	for _, d := range orden {
		var calificacion map[string]interface{}
		texto, _ := d["DetalleCalificacion"].(string)
		if json.Unmarshal([]byte(texto), &calificacion) != nil {
			continue
		}
		if g := puntajeGlobal(calificacion); g != nil {
			return g
		}
	}
	return nil
}

// ponerGlobalAnterior hace que el global del aspirante sea el que ya tenía: no se puede escribir a mano.
func ponerGlobalAnterior(aspirante map[string]interface{}, previas []map[string]interface{}) {
	delete(aspirante, "global")
	delete(aspirante, "GLOBAL")
	if g := globalAnterior(previas); g != nil {
		aspirante["global"] = g
	}
}
