package services

// Cálculo de la nota final de los aspirantes: la suma de las notas vigentes de sus criterios. Quien no tiene todas las
// evaluaciones no se calcula y se informa; no impide calcular a los demás.

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/udistrital/utils_oas/requestresponse"
)

const (
	notaSinInscripcion = "sin_inscripcion"
	notaSinEvaluacion  = "sin_evaluacion"
	notaFaltanCriterio = "faltan_criterios"
	notaNoGuardada     = "no_se_pudo_guardar"
	notaSinComprobar   = "no_se_pudo_comprobar"
	notaAlteroCupo     = "cambio_el_tipo_de_cupo"
)

type clientesNotaFinal interface {
	escrituraInscripciones
	RequisitosPrograma(periodo, programa int) ([]map[string]interface{}, error)
	Detalles(periodo, programa int) ([]map[string]interface{}, error)
}

// CalcularPuntajeFinalDeAspirantes es el servicio detrás de PUT /v1/admision/calcular_nota.
func CalcularPuntajeFinalDeAspirantes(data []byte) requestresponse.APIResponse {
	var s struct {
		IdPersona []struct {
			Id interface{} `json:"Id"`
		} `json:"IdPersona"`
		IdPeriodo  interface{} `json:"IdPeriodo"`
		IdPrograma interface{} `json:"IdPrograma"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return requestresponse.APIResponseDTO(false, 400, nil, "Error al decodificar JSON")
	}
	periodo, errPeriodo := strconv.Atoi(fmt.Sprint(s.IdPeriodo))
	programa, errPrograma := strconv.Atoi(fmt.Sprint(s.IdPrograma))
	if errPeriodo != nil || errPrograma != nil || len(s.IdPersona) == 0 {
		return requestresponse.APIResponseDTO(false, 400, nil, "No data found")
	}
	var personas []int
	for _, p := range s.IdPersona {
		if id, ok := entero(p.Id); ok {
			personas = append(personas, id)
		}
	}
	return calcularNotas(periodo, programa, personas, nuevosClientesPuntajeMinimo(configPuntajeMinimo()))
}

func calcularNotas(periodo, programa int, personas []int, cli clientesNotaFinal) requestresponse.APIResponse {
	requisitos, err := cli.RequisitosPrograma(periodo, programa)
	if err != nil {
		return respuesta502(err, "No se pudo consultar los criterios del programa.")
	}
	suma := 0.0
	var requeridos []map[string]interface{}
	for _, r := range requisitos {
		if r["Activo"] != true {
			continue
		}
		peso, _ := r["PorcentajeGeneral"].(float64)
		suma += peso
		// un criterio sin peso no aporta al ponderado: no se exige su evaluación
		if criterio, ok := r["RequisitoId"].(map[string]interface{}); ok && peso > 0 {
			requeridos = append(requeridos, criterio)
		}
	}
	if suma != 100 {
		return requestresponse.APIResponseDTO(false, 400, nil, "La suma de los criterios no es igual a 100%")
	}
	inscripciones, err := cli.InscripcionesPrograma(periodo, programa)
	if err != nil {
		return respuesta502(err, "No se pudo consultar las inscripciones.")
	}
	detalles, err := cli.Detalles(periodo, programa)
	if err != nil {
		return respuesta502(err, "No se pudo consultar las evaluaciones.")
	}

	inscripcionDe := map[int]int{} // persona → inscripción activa más reciente
	for _, i := range inscripciones {
		persona, ok := entero(i["PersonaId"])
		id, okId := entero(i["Id"])
		if ok && okId && i["Activo"] == true && id > inscripcionDe[persona] {
			inscripcionDe[persona] = id
		}
	}
	detallesDe := map[string][]map[string]interface{}{}
	for _, d := range detallesDeRequisitosActivos(detallesVigentes(detalles), requisitos) {
		clave := idDeRelacion(d["InscripcionId"])
		detallesDe[clave] = append(detallesDe[clave], d)
	}

	respuesta := []map[string]interface{}{}
	var ids []int
	notas := map[int]float64{}
	posicion := map[int]int{}
	vistas := map[int]bool{}
	for _, persona := range personas {
		if vistas[persona] {
			continue
		}
		vistas[persona] = true
		fila := map[string]interface{}{"IdPersona": strconv.Itoa(persona)}
		respuesta = append(respuesta, fila)
		id := inscripcionDe[persona]
		if id == 0 {
			fila["Motivo"] = notaSinInscripcion
			continue
		}
		fila["IdInscripcion"] = strconv.Itoa(id)
		propios := detallesDe[strconv.Itoa(id)]
		if len(propios) == 0 {
			fila["Motivo"] = notaSinEvaluacion
			continue
		}
		if faltan := criteriosSinDetalle(requeridos, propios); len(faltan) > 0 {
			fila["Motivo"], fila["Faltan"] = notaFaltanCriterio, faltan
			continue
		}
		notas[id], posicion[id] = sumarNotaRequisito(propios), len(respuesta)-1
		ids = append(ids, id)
	}

	resultados := cambiarInscripciones(periodo, programa, ids, cli,
		func(id int, _ map[string]interface{}) (map[string]interface{}, func(map[string]interface{}) bool, bool) {
			quedo := func(g map[string]interface{}) bool { n, _ := g["NotaFinal"].(float64); return n == notas[id] }
			return map[string]interface{}{"NotaFinal": notas[id]}, quedo, true
		})
	for i, r := range resultados {
		fila := respuesta[posicion[ids[i]]]
		switch r {
		case cambioHecho:
			fila["NotaFinal"] = notas[ids[i]]
		case cambioDudoso:
			fila["Motivo"] = notaSinComprobar
		case cambioAlteroDe:
			fila["Motivo"] = notaAlteroCupo
		default:
			fila["Motivo"] = notaNoGuardada
		}
	}
	return requestresponse.APIResponseDTO(true, 200, respuesta)
}

// criteriosSinDetalle devuelve los nombres de los criterios con peso que no tienen evaluación.
func criteriosSinDetalle(requeridos, detalles []map[string]interface{}) []string {
	evaluados := map[string]bool{}
	for _, d := range detalles {
		rpa, _ := d["RequisitoProgramaAcademicoId"].(map[string]interface{})
		evaluados[idDeRelacion(rpa["RequisitoId"])] = true
	}
	var faltan []string
	for _, c := range requeridos {
		if !evaluados[fmt.Sprintf("%v", c["Id"])] {
			faltan = append(faltan, valorTexto(c["Nombre"]))
		}
	}
	return faltan
}
