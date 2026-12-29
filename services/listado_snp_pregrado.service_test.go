package services

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/astaxie/beego"
)

// ---- doble de los CRUD ---------------------------------------------------------------------------------------------

type falsoListado struct {
	facultades  map[int][]int
	fichas      map[int][]fichaListado // por programa, ordenadas por Id
	inscritas   int
	personas    map[int]personaListado
	errPersonas error
	errPagina   error

	paginasPedidas [][3]int // programa, offset, limite
	busquedas      [][2]interface{}
}

func (f *falsoListado) ProgramasDeFacultad(fac int) ([]int, error) { return f.facultades[fac], nil }

func (f *falsoListado) todas() []fichaListado {
	var res []fichaListado
	for _, p := range []int{84, 99, 115} {
		res = append(res, f.fichas[p]...)
	}
	return res
}

func (f *falsoListado) ContarFichas(periodo, programa int) (int, error) {
	if programa == 0 {
		return len(f.todas()), nil
	}
	return len(f.fichas[programa]), nil
}

func (f *falsoListado) ContarInscripciones(periodo int, programas []int) (int, error) {
	return f.inscritas, nil
}

func (f *falsoListado) PaginaFichas(periodo, programa, offset, limite int) ([]fichaListado, error) {
	f.paginasPedidas = append(f.paginasPedidas, [3]int{programa, offset, limite})
	if f.errPagina != nil {
		return nil, f.errPagina
	}
	src := f.todas()
	if programa != 0 {
		src = f.fichas[programa]
	}
	fin := offset + limite
	if fin > len(src) {
		fin = len(src)
	}
	if offset > len(src) {
		return nil, nil
	}
	return src[offset:fin], nil
}

func (f *falsoListado) BuscarFichas(periodo, programa int, texto string, tope int) ([]fichaListado, bool, error) {
	f.busquedas = append(f.busquedas, [2]interface{}{programa, texto})
	if f.errPagina != nil {
		return nil, false, f.errPagina
	}
	var res []fichaListado
	src := f.todas()
	if programa != 0 {
		src = f.fichas[programa]
	}
	for _, x := range src {
		if strings.Contains(strings.ToLower(x.Snp), strings.ToLower(texto)) {
			res = append(res, x)
		}
	}
	if len(res) > tope {
		return res[:tope], true, nil
	}
	return res, false, nil
}

func (f *falsoListado) Personas(ids []int) (map[int]personaListado, error) {
	if f.errPersonas != nil {
		return nil, f.errPersonas
	}
	return f.personas, nil
}

func fichasDe(programa, desde, n int, recibo string) []fichaListado {
	var res []fichaListado
	for i := 0; i < n; i++ {
		res = append(res, fichaListado{FichaId: desde + i, InscripcionId: 1000 + desde + i, PersonaId: 5000 + desde + i,
			ProgramaId: programa, Snp: "AC1", Recibo: recibo})
	}
	return res
}

func nuevoFalsoListado() *falsoListado {
	return &falsoListado{
		facultades: map[int][]int{14: {84, 99}},
		fichas: map[int][]fichaListado{
			84:  fichasDe(84, 1, 5, "A/1"),
			99:  fichasDe(99, 100, 3, "B/1"),
			115: fichasDe(115, 200, 2, ""),
		},
		inscritas: 12,
		personas:  map[int]personaListado{5001: {Nombre: "Uno", Documentos: []string{"10", "11"}}},
	}
}

func pagoFijo(estado string) consultaEstadosRecibo {
	return func(recibos []string) map[string]string {
		res := map[string]string{}
		for _, r := range recibos {
			res[r] = estado
		}
		return res
	}
}

// ---- pruebas del núcleo --------------------------------------------------------------------------------------------

func TestListadoTodoElPregradoUnaSolaConsulta(t *testing.T) {
	f := nuevoFalsoListado()
	res, err := construirListadoSnp(79, 0, 0, 4, 2, "", f, pagoFijo(ReciboPago), 4)
	if err != nil {
		t.Fatal(err)
	}
	if res.ConFicha != 10 || res.SinFicha != 2 {
		t.Fatalf("contadores: con %d, sin %d", res.ConFicha, res.SinFicha)
	}
	if len(f.paginasPedidas) != 1 || f.paginasPedidas[0] != [3]int{0, 2, 4} {
		t.Fatalf("debía pedir una sola página nativa: %v", f.paginasPedidas)
	}
	if len(res.Filas) != 4 || res.Filas[0].Orden != 3 || res.Filas[0].FichaId != 3 {
		t.Fatalf("filas: %+v", res.Filas)
	}
	if res.Filas[0].Documento != "" || res.Filas[0].EstadoRecibo != ReciboPago {
		t.Fatalf("fila: %+v", res.Filas[0])
	}
}

