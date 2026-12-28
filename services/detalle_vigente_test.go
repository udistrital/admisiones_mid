package services

import "testing"

func detalle(id, inscripcion, rpa int, nota float64, activo bool) map[string]interface{} {
	return map[string]interface{}{"Id": float64(id), "InscripcionId": float64(inscripcion),
		"RequisitoProgramaAcademicoId": map[string]interface{}{"Id": float64(rpa)}, "NotaRequisito": nota, "Activo": activo}
}

func TestDetallesVigentesUnoPorRequisitoElDeIdMayor(t *testing.T) {
	got := detallesVigentes([]map[string]interface{}{
		detalle(12, 1, 7, 40, true), detalle(10, 1, 7, 80, true), detalle(11, 1, 8, 5, true),
		detalle(13, 2, 7, 60, true), detalle(14, 1, 7, 99, false), {},
	})
	if len(got) != 3 || got[0]["Id"] != 12.0 || got[1]["Id"] != 11.0 || got[2]["Id"] != 13.0 {
		t.Fatalf("vigentes inesperados: %v", got)
	}
}

func TestSumaSoloRequisitosActivosYVigentes(t *testing.T) {
	requisitos := []map[string]interface{}{{"Id": 7.0, "Activo": true}, {"Id": 8.0, "Activo": false}}
	got := sumarNotaRequisito(detallesDeRequisitosActivos(detallesVigentes([]map[string]interface{}{
		detalle(10, 1, 7, 80, true), detalle(12, 1, 7, 40, true), detalle(11, 1, 8, 5, true),
	}), requisitos))
	if got != 40 {
		t.Fatalf("suma = %v, se esperaba 40", got)
	}
}

func TestDetallesVigentesRespuestaVacia(t *testing.T) {
	if got := detallesVigentes(comoDetalles([]interface{}{map[string]interface{}{}})); len(got) != 0 {
		t.Fatalf("se esperaba vacío: %v", got)
	}
}
