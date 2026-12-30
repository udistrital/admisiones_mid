package services

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestListaDeEvaluacionDePregrado(t *testing.T) {
	f := escenarioPuntaje()
	f.inscripciones[2]["PersonaId"] = float64(1001) // repetida
	f.inscripciones[3]["Activo"] = false
	filas, err := aspirantesPregrado(79, 84, f)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int
	for _, fila := range filas {
		ids = append(ids, fila["Id"].(int))
	}
	// fuera: 3 (inactiva), 6 (Admitida), 7 (solicitada), 8 (posgrado)
	if !reflect.DeepEqual(ids, []int{1001, 1004, 1005, 1009}) || filas[0]["Aspirantes"] != "PERSONA 1001" {
		t.Fatalf("%v", filas)
	}
	consulta := consultaInscritosPregrado(79, 84)
	for _, parte := range []string{"Activo:true", "PeriodoId:79", "ProgramaAcademicoId:84", "EstadoInscripcionId.Id:5", "TipoInscripcionId.CodigoAbreviacion:NUEPRE"} {
		if !strings.Contains(consulta, parte) {
			t.Errorf("falta %s en %s", parte, consulta)
		}
	}
}

func TestCalificarAManoConservaElGlobal(t *testing.T) {
	config := map[string]interface{}{"areas": []interface{}{map[string]interface{}{"Id": 4.0, "Porcentaje": 100.0}}}
	casos := []struct {
		nombre  string
		previas []map[string]interface{}
		enviado interface{}
		global  interface{}
	}{
		{"conserva el número", []map[string]interface{}{icfes(1, `{"global":320}`)}, nil, 320.0},
		{"conserva el texto y GLOBAL", []map[string]interface{}{icfes(1, `{"GLOBAL":"310"}`)}, nil, 310.0},
		{"manda la más reciente que lo tenga", []map[string]interface{}{icfes(1, `{"global":100}`), icfes(3, `{"areas":[]}`), icfes(2, `{"global":200}`)}, nil, 200.0},
		{"no se puede escribir a mano", []map[string]interface{}{icfes(1, `{"global":320}`)}, 500.0, 320.0},
		{"sin global previo no se inventa", nil, 500.0, nil},
	}
	for _, c := range casos {
		aspirante := map[string]interface{}{"subcriterios": []interface{}{map[string]interface{}{"criterioId": 4.0, "puntaje": 60.0, "titulo": "PLC"}}}
		if c.enviado != nil {
			aspirante["global"] = c.enviado
		}
		ponerGlobalAnterior(aspirante, c.previas)
		_, detalle := calcularPonderadoConSubcriterios(100.0, config, aspirante, false)
		var calificacion map[string]interface{}
		if err := json.Unmarshal([]byte(strings.ReplaceAll(detalle, "<nil>", "null")), &calificacion); err != nil {
			t.Fatal(c.nombre, err)
		}
		if calificacion["global"] != c.global {
			t.Errorf("%s: %v, se esperaba %v", c.nombre, calificacion["global"], c.global)
		}
	}
}

func TestEvaluadosDePregrado(t *testing.T) {
	f := escenarioPuntaje()
	// 1001 con ICFES y nota final; 1002 con una evaluación vieja reemplazada; 1003 sin evaluaciones
	f.inscripciones[1]["NotaFinal"] = 29.9
	nota := fakeNota{fakePuntaje: f,
		criterios: []map[string]interface{}{rpaNota(403, 1, "ICFES", 100), rpaNota(404, 71, "Prueba icfes", 0)},
		notas: []map[string]interface{}{
			notaDe(1, 1, 403, 1, 29.9),
			notaDe(2, 2, 403, 1, 10), notaDe(3, 2, 403, 1, 35),
			notaDe(4, 2, 404, 71, 99), // criterio sin peso: no tiene columna
		}}
	lista, err := aspirantesPregrado(79, 84, f)
	if err != nil {
		t.Fatal(err)
	}
	r := evaluadosPregrado(79, 84, nota)
	if !r.Success || r.Status != 200 {
		t.Fatalf("%+v", r)
	}
	datos := r.Data.(map[string]interface{})
	if c := datos["criterios"].([]map[string]interface{}); len(c) != 1 || c[0]["Nombre"] != "ICFES" {
		t.Fatalf("columnas: %v", c)
	}
	filas := datos["evaluaciones"].([]map[string]interface{})
	if len(filas) != len(lista) {
		t.Fatalf("la tabla tiene %d filas y la lista %d", len(filas), len(lista))
	}
	for i, fila := range filas {
		if fila["terceroId"] != lista[i]["Id"] || fila["terceroNombre"] != lista[i]["Aspirantes"] {
			t.Errorf("fila %d: %v no es %v", i, fila, lista[i])
		}
	}
	criterios := func(i int) []map[string]interface{} { return filas[i]["criterios"].([]map[string]interface{}) }
	if filas[0]["notaFinal"] != 29.9 || len(criterios(0)) != 1 || criterios(0)[0]["NotaRequisito"] != 29.9 {
		t.Errorf("con ICFES: %v", filas[0])
	}
	if len(criterios(1)) != 1 || criterios(1)[0]["NotaRequisito"] != 35.0 {
		t.Errorf("manda la evaluación vigente: %v", filas[1])
	}
	if filas[2]["notaFinal"] != nil || len(criterios(2)) != 0 {
		t.Errorf("sin notas va vacío: %v", filas[2])
	}
}