func TestListadoFacultadArmaLaPaginaPorTramos(t *testing.T) {
	f := nuevoFalsoListado()
	// 84 tiene 5 y 99 tiene 3: la ventana [4, 7) toma 1 de 84 y 3 de 99
	res, err := construirListadoSnp(79, 0, 14, 4, 4, "", f, pagoFijo(ReciboPago), 4)
	if err != nil {
		t.Fatal(err)
	}
	if res.ConFicha != 8 {
		t.Fatalf("con ficha %d", res.ConFicha)
	}
	if len(res.Filas) != 4 {
		t.Fatalf("filas %d", len(res.Filas))
	}
	got := []int{res.Filas[0].FichaId, res.Filas[1].FichaId, res.Filas[2].FichaId, res.Filas[3].FichaId}
	if got[0] != 5 || got[1] != 100 || got[2] != 101 || got[3] != 102 {
		t.Fatalf("fichas %v", got)
	}
	if len(f.paginasPedidas) != 2 || f.paginasPedidas[0] != [3]int{84, 4, 1} || f.paginasPedidas[1] != [3]int{99, 0, 3} {
		t.Fatalf("páginas pedidas %v", f.paginasPedidas)
	}
	if res.Filas[3].Orden != 8 {
		t.Fatalf("orden %d", res.Filas[3].Orden)
	}
}

func TestListadoProgramaManda_SobreFacultad(t *testing.T) {
	f := nuevoFalsoListado()
	res, err := construirListadoSnp(79, 115, 14, 10, 0, "", f, pagoFijo(ReciboPago), 4)
	if err != nil || res.ConFicha != 2 || len(res.Filas) != 2 {
		t.Fatalf("res %+v err %v", res, err)
	}
}

func TestListadoFacultadSinProgramasDevuelveVacioNoNulo(t *testing.T) {
	f := nuevoFalsoListado()
	res, err := construirListadoSnp(79, 0, 77, 10, 0, "", f, pagoFijo(ReciboPago), 4)
	if err != nil || res.ConFicha != 0 || res.Filas == nil || len(res.Filas) != 0 {
		t.Fatalf("res %+v err %v", res, err)
	}
}

func TestListadoSinFichaNuncaNegativo(t *testing.T) {
	f := nuevoFalsoListado()
	f.inscritas = 3
	res, _ := construirListadoSnp(79, 0, 0, 5, 0, "", f, pagoFijo(ReciboPago), 4)
	if res.SinFicha != 0 {
		t.Fatalf("sin ficha %d", res.SinFicha)
	}
}

func TestListadoFallaDeLasPersonasNoTumbaLaPagina(t *testing.T) {
	f := nuevoFalsoListado()
	f.errPersonas = errors.New("terceros caído")
	res, err := construirListadoSnp(79, 0, 0, 3, 0, "", f, pagoFijo(ReciboPago), 4)
	if err != nil || !res.SinDatosPersona || len(res.Filas) != 3 || res.Filas[0].Nombre != "" {
		t.Fatalf("res %+v err %v", res, err)
	}
}

func TestListadoFallaDeLaPaginaSePropaga(t *testing.T) {
	f := nuevoFalsoListado()
	f.errPagina = errors.New("crud caído")
	if _, err := construirListadoSnp(79, 0, 0, 3, 0, "", f, pagoFijo(ReciboPago), 4); err == nil {
		t.Fatal("debía fallar")
	}
}

func TestListadoReciboSinRespuestaQuedaSinVerificar(t *testing.T) {
	f := nuevoFalsoListado()
	vacio := func(recibos []string) map[string]string { return map[string]string{} }
	res, _ := construirListadoSnp(79, 0, 0, 2, 0, "", f, vacio, 4)
	if res.Filas[0].EstadoRecibo != ReciboSinVerificar {
		t.Fatalf("estado %q", res.Filas[0].EstadoRecibo)
	}
}

