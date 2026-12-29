package services

import (
	"reflect"
	"testing"
)

func TestNotasDelCriterio(t *testing.T) {
	icfes := criterioDeReporte(
		map[string]interface{}{"Id": 1.0, "PorcentajeGeneral": 60.0, "RequisitoId": map[string]interface{}{"Nombre": "ICFES"},
			"PorcentajeEspecifico": `{"areas":[{"Id":4,"Porcentaje":50,"Abreviación":"PLC"},{"Id":5,"Porcentaje":50,"Abreviación":"PMA"},{}]}`},
		[]map[string]interface{}{{"Id": 4.0, "Nombre": "Lectura"}},
	)
	if len(icfes.Areas) != 2 || icfes.Areas[0].Nombre != "Lectura" || icfes.Areas[1].Nombre != "PMA" {
		t.Fatalf("áreas mal armadas: %+v", icfes.Areas)
	}
	entrevista := criterioReporte{RequisitoProgramaId: "2", Nombre: "Entrevista"}
	detalle := func(rpa float64, nota interface{}, calificacion string) []map[string]interface{} {
		return []map[string]interface{}{{"RequisitoProgramaAcademicoId": map[string]interface{}{"Id": rpa}, "NotaRequisito": nota, "DetalleCalificacion": calificacion}}
	}
	casos := []struct {
		nombre   string
		criterio criterioReporte
		detalles []map[string]interface{}
		puntajes []interface{}
		nota     interface{}
	}{
		{"por Id", icfes, detalle(1, "24.00", `{"areas":[{"Id":5,"Puntaje":50},{"Id":4,"Puntaje":"40"}]}`), []interface{}{40.0, 50.0}, 24.0},
		{"por título", icfes, detalle(1, 40.0, `{"areas":[{"Titulo":"PLC","Puntaje":40}],"global":"200"}`), []interface{}{40.0, nil}, 40.0},
		{"sin áreas", entrevista, detalle(2, 28.0, `{"asistencia":true,"areas":[{"Id":2,"Titulo":"Puntuacion","Puntaje":70}]}`), []interface{}{70.0}, 28.0},
		{"registro vacío", entrevista, detalle(2, 0.0, `{"areas":[{"Id":2,"Puntaje":null}]}`), []interface{}{nil}, nil},
		{"cero calificado", entrevista, detalle(2, 0.0, `{"areas":[{"Id":2,"Puntaje":0}]}`), []interface{}{0.0}, 0.0},
		{"sin evaluación", icfes, detalle(9, 10.0, `{}`), []interface{}{nil, nil}, nil},
	}
	for _, caso := range casos {
		puntajes, nota := notasDelCriterio(caso.criterio, caso.detalles)
		if !reflect.DeepEqual(puntajes, caso.puntajes) || nota != caso.nota {
			t.Errorf("%s: se esperaba %v/%v y se obtuvo %v/%v", caso.nombre, caso.puntajes, caso.nota, puntajes, nota)
		}
	}
}
