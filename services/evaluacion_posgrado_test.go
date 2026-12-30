package services

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/astaxie/beego"
)

// evaluarPosgrado responde a ConsultarEvaluacionDeAspirantes con servicios simulados. Cada inscripción es la de la
// persona del mismo número; detalles trae el cuerpo de detalle_evaluacion por inscripción y, si falta, va null,
// que es lo que responde el CRUD sin datos.
func evaluarPosgrado(t *testing.T, personas []string, detalles map[string]string) []map[string]interface{} {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		cuerpo := "null"
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "inscripcion":
			if strings.HasPrefix(q, "EstadoInscripcionId__Id:5,") {
				var l []string
				for _, p := range personas {
					l = append(l, `{"Id":`+p+`,"PersonaId":`+p+`}`)
				}
				cuerpo = "[" + strings.Join(l, ",") + "]"
			} else if strings.HasPrefix(q, "EstadoInscripcionId__Id:2,") {
				cuerpo = "[{}]"
			} else {
				p := strings.Split(strings.Split(q, "PersonaId:")[1], ",")[0]
				cuerpo = `[{"Id":` + p + `,"NotaFinal":0}]`
			}
		case "datos_identificacion":
			cuerpo = `[{"TerceroId":{"NombreCompleto":"Aspirante de prueba"}}]`
		case "requisito_programa_academico":
			cuerpo = `[{"Id":7,"PorcentajeGeneral":40,"RequisitoId":{"Nombre":"Entrevista","Asistencia":true}},
				{"Id":8,"PorcentajeGeneral":60,"RequisitoId":{"Nombre":"Hoja de vida","Asistencia":false}}]`
		case "detalle_evaluacion":
			if d, ok := detalles[strings.Split(strings.TrimPrefix(q, "InscripcionId:"), ",")[0]]; ok {
				cuerpo = d
			}
		}
		w.Write([]byte(cuerpo))
	}))
	t.Cleanup(srv.Close)
	for _, k := range []string{"InscripcionService", "TercerosService", "EvaluacionInscripcionService"} {
		anterior := beego.AppConfig.String(k)
		beego.AppConfig.Set(k, srv.URL+"/")
		clave := k
		t.Cleanup(func() { beego.AppConfig.Set(clave, anterior) })
	}

	res, _ := ConsultarEvaluacionDeAspirantes(79, 87, 2)
	if res.Status != 200 {
		t.Fatalf("status = %v, se esperaba 200", res.Status)
	}
	var data struct {
		Evaluaciones []map[string]interface{} `json:"evaluaciones"`
	}
	b, _ := json.Marshal(res.Data)
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatal(err)
	}
	return data.Evaluaciones
}

func detallePosgrado(id, rpa, nota, asistencia, calificacion string) string {
	porcentaje := map[string]string{"7": "40", "8": "60"}[rpa]
	texto, _ := json.Marshal(calificacion)
	return `{"Id":` + id + `,"InscripcionId":1,"Activo":true,"NotaRequisito":` + nota +
		`,"DetalleCalificacion":` + string(texto) + `,"RequisitoProgramaAcademicoId":{"Id":` + rpa +
		`,"PorcentajeGeneral":` + porcentaje + `,"RequisitoId":{"Asistencia":` + asistencia + `}}}`
}

func criteriosDe(e map[string]interface{}) []interface{} {
	l, _ := e["criterios"].([]interface{})
	return l
}

func TestEvaluadosPosgradoDetalleNull(t *testing.T) {
	got := evaluarPosgrado(t, []string{"1"}, nil)
	if len(got) != 1 || len(criteriosDe(got[0])) != 0 {
		t.Fatalf("se esperaba un aspirante sin criterios: %v", got)
	}
}

func TestEvaluadosPosgradoSinAsistenciaConservaLaNota(t *testing.T) {
	for _, calificacion := range []string{`{"areas":[]}`, `{}`, `null`, ``} {
		got := evaluarPosgrado(t, []string{"1"}, map[string]string{
			"1": "[" + detallePosgrado("10", "7", "32", "true", calificacion) + "]",
		})
		if len(got) != 1 || len(criteriosDe(got[0])) != 1 {
			t.Fatalf("%q: se perdió el criterio: %v", calificacion, got)
		}
		c := criteriosDe(got[0])[0].(map[string]interface{})
		if _, hay := c["asistencia"]; hay || c["NotaRequisito"] != 32.0 || c["porcentajeGeneral"] != 40.0 {
			t.Fatalf("%q: criterio = %v", calificacion, c)
		}
	}
}

func TestEvaluadosPosgradoMezclados(t *testing.T) {
	got := evaluarPosgrado(t, []string{"1", "2", "3"}, map[string]string{
		"1": "[" + detallePosgrado("10", "7", "32", "true", `{"asistencia":false}`) + "," +
			detallePosgrado("11", "8", "45", "false", `{}`) + "]",
		"3": "[{}]",
	})
	if len(got) != 3 || len(criteriosDe(got[0])) != 2 || len(criteriosDe(got[1])) != 0 || len(criteriosDe(got[2])) != 0 {
		t.Fatalf("evaluaciones = %v", got)
	}
	c := criteriosDe(got[0])[0].(map[string]interface{})
	if c["asistencia"] != false || c["NotaRequisito"] != 32.0 {
		t.Fatalf("criterio = %v", c)
	}
}