func TestListadoLaConsultaDePagoRecibeSoloLaPagina(t *testing.T) {
	f := nuevoFalsoListado()
	var pedidos []string
	pago := func(r []string) map[string]string {
		pedidos = append(pedidos, r...)
		return pagoFijo(ReciboPago)(r)
	}
	construirListadoSnp(79, 0, 0, 2, 0, "", f, pago, 4)
	if len(pedidos) != 2 {
		t.Fatalf("pidió %d recibos para una página de 2", len(pedidos))
	}
}

// ---- clasificación de la respuesta del JBPM ------------------------------------------------------------------------

func cuerpoRecibo(estado, pago, fecha string) interface{} {
	return map[string]interface{}{"reciboCollection": map[string]interface{}{"recibo": []interface{}{
		map[string]interface{}{"estado": estado, "pago": pago, "fecha_extraordinario": fecha}}}}
}

func TestClasificarRecibo(t *testing.T) {
	futuro := time.Now().AddDate(1, 0, 0).Format("2006-01-02") + "T00:00:00.000-05:00"
	pasado := "2001-01-01T00:00:00.000-05:00"
	casos := []struct {
		nombre string
		cuerpo interface{}
		quiere string
	}{
		{"pagado", cuerpoRecibo("A", "S", pasado), ReciboPago},
		{"pendiente", cuerpoRecibo("A", "N", futuro), ReciboPendiente},
		{"vencido", cuerpoRecibo("A", "N", pasado), ReciboVencido},
		{"inactivo pero a tiempo", cuerpoRecibo("I", "N", futuro), ReciboPendiente},
		{"fecha ilegible", cuerpoRecibo("A", "N", "mañana"), ReciboSinVerificar},
		{"sin fecha", map[string]interface{}{"reciboCollection": map[string]interface{}{"recibo": []interface{}{map[string]interface{}{"estado": "A"}}}}, ReciboSinVerificar},
		{"coleccion vacia", map[string]interface{}{"reciboCollection": map[string]interface{}{}}, ReciboNoEncontrado},
		{"lista vacia", map[string]interface{}{"reciboCollection": map[string]interface{}{"recibo": []interface{}{}}}, ReciboNoEncontrado},
		{"un solo recibo como objeto", map[string]interface{}{"reciboCollection": map[string]interface{}{"recibo": map[string]interface{}{"estado": "A", "pago": "S"}}}, ReciboPago},
		{"forma desconocida", map[string]interface{}{"otra": 1}, ReciboSinVerificar},
		{"no es objeto", []interface{}{1}, ReciboSinVerificar},
	}
	for _, c := range casos {
		if got := clasificarReciboJbpm(c.cuerpo); got != c.quiere {
			t.Errorf("%s: %q, quería %q", c.nombre, got, c.quiere)
		}
	}
}

// ---- verificación del pago con un JBPM simulado --------------------------------------------------------------------

func jbpmFalso(t *testing.T, llamadas *int32, maxSimultaneas *int32) *httptest.Server {
	var en int32
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(llamadas, 1)
		n := atomic.AddInt32(&en, 1)
		for {
			m := atomic.LoadInt32(maxSimultaneas)
			if n <= m || atomic.CompareAndSwapInt32(maxSimultaneas, m, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&en, -1)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/PAGADO/1"):
			w.Write([]byte(`{"reciboCollection":{"recibo":[{"estado":"A","pago":"S","fecha_extraordinario":"2001-01-01T00:00:00.000-05:00"}]}}`))
		case strings.HasSuffix(r.URL.Path, "/DESCONOCIDO/1"):
			w.Write([]byte(`{"reciboCollection":{}}`))
		case strings.HasSuffix(r.URL.Path, "/CAIDO/1"):
			w.WriteHeader(500)
		default:
			w.Write([]byte(`no es json`))
		}
	}))
}

