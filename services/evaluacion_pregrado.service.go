package services

// Evaluación de pregrado: a quién se lista y qué puntaje global se conserva al calificar a mano — issue #398.

import (
	"encoding/json"
	"sort"

	"github.com/astaxie/beego/logs"
)

// listaEvaluacionPregrado es el tipo_lista de aspirantespor para pregrado; las demás listas son de posgrado.
const listaEvaluacionPregrado = 4

// ---------------------------------------------------------------------------------------------------------------
// Lista de aspirantes de la evaluación de pregrado (tipo_lista 4; las demás listas son de posgrado)

// aspirantesPregrado son las personas con inscripción activa de pregrado en estado Inscrito, una vez cada una.
func aspirantesPregrado(periodo, programa int, cli clientesPuntajeMinimo) ([]map[string]interface{}, error) {
	inscritos, err := cli.Inscritos(periodo, programa)
	if err != nil {
		return nil, err
	}
	var ids []int
	vistas := map[int]bool{}
	for _, i := range inscritos {
		if id, ok := entero(i["PersonaId"]); ok && esNuevoPregradoInscrito(i) && !vistas[id] {
			vistas[id] = true
			ids = append(ids, id)
		}
	}
	personas, err := personasPorBloques(cli, ids)
	if err != nil {
		logs.Error("lista de evaluación de pregrado sin nombres:", err)
		personas = map[int]personaListado{}
	}
	var res []map[string]interface{}
	for _, id := range ids {
		res = append(res, map[string]interface{}{"Id": id, "Aspirantes": personas[id].Nombre})
	}
	return res, nil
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
