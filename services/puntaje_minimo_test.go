package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
)

type fakePuntaje struct {
	requisitos     []map[string]interface{}
	inscripciones  map[int]map[string]interface{}
	orden          []int
	detalles       map[int][]map[string]interface{}
	falloLectura   error
	consultas      int
	mu             sync.Mutex
	falloComprobar bool
	falloGuardar   map[int]bool
	pierdeCupo     bool
	escrituras     []map[string]interface{}
}

func (f *fakePuntaje) RequisitosPrograma(int, int) ([]map[string]interface{}, error) {
	return f.requisitos, nil
}

// Inscritos devuelve todo, sin filtrar: el servicio no debe fiarse de la consulta.
func (f *fakePuntaje) Inscritos(int, int) ([]map[string]interface{}, error) {
	var res []map[string]interface{}
	for _, id := range f.orden {
		res = append(res, copiaJSON(f.inscripciones[id]))
	}
	return res, nil
}

// DetallesIcfes devuelve en bloque los de todas las inscripciones.
func (f *fakePuntaje) DetallesIcfes(int, int) ([]map[string]interface{}, error) {
	f.consultas++
	var res []map[string]interface{}
	for id, lista := range f.detalles {
		for _, d := range lista {
			d = copiaJSON(d)
			d["InscripcionId"] = float64(id)
			res = append(res, d)
		}
	}
	return res, f.falloLectura
}

func (f *fakePuntaje) InscripcionesPrograma(p, pr int) ([]map[string]interface{}, error) {
	if f.falloComprobar {
		return nil, errors.New("caído")
	}
	return f.Inscritos(p, pr)
}

func (f *fakePuntaje) Inscripcion(id int) (map[string]interface{}, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return copiaJSON(f.inscripciones[id]), nil
}

func (f *fakePuntaje) GuardarInscripcion(id int, cuerpo map[string]interface{}) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.falloGuardar[id] {
		return errors.New("respondió 500")
	}
	guardado := copiaJSON(cuerpo)
	f.escrituras = append(f.escrituras, guardado)
	f.inscripciones[id] = copiaJSON(cuerpo)
	if f.pierdeCupo {
		f.inscripciones[id]["TipoCupo"] = float64(0)
	}
	return nil
}

func (f *fakePuntaje) Personas(ids []int) (map[int]personaListado, error) {
	res := map[int]personaListado{}
	for _, id := range ids {
		res[id] = personaListado{Nombre: fmt.Sprintf("PERSONA %d", id), Documentos: []string{fmt.Sprint(id)}}
	}
	return res, nil
}

func copiaJSON(m map[string]interface{}) map[string]interface{} {
	b, _ := json.Marshal(m)
	var res map[string]interface{}
	_ = json.Unmarshal(b, &res)
	return res
}

func criterioPuntaje(minimo interface{}, examen, activo, criterioActivo bool) map[string]interface{} {
	return map[string]interface{}{"Activo": activo, "PuntajeMinimoExamenEstado": minimo,
		"RequisitoId": map[string]interface{}{"Nombre": "Prueba icfes", "ExamenEstado": examen, "Activo": criterioActivo}}
}

func inscripcionPuntaje(id, estado int, tipo string) map[string]interface{} {
	return map[string]interface{}{"Id": float64(id), "PersonaId": float64(1000 + id), "Activo": true, "TipoCupo": float64(1),
		"NotaFinal": float64(70), "ReciboInscripcion": "386/2027", "ProgramaAcademicoId": float64(84),
		"EstadoInscripcionId": map[string]interface{}{"Id": float64(estado)},
		"TipoInscripcionId":   map[string]interface{}{"Id": float64(13), "CodigoAbreviacion": tipo}}
}

func icfes(id int, calificacion string) map[string]interface{} {
	return map[string]interface{}{"Id": float64(id), "Activo": true, "InscripcionId": float64(1), "RequisitoProgramaAcademicoId": float64(403), "DetalleCalificacion": calificacion}
}