func TestEstadosRecibosJbpm(t *testing.T) {
	var llamadas, maxSim int32
	srv := jbpmFalso(t, &llamadas, &maxSim)
	defer srv.Close()
	antes := beego.AppConfig.String("ConsultarReciboJbpmService")
	beego.AppConfig.Set("ConsultarReciboJbpmService", srv.URL+"/")
	defer beego.AppConfig.Set("ConsultarReciboJbpmService", antes)
	cachePagoMu.Lock()
	cachePago = map[string]entradaCache{}
	cachePagoMu.Unlock()

	cfg := configListadoSnp{TrabajadoresPago: 2, TimeoutPago: 2 * time.Second, CachePago: time.Minute, CacheNoPago: time.Minute}
	res := estadosRecibosJbpm([]string{"PAGADO/1", "DESCONOCIDO/1", "CAIDO/1", "BASURA/1", "", "0/<nil>", "PAGADO/1"}, cfg, 0)
	quiere := map[string]string{"PAGADO/1": ReciboPago, "DESCONOCIDO/1": ReciboNoEncontrado, "CAIDO/1": ReciboSinVerificar,
		"BASURA/1": ReciboSinVerificar, "": ReciboSinRecibo, "0/<nil>": ReciboSinRecibo}
	for k, v := range quiere {
		if res[k] != v {
			t.Errorf("%q: %q, quería %q", k, res[k], v)
		}
	}
	if llamadas != 4 {
		t.Fatalf("llamadas al JBPM: %d (4 recibos distintos con número)", llamadas)
	}
	if maxSim > 2 {
		t.Fatalf("simultáneas %d con límite 2", maxSim)
	}

	// segunda vuelta: lo conocido sale de la caché y "Sin verificar" se vuelve a preguntar
	llamadas = 0
	estadosRecibosJbpm([]string{"PAGADO/1", "DESCONOCIDO/1", "CAIDO/1", "BASURA/1"}, cfg, 0)
	if llamadas != 2 {
		t.Fatalf("segunda vuelta: %d llamadas, quería 2 (solo los dos sin verificar)", llamadas)
	}
}

func TestEstadosRecibosJbpmSinServidorQuedaSinVerificar(t *testing.T) {
	antes := beego.AppConfig.String("ConsultarReciboJbpmService")
	beego.AppConfig.Set("ConsultarReciboJbpmService", "http://127.0.0.1:1/")
	defer beego.AppConfig.Set("ConsultarReciboJbpmService", antes)
	cachePagoMu.Lock()
	cachePago = map[string]entradaCache{}
	cachePagoMu.Unlock()
	cfg := configListadoSnp{TrabajadoresPago: 2, TimeoutPago: time.Second, CachePago: time.Minute, CacheNoPago: time.Minute}
	if r := estadosRecibosJbpm([]string{"X/1"}, cfg, 0); r["X/1"] != ReciboSinVerificar {
		t.Fatalf("estado %q", r["X/1"])
	}
}

// Con presupuesto corto, lo que no alcanza a responder sale "Sin verificar", la página no espera más y esos recibos no
// se guardan en la caché (el siguiente intento los vuelve a preguntar).
func TestEstadosRecibosJbpmPresupuestoDePagina(t *testing.T) {
	var llamadas, maxSim int32
	lento := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&llamadas, 1)
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
		w.Write([]byte(`{"reciboCollection":{"recibo":[{"estado":"A","pago":"S"}]}}`))
	}))
	defer lento.Close()
	_ = maxSim
	antes := beego.AppConfig.String("ConsultarReciboJbpmService")
	beego.AppConfig.Set("ConsultarReciboJbpmService", lento.URL+"/")
	defer beego.AppConfig.Set("ConsultarReciboJbpmService", antes)
	cachePagoMu.Lock()
	cachePago = map[string]entradaCache{}
	cachePagoMu.Unlock()

	cfg := configListadoSnp{TrabajadoresPago: 2, TimeoutPago: 15 * time.Second, CachePago: time.Minute, CacheNoPago: time.Minute}
	recibos := []string{"A/1", "B/1", "C/1", "D/1", "E/1", "F/1"}
	inicio := time.Now()
	res := estadosRecibosJbpm(recibos, cfg, 300*time.Millisecond)
	if d := time.Since(inicio); d > time.Second {
		t.Fatalf("esperó %s con un presupuesto de 300 ms", d)
	}
	for _, r := range recibos {
		if res[r] != ReciboSinVerificar {
			t.Errorf("%s: %q", r, res[r])
		}
	}
	if n := atomic.LoadInt32(&llamadas); n > 2 {
		t.Errorf("con 2 trabajadores y el presupuesto agotado se intentaron %d consultas", n)
	}
	cachePagoMu.Lock()
	guardados := len(cachePago)
	cachePagoMu.Unlock()
	if guardados != 0 {
		t.Errorf("la caché guardó %d recibos sin verificar", guardados)
	}
}

// ---- descarga por bloques ----------------------------------------------------------------------------------------

