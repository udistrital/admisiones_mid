package services

import (
	"reflect"
	"testing"
)

type fakeNota struct {
	*fakePuntaje
	criterios []map[string]interface{}
	notas     []map[string]interface{}
}

func (f fakeNota) RequisitosPrograma(int, int) ([]map[string]interface{}, error) {
	return f.criterios, nil
}
func (f fakeNota) Detalles(int, int) ([]map[string]interface{}, error) { return f.notas, nil }

func rpaNota(id, criterio int, nombre string, peso float64) map[string]interface{} {
	return map[string]interface{}{"Id": float64(id), "Activo": true, "PorcentajeGeneral": peso,
		"RequisitoId": map[string]interface{}{"Id": float64(criterio), "Nombre": nombre}}
}

func notaDe(id, inscripcion, rpa, criterio int, nota float64) map[string]interface{} {
	return map[string]interface{}{"Id": float64(id), "Activo": true, "InscripcionId": float64(inscripcion), "NotaRequisito": nota,
		"RequisitoProgramaAcademicoId": map[string]interface{}{"Id": float64(rpa), "RequisitoId": map[string]interface{}{"Id": float64(criterio)}}}
}

func escenarioNota() fakeNota {
	f := escenarioPuntaje()
	return fakeNota{f,
		[]map[string]interface{}{rpaNota(403, 1, "ICFES", 60), rpaNota(409, 63, "Entrevista", 40), rpaNota(404, 71, "Prueba icfes", 0)},
		[]map[string]interface{}{
			notaDe(1, 1, 403, 1, 30), notaDe(2, 1, 409, 63, 20), // completa
			notaDe(3, 2, 403, 1, 30),                                                     // falta la entrevista
			notaDe(4, 3, 403, 1, 10), notaDe(5, 3, 409, 63, 5), notaDe(6, 3, 403, 1, 40), // manda el de Id mayor
		}}
}

func filasNota(t *testing.T, f fakeNota, personas ...int) []map[string]interface{} {
	t.Helper()
	res := calcularNotas(79, 84, personas, f)
	if !res.Success {
		t.Fatal(res.Message)
	}
	return res.Data.([]map[string]interface{})
}

func TestNotaFinalSinNotaNoImpideLosDemas(t *testing.T) {
	f := escenarioNota()
	antes := copiaJSON(f.inscripciones[1])
	filas := filasNota(t, f, 1004, 1001, 1002, 1003, 999)
	if filas[0]["Motivo"] != notaSinEvaluacion || filas[1]["NotaFinal"] != 50.0 || filas[3]["NotaFinal"] != 45.0 || filas[4]["Motivo"] != notaSinInscripcion {
		t.Fatalf("%v", filas)
	}
	if filas[2]["Motivo"] != notaFaltanCriterio || !reflect.DeepEqual(filas[2]["Faltan"], []string{"Entrevista"}) {
		t.Fatalf("%v", filas[2])
	}
	antes["NotaFinal"] = 50.0
	if !reflect.DeepEqual(antes, f.inscripciones[1]) || len(f.escrituras) != 2 {
		t.Fatalf("cambió algo más que la nota final: %v %v", antes, f.inscripciones[1])
	}
}

func TestNotaFinalFallosPorPersona(t *testing.T) {
	f := escenarioNota()
	f.falloGuardar[1] = true
	filas := filasNota(t, f, 1001, 1003)
	if filas[0]["Motivo"] != notaNoGuardada || filas[1]["NotaFinal"] != 45.0 {
		t.Fatalf("%v", filas)
	}
}

func TestNotaFinalExigeQueLosPesosSumen100(t *testing.T) {
	f := escenarioNota()
	f.criterios = f.criterios[:1]
	if res := calcularNotas(79, 84, []int{1001}, f); res.Success || res.Status != 400 || len(f.escrituras) != 0 {
		t.Fatalf("%+v", res)
	}
}