// 1 por debajo, 2 igual, 3 por encima, 4 sin ICFES, 5 texto por debajo, 6 Admitida, 7 en Inscripción solicitada,
// 8 posgrado, 9 sin global.
func escenarioPuntaje() *fakePuntaje {
	f := &fakePuntaje{
		requisitos:    []map[string]interface{}{criterioPuntaje(float64(300), true, true, true), criterioPuntaje(float64(450), false, true, true)},
		inscripciones: map[int]map[string]interface{}{}, falloGuardar: map[int]bool{},
		detalles: map[int][]map[string]interface{}{
			1: {icfes(1, `{"global":299}`)},
			2: {icfes(2, `{"global":300}`)},
			3: {icfes(3, `{"global":100}`), icfes(30, `{"GLOBAL":"400"}`)}, // manda la de Id mayor
			5: {icfes(5, `{"global":"250"}`)},
			6: {icfes(6, `{"global":1}`)},
			7: {icfes(7, `{"global":1}`)},
			8: {icfes(8, `{"global":1}`)},
			9: {icfes(9, `{"areas":[]}`)},
		},
	}
	for id := 1; id <= 9; id++ {
		estado, tipo := 5, "NUEPRE"
		switch id {
		case 6:
			estado = 2
		case 7:
			estado = 1
		case 8:
			tipo = "NUEPOS"
		}
		f.inscripciones[id] = inscripcionPuntaje(id, estado, tipo)
		f.orden = append(f.orden, id)
	}
	return f
}

func idsPuntaje(a []AspirantePuntaje) []int {
	res := []int{}
	for _, x := range a {
		res = append(res, x.InscripcionId)
	}
	return res
}