func TestBloqueDescargaIgnoraProgramasYAvanza(t *testing.T) {
	f := nuevoFalsoListado() // 84: 5 fichas, 99: 3, 115: 2 (10 en total)
	res, err := construirBloqueDescarga(79, 0, 4, f, pagoFijo(ReciboPago))
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 10 || len(res.Filas) != 4 || res.Siguiente != 4 || res.Terminado || res.SinProcesar != 0 {
		t.Fatalf("bloque 1: %+v", res)
	}
	if f.paginasPedidas[0][0] != 0 {
		t.Fatalf("la descarga no debe filtrar por programa: %v", f.paginasPedidas)
	}
	res, _ = construirBloqueDescarga(79, 8, 4, f, pagoFijo(ReciboPago))
	if len(res.Filas) != 2 || res.Siguiente != 10 || !res.Terminado {
		t.Fatalf("último bloque: %+v", res)
	}
	res, _ = construirBloqueDescarga(79, 10, 4, f, pagoFijo(ReciboPago))
	if len(res.Filas) != 0 || !res.Terminado || res.Filas == nil {
		t.Fatalf("pasado el final: %+v", res)
	}
}

func TestBloqueDescargaDevuelveSoloElTramoResuelto(t *testing.T) {
	f := nuevoFalsoListado()
	// recibos: las 5 primeras fichas son "A/1", luego "B/1" (3) y "" (2). Se resuelve A pero no B: el tramo llega hasta la 5.ª.
	soloA := func(recibos []string) map[string]string {
		res := map[string]string{}
		for _, r := range recibos {
			if r != "B/1" {
				res[r] = ReciboPago
			}
		}
		return res
	}
	res, _ := construirBloqueDescarga(79, 0, 10, f, soloA)
	if len(res.Filas) != 5 || res.SinProcesar != 5 || res.Siguiente != 5 || res.Terminado {
		t.Fatalf("%+v", res)
	}
	// una fila resuelta DESPUÉS de una sin procesar no se devuelve: se vuelve a pedir desde Siguiente
	for _, fila := range res.Filas {
		if fila.Recibo == "" || fila.Recibo == "B/1" {
			t.Fatalf("fila fuera del tramo inicial: %+v", fila)
		}
	}
}

func TestBloqueDescargaSinAvanceNoSeInventaProgreso(t *testing.T) {
	f := nuevoFalsoListado()
	nada := func(recibos []string) map[string]string { return map[string]string{} }
	res, _ := construirBloqueDescarga(79, 0, 5, f, nada)
	if len(res.Filas) != 0 || res.Siguiente != 0 || res.SinProcesar != 5 || res.Terminado {
		t.Fatalf("%+v", res)
	}
}

func TestDescargaPresupuestoNoProcesadoNoEsSinVerificar(t *testing.T) {
	lento := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
		w.Write([]byte(`{"reciboCollection":{"recibo":[{"estado":"A","pago":"S"}]}}`))
	}))
	defer lento.Close()
	antes := beego.AppConfig.String("ConsultarReciboJbpmService")
	beego.AppConfig.Set("ConsultarReciboJbpmService", lento.URL+"/")
	defer beego.AppConfig.Set("ConsultarReciboJbpmService", antes)
	cachePagoMu.Lock()
	cachePago = map[string]entradaCache{}
	cachePagoMu.Unlock()
	cfg := configListadoSnp{TrabajadoresPago: 2, TimeoutPago: 15 * time.Second, CachePago: time.Minute, CacheNoPago: time.Minute}
	res := estadosRecibosJbpmDescarga([]string{"", "A/1", "B/1", "C/1", "D/1"}, cfg, 300*time.Millisecond)
	if res[""] != ReciboSinRecibo {
		t.Errorf("el recibo vacío se resuelve sin JBPM: %q", res[""])
	}
	for _, r := range []string{"A/1", "B/1", "C/1", "D/1"} {
		if v, ok := res[r]; ok {
			t.Errorf("%s debía quedar sin procesar y salió %q", r, v)
		}
	}
	// los mismos recibos con el listado de pantalla sí quedan "Sin verificar"
	pantalla := estadosRecibosJbpm([]string{"A/1", "B/1"}, cfg, 300*time.Millisecond)
	if pantalla["A/1"] != ReciboSinVerificar || pantalla["B/1"] != ReciboSinVerificar {
		t.Errorf("pantalla: %v", pantalla)
	}
}