func filtrarPrueba(t *testing.T, f *fakePuntaje, s solicitudPuntajeMinimo) ResultadoPuntajeMinimo {
	t.Helper()
	res, err := filtrarPorPuntajeMinimo(79, 84, s, f)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestPuntajeMinimoVistaPreviaNoEscribe(t *testing.T) {
	f := escenarioPuntaje()
	res := filtrarPrueba(t, f, solicitudPuntajeMinimo{})
	if len(f.escrituras) != 0 {
		t.Fatalf("la vista previa escribió %d veces", len(f.escrituras))
	}
	if res.Aplicado || res.Minimo != 300 || res.Revisados != 6 || res.Conservan != 2 {
		t.Fatalf("%+v", res)
	}
	if got := idsPuntaje(res.NoAdmitidos); !reflect.DeepEqual(got, []int{1, 5}) {
		t.Fatalf("no admitidos %v", got)
	}
	if got := idsPuntaje(res.Pendientes); !reflect.DeepEqual(got, []int{4, 9}) {
		t.Fatalf("pendientes %v", got)
	}
	if res.Pendientes[0].Detalle != pendienteSinIcfes || res.Pendientes[1].Detalle != pendienteSinGlobal || res.NoAdmitidos[0].Nombre != "PERSONA 1001" {
		t.Fatalf("%+v %+v", res.Pendientes, res.NoAdmitidos)
	}
}

func TestPuntajeMinimoAplicaCambiandoSoloElEstado(t *testing.T) {
	f := escenarioPuntaje()
	antes := copiaJSON(f.inscripciones[1])
	res := filtrarPrueba(t, f, solicitudPuntajeMinimo{Aplicar: true, Minimo: 300, Inscripciones: []int{1, 5}})
	if !res.Aplicado || !reflect.DeepEqual(idsPuntaje(res.NoAdmitidos), []int{1, 5}) || len(res.Errores)+len(res.Omitidos) != 0 || len(f.escrituras) != 2 {
		t.Fatalf("%+v", res)
	}
	despues := f.inscripciones[1]
	if estadoDe(despues) != 4 {
		t.Fatalf("estado %d", estadoDe(despues))
	}
	antes["EstadoInscripcionId"] = despues["EstadoInscripcionId"]
	if !reflect.DeepEqual(antes, despues) {
		t.Fatalf("cambió algo más que el estado:\n%v\n%v", antes, despues)
	}
	for _, id := range []int{6, 7, 8} {
		if f.inscripciones[id]["TipoCupo"] != float64(1) || estadoDe(f.inscripciones[id]) == 4 {
			t.Fatalf("se tocó la %d", id)
		}
	}
	// segunda vez: ya no hay nada que cambiar
	res = filtrarPrueba(t, f, solicitudPuntajeMinimo{Aplicar: true, Minimo: 300, Inscripciones: []int{}})
	if len(res.NoAdmitidos) != 0 || len(f.escrituras) != 2 || res.Revisados != 4 {
		t.Fatalf("%+v", res)
	}
}

func TestPuntajeMinimoRevisaDeNuevoAlAplicar(t *testing.T) {
	f := escenarioPuntaje()
	// entre la vista previa (1 y 5) y la confirmación, la 1 se admitió y la 2 bajó de puntaje
	f.inscripciones[1] = inscripcionPuntaje(1, 2, "NUEPRE")
	f.detalles[2] = []map[string]interface{}{icfes(20, `{"global":10}`)}
	res := filtrarPrueba(t, f, solicitudPuntajeMinimo{Aplicar: true, Minimo: 300, Inscripciones: []int{1, 5}})
	if !reflect.DeepEqual(idsPuntaje(res.NoAdmitidos), []int{5}) || !reflect.DeepEqual(idsPuntaje(res.Omitidos), []int{2, 1}) || len(f.escrituras) != 1 {
		t.Fatalf("%+v", res)
	}
}

func TestPuntajeMinimoNoCambiaSiElMinimoEsOtro(t *testing.T) {
	f := escenarioPuntaje()
	res := filtrarPrueba(t, f, solicitudPuntajeMinimo{Aplicar: true, Minimo: 200, Inscripciones: []int{1}})
	if !reflect.DeepEqual(res.Motivos, []string{motivoMinimoCambio}) || res.Aplicado || len(f.escrituras) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestPuntajeMinimoUnFalloNoDetieneAlResto(t *testing.T) {
	f := escenarioPuntaje()
	f.falloGuardar[1] = true
	res := filtrarPrueba(t, f, solicitudPuntajeMinimo{Aplicar: true, Minimo: 300, Inscripciones: []int{1, 5}})
	if !reflect.DeepEqual(idsPuntaje(res.NoAdmitidos), []int{5}) || !reflect.DeepEqual(idsPuntaje(res.Errores), []int{1}) {
		t.Fatalf("%+v", res)
	}
	// al repetirlo con el servicio bien, completa lo que faltó y no vuelve a escribir lo hecho
	f.falloGuardar[1] = false
	v := filtrarPrueba(t, f, solicitudPuntajeMinimo{})
	res = filtrarPrueba(t, f, solicitudPuntajeMinimo{Aplicar: true, Minimo: 300, Inscripciones: idsPuntaje(v.NoAdmitidos)})
	if !reflect.DeepEqual(idsPuntaje(res.NoAdmitidos), []int{1}) || len(f.escrituras) != 2 {
		t.Fatalf("%+v", res)
	}
}

func TestPuntajeMinimoSinComprobacion(t *testing.T) {
	f := escenarioPuntaje()
	f.falloComprobar = true
	res := filtrarPrueba(t, f, solicitudPuntajeMinimo{Aplicar: true, Minimo: 300, Inscripciones: []int{1}})
	if len(res.NoAdmitidos) != 0 || len(res.Errores) != 1 || res.Errores[0].Detalle != errorComprobar {
		t.Fatalf("%+v", res)
	}
}

func TestPuntajeMinimoConMilInscritos(t *testing.T) {
	f := escenarioPuntaje()
	f.orden, f.inscripciones, f.detalles = nil, map[int]map[string]interface{}{}, map[int][]map[string]interface{}{}
	var vistas []int
	for id := 1; id <= 1000; id++ {
		f.inscripciones[id] = inscripcionPuntaje(id, 5, "NUEPRE")
		f.orden = append(f.orden, id)
		f.detalles[id] = []map[string]interface{}{icfes(id, `{"global":100}`)}
		vistas = append(vistas, id)
	}
	res := filtrarPrueba(t, f, solicitudPuntajeMinimo{Aplicar: true, Minimo: 300, Inscripciones: vistas})
	if len(res.NoAdmitidos) != 1000 || f.consultas != 1 || len(f.escrituras) != 1000 {
		t.Fatalf("no admitidos %d, consultas de evaluaciones %d", len(res.NoAdmitidos), f.consultas)
	}
}

func TestNombresEnBloques(t *testing.T) {
	var tamanos []int
	ids := make([]int, 250)
	for i := range ids {
		ids[i] = i + 1
	}
	res, err := personasPorBloques(personasFunc(func(b []int) (map[int]personaListado, error) {
		tamanos = append(tamanos, len(b))
		return escenarioPuntaje().Personas(b)
	}), ids)
	if err != nil || len(res) != 250 || !reflect.DeepEqual(tamanos, []int{100, 100, 50}) {
		t.Fatal(err, len(res), tamanos)
	}
}

type personasFunc func([]int) (map[int]personaListado, error)

func (f personasFunc) Personas(ids []int) (map[int]personaListado, error) { return f(ids) }

func TestPuntajeMinimoAvisaSiCambiaElTipoDeCupo(t *testing.T) {
	f := escenarioPuntaje()
	f.pierdeCupo = true
	res := filtrarPrueba(t, f, solicitudPuntajeMinimo{Aplicar: true, Minimo: 300, Inscripciones: []int{1}})
	if len(res.NoAdmitidos) != 0 || len(res.Errores) != 1 {
		t.Fatalf("%+v", res)
	}
}

func TestPuntajeMinimoMotivos(t *testing.T) {
	examen := func(v interface{}) []map[string]interface{} {
		return []map[string]interface{}{criterioPuntaje(v, true, true, true)}
	}
	casos := []struct {
		nombre     string
		requisitos []map[string]interface{}
		motivo     string
	}{
		{"sin criterio", []map[string]interface{}{criterioPuntaje(300.0, false, true, true)}, motivoSinCriterio},
		{"criterio desactivado", []map[string]interface{}{criterioPuntaje(300.0, true, true, false)}, motivoSinCriterio},
		{"asignación desactivada", []map[string]interface{}{criterioPuntaje(300.0, true, false, true)}, motivoSinCriterio},
		{"dos", append(examen(300.0), examen(200.0)...), motivoVariosCriterios},
		{"cero", examen(0.0), motivoSinMinimo},
		{"vacío", examen(nil), motivoSinMinimo},
		{"mayor que 500", examen(501.0), motivoMinimoFueraRango},
		{"negativo", examen(-1.0), motivoMinimoFueraRango},
		{"500", examen(500.0), ""},
	}
	for _, c := range casos {
		f := escenarioPuntaje()
		f.requisitos = c.requisitos
		res := filtrarPrueba(t, f, solicitudPuntajeMinimo{})
		var motivos []string
		if c.motivo != "" {
			motivos = []string{c.motivo}
		}
		if !reflect.DeepEqual(res.Motivos, motivos) {
			t.Errorf("%s: motivos %q, se esperaba %q", c.nombre, res.Motivos, motivos)
		}
		if c.motivo != "" && (res.Revisados != 0 || len(res.NoAdmitidos) != 0 || len(f.escrituras) != 0) {
			t.Errorf("%s: no debía revisar a nadie %+v", c.nombre, res)
		}
	}
}

func TestPuntajeMinimoSinInscritosYConDosMotivos(t *testing.T) {
	casos := []struct {
		nombre  string
		minimo  float64
		motivos []string
	}{
		{"solo sin inscritos", 300, []string{motivoSinInscritos}},
		{"sin mínimo y sin inscritos", 0, []string{motivoSinMinimo, motivoSinInscritos}},
		{"fuera de rango y sin inscritos", 501, []string{motivoMinimoFueraRango, motivoSinInscritos}},
	}
	for _, c := range casos {
		f := escenarioPuntaje()
		f.requisitos = []map[string]interface{}{criterioPuntaje(c.minimo, true, true, true)}
		f.orden = []int{6, 7, 8} // Admitida, solicitada y posgrado: ninguna es un inscrito de pregrado
		res := filtrarPrueba(t, f, solicitudPuntajeMinimo{})
		if !reflect.DeepEqual(res.Motivos, c.motivos) || res.Revisados != 0 || f.consultas != 0 {
			t.Errorf("%s: %+v", c.nombre, res)
		}
	}
}

func TestLeerGlobalIlegible(t *testing.T) {
	for _, c := range []string{`{"global":"abc"}`, `{"global":900}`, `{"global":-1}`, `no es json`} {
		if _, _, motivo := leerGlobal([]map[string]interface{}{icfes(1, c)}); motivo != pendienteIlegible {
			t.Errorf("%s: %q", c, motivo)
		}
	}
	if _, _, motivo := leerGlobal([]map[string]interface{}{{}}); motivo != pendienteSinIcfes {
		t.Error("[{}] es sin ICFES")
	}
}