func TestDescargaFalloRealSiEsSinVerificar(t *testing.T) {
	var llamadas, maxSim int32
	srv := jbpmFalso(t, &llamadas, &maxSim)
	defer srv.Close()
	antes := beego.AppConfig.String("ConsultarReciboJbpmService")
	beego.AppConfig.Set("ConsultarReciboJbpmService", srv.URL+"/")
	defer beego.AppConfig.Set("ConsultarReciboJbpmService", antes)
	cachePagoMu.Lock()
	cachePago = map[string]entradaCache{}
	cachePagoMu.Unlock()
	cfg := configListadoSnp{TrabajadoresPago: 2, TimeoutPago: 2 * time.Second, CachePago: time.Minute, CacheNoPago: time.Minute}
	res := estadosRecibosJbpmDescarga([]string{"CAIDO/1", "PAGADO/1"}, cfg, 10*time.Second)
	if res["CAIDO/1"] != ReciboSinVerificar || res["PAGADO/1"] != ReciboPago {
		t.Fatalf("%v", res)
	}
}

// ---- búsqueda ---------------------------------------------------------------------------------------------------

func fichasConSnp(programa, desde int, snps ...string) []fichaListado {
	var res []fichaListado
	for i, snp := range snps {
		res = append(res, fichaListado{FichaId: desde + i, InscripcionId: 1000 + desde + i, PersonaId: 5000 + desde + i,
			ProgramaId: programa, Snp: snp, Recibo: "A/1"})
	}
	return res
}

func TestBusquedaPaginaLasCoincidenciasYDejaLosContadores(t *testing.T) {
	f := nuevoFalsoListado()
	f.fichas[84] = fichasConSnp(84, 1, "AC1", "XX2", "AC3", "AC4", "AC5")
	res, err := construirListadoSnp(79, 0, 0, 2, 2, "ac", f, pagoFijo(ReciboPago), 4)
	if err != nil {
		t.Fatal(err)
	}
	// 4 fichas de 84 con "AC" + las 3 de 99 y las 2 de 115 (todas "AC1") = 9; los contadores siguen siendo los del alcance
	if res.Busqueda != "ac" || res.Coincidencias != 9 || res.ConFicha != 10 {
		t.Fatalf("coincidencias %d, con ficha %d", res.Coincidencias, res.ConFicha)
	}
	if len(res.Filas) != 2 || res.Filas[0].Orden != 3 {
		t.Fatalf("segunda página de las coincidencias: %+v", res.Filas)
	}
	if len(f.paginasPedidas) != 0 {
		t.Fatalf("con búsqueda no se pagina en el CRUD: %v", f.paginasPedidas)
	}
}

func TestBusquedaRespetaFacultadYPrograma(t *testing.T) {
	f := nuevoFalsoListado()
	f.fichas[84] = fichasConSnp(84, 1, "AC1", "AC2")
	f.fichas[99] = fichasConSnp(99, 10, "AC3")
	f.fichas[115] = fichasConSnp(115, 20, "AC4")
	res, _ := construirListadoSnp(79, 0, 14, 25, 0, "AC", f, pagoFijo(ReciboPago), 4) // facultad 14 = 84 y 99
	if res.Coincidencias != 3 || len(res.Filas) != 3 {
		t.Fatalf("facultad: %d coincidencias, %d filas", res.Coincidencias, len(res.Filas))
	}
	res, _ = construirListadoSnp(79, 99, 14, 25, 0, "AC", f, pagoFijo(ReciboPago), 4) // el programa manda sobre la facultad
	if res.Coincidencias != 1 || f.busquedas[len(f.busquedas)-1][0] != 99 {
		t.Fatalf("programa: %+v búsquedas %v", res.Coincidencias, f.busquedas)
	}
}

func TestBusquedaSinCoincidenciasYTruncada(t *testing.T) {
	f := nuevoFalsoListado()
	res, err := construirListadoSnp(79, 0, 0, 25, 0, "ZZZ", f, pagoFijo(ReciboPago), 4)
	if err != nil || res.Coincidencias != 0 || res.Filas == nil || len(res.Filas) != 0 {
		t.Fatalf("sin coincidencias: %+v %v", res, err)
	}
	var muchas []string
	for i := 0; i < topeBusquedaSnp+5; i++ {
		muchas = append(muchas, "AC")
	}
	f.fichas[84] = fichasConSnp(84, 1, muchas...)
	res, _ = construirListadoSnp(79, 0, 0, 25, 0, "AC", f, pagoFijo(ReciboPago), 4)
	if !res.Truncado || res.Coincidencias != topeBusquedaSnp {
		t.Fatalf("truncado: %v, %d", res.Truncado, res.Coincidencias)
	}
}

func TestBusquedaFallaSiElServicioFalla(t *testing.T) {
	f := nuevoFalsoListado()
	f.errPagina = fmt.Errorf("caído")
	if _, err := construirListadoSnp(79, 0, 0, 25, 0, "AC", f, pagoFijo(ReciboPago), 4); err == nil {
		t.Fatal("debía propagar el error")
	}
}

func TestPalabrasDeBusquedaYNombre(t *testing.T) {
	got := palabrasDeBusqueda("  juan,perez:x|y%  ")
	if strings.Join(got, "-") != "juan-perez-x-y" {
		t.Fatalf("%q", got)
	}
	if !nombreContieneTodas("PEREZ LUIS ", []string{"luis", "PEREZ"}) || nombreContieneTodas("PEREZ LUIS", []string{"luis", "gomez"}) {
		t.Fatal("nombreContieneTodas")
	}
	if soloDigitos("") || !soloDigitos("0123") || soloDigitos("12a") {
		t.Fatal("soloDigitos")
	}
}

func TestFechaLimiteDelJbpm(t *testing.T) {
	cuerpo := map[string]interface{}{"reciboCollection": map[string]interface{}{"recibo": []interface{}{
		map[string]interface{}{"estado": "A", "pago": "N", "fecha_extraordinario": "2024-08-07T00:00:00.000-05:00"}}}}
	if f := fechaLimiteReciboJbpm(cuerpo); f != "2024-08-07" {
		t.Fatalf("%q", f)
	}
	if fechaLimiteReciboJbpm("basura") != "" || fechaLimiteReciboJbpm(map[string]interface{}{}) != "" {
		t.Fatal("sin fecha debe ser vacío")
	}
}

func TestClasificarReciboConVariasFilas(t *testing.T) {
	fila := func(pago, fecha string) interface{} {
		return map[string]interface{}{"estado": "A", "pago": pago, "fecha_extraordinario": fecha}
	}
	cuerpo := func(filas ...interface{}) interface{} {
		return map[string]interface{}{"reciboCollection": map[string]interface{}{"recibo": filas}}
	}
	vencida, vigente := "2001-01-01T00:00:00.000-05:00", "2999-01-01T00:00:00.000-05:00"
	casos := []struct {
		nombre string
		cuerpo interface{}
		espera string
	}{
		{"dos pagos del mismo recibo", cuerpo(fila("S", vencida), fila("S", vencida)), ReciboPago},
		{"dos vencidas", cuerpo(fila("N", vencida), fila("N", vencida)), ReciboVencido},
		{"pagada y sin pagar", cuerpo(fila("S", vencida), fila("N", vencida)), reciboConEstadosDistintos},
		{"sin pagar y pagada", cuerpo(fila("N", vigente), fila("S", vencida)), reciboConEstadosDistintos},
		{"pendiente y vencida", cuerpo(fila("N", vigente), fila("N", vencida)), reciboConEstadosDistintos},
	}
	for _, c := range casos {
		if got := clasificarReciboJbpm(c.cuerpo); got != c.espera {
			t.Errorf("%s: %q, se esperaba %q", c.nombre, got, c.espera)
		}
	}
}

func TestFilaConVariosRecibosSaleSinVerificarConMotivo(t *testing.T) {
	filas := armarFilasListado([]fichaListado{{Recibo: "1/2024"}, {Recibo: "2/2024"}}, 0, map[int]personaListado{},
		map[string]string{"1/2024": reciboConEstadosDistintos, "2/2024": ReciboPago})
	if filas[0].EstadoRecibo != ReciboSinVerificar || filas[0].MotivoRecibo != MotivoVariosRecibos {
		t.Errorf("fila con varios recibos: %q / %q", filas[0].EstadoRecibo, filas[0].MotivoRecibo)
	}
	if filas[1].EstadoRecibo != ReciboPago || filas[1].MotivoRecibo != "" {
		t.Errorf("fila pagada: %q / %q", filas[1].EstadoRecibo, filas[1].MotivoRecibo)
	}
}
