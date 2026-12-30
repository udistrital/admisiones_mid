package services

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/astaxie/beego"
)

// servicioFalso responde a la consulta por lote; responder recibe los recibos pedidos y devuelve el Data.
type servicioFalso struct {
	mu       sync.Mutex
	bloques  [][]claveRecibo
	tokens   []string
	codigo   int
	demora   time.Duration
	responde func([]claveRecibo) []map[string]interface{}
}

func (s *servicioFalso) montar(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var cuerpo struct {
			Recibos []claveRecibo `json:"recibos"`
		}
		json.NewDecoder(r.Body).Decode(&cuerpo)
		s.mu.Lock()
		s.bloques = append(s.bloques, cuerpo.Recibos)
		s.tokens = append(s.tokens, r.Header.Get("Authorization"))
		s.mu.Unlock()
		if r.Method != http.MethodPost || r.URL.Path != "/"+rutaConsultaPagos {
			w.WriteHeader(404)
			return
		}
		select {
		case <-time.After(s.demora):
		case <-r.Context().Done():
			return
		}
		if s.codigo != 0 {
			w.WriteHeader(s.codigo)
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"Success": true, "Status": 200, "Data": s.responde(cuerpo.Recibos)})
	}))
	antes := beego.AppConfig.String("CondorService")
	beego.AppConfig.Set("CondorService", srv.URL+"/")
	t.Cleanup(func() {
		srv.Close()
		beego.AppConfig.Set("CondorService", antes)
	})
	limpiarCachePago()
}

func limpiarCachePago() {
	cachePagoMu.Lock()
	defer cachePagoMu.Unlock()
	cachePago = map[string]entradaCache{}
}

var cfgRecibos = configListadoSnp{TimeoutPago: 2 * time.Second, CachePago: time.Minute, CacheNoPago: time.Minute}

func filaPago(c claveRecibo, resultado string, limite interface{}) map[string]interface{} {
	return map[string]interface{}{"ano": c.Ano, "secuencia": c.Secuencia, "resultado": resultado, "fechaPago": nil, "valorPagado": nil, "fechaLimite": limite}
}

func todos(resultado string) func([]claveRecibo) []map[string]interface{} {
	return func(pedidos []claveRecibo) []map[string]interface{} {
		var res []map[string]interface{}
		for _, c := range pedidos {
			res = append(res, filaPago(c, resultado, nil))
		}
		return res
	}
}

func TestRecibosEstadosCruzadosPorAnoYSecuencia(t *testing.T) {
	respuestas := map[claveRecibo][]interface{}{
		{2024, 1}:    {"PAGADO", nil},
		{2023, 1}:    {"SIN_PAGAR", "2001-01-01T00:00:00Z"},
		{2024, 2}:    {"SIN_PAGAR", "2999-01-01"},
		{2024, 3}:    {"SIN_PAGAR", nil},
		{2027, 386}:  {"NO_ENCONTRADO", nil},
		{2024, 4}:    {"REVISAR", nil},
		{2024, 7777}: {"PAGADO", nil}, // nadie lo pidió
	}
	s := &servicioFalso{responde: func(pedidos []claveRecibo) []map[string]interface{} {
		var res []map[string]interface{}
		for c, r := range respuestas { // sin el orden pedido; 5/2024 no viene
			res = append(res, filaPago(c, r[0].(string), r[1]))
		}
		return res
	}}
	s.montar(t)
	recibos := []string{"1/2024", "1/2023", "2/2024", "3/2024", "386/2027", "4/2024", "5/2024", "", "0/<nil>", "12345", "1/2024", "01/2024"}
	res := estadosRecibos(recibos, cfgRecibos, "Bearer x", 0)
	quiere := map[string]string{
		"1/2024": ReciboPago, "01/2024": ReciboPago, "1/2023": ReciboVencido, "2/2024": ReciboPendiente,
		"3/2024": ReciboSinVerificar, "386/2027": ReciboNoEncontrado, "4/2024": ReciboSinVerificar,
		"5/2024": ReciboSinVerificar, "": ReciboSinRecibo, "0/<nil>": ReciboSinRecibo, "12345": ReciboSinVerificar,
	}
	for r, q := range quiere {
		if res[r] != q {
			t.Errorf("%q: %q, se esperaba %q", r, res[r], q)
		}
	}
	if len(s.bloques) != 1 || len(s.bloques[0]) != 7 || s.tokens[0] != "Bearer x" {
		t.Errorf("llamadas %v tokens %v", s.bloques, s.tokens)
	}
	if fechaLimiteConocida("1/2023") != "2001-01-01" || fechaLimiteConocida("2/2024") != "2999-01-01" {
		t.Error("no se guardó la fecha límite")
	}
}

func TestRecibosElDiaDeLaFechaLimiteSigueVigente(t *testing.T) {
	if e := clasificarPago("SIN_PAGAR", "2027-01-09", "2027-01-09"); e.estado != ReciboPendiente {
		t.Errorf("mismo día: %s", e.estado)
	}
	if e := clasificarPago("SIN_PAGAR", "2027-01-09", "2027-01-10"); e.estado != ReciboVencido {
		t.Errorf("día siguiente: %s", e.estado)
	}
}

func muchos(n int) []string {
	var r []string
	for i := 1; i <= n; i++ {
		r = append(r, fmt.Sprintf("%d/2024", i))
	}
	return r
}

func TestRecibosBloquesDe200YCache(t *testing.T) {
	s := &servicioFalso{responde: todos("PAGADO")}
	s.montar(t)
	estadosRecibos(muchos(450), cfgRecibos, "Bearer x", 0)
	if len(s.bloques) != 3 || len(s.bloques[0]) != 200 || len(s.bloques[1]) != 200 || len(s.bloques[2]) != 50 {
		t.Fatalf("bloques: %d", len(s.bloques))
	}
	estadosRecibos(muchos(450), cfgRecibos, "Bearer x", 0)
	if len(s.bloques) != 3 {
		t.Errorf("los pagados salen de la caché: %d llamadas", len(s.bloques))
	}
}

func TestRecibosSinTokenNoLlamaNiUsaLaCache(t *testing.T) {
	s := &servicioFalso{responde: todos("PAGADO")}
	s.montar(t)
	estadosRecibos([]string{"1/2024"}, cfgRecibos, "Bearer x", 0)
	res := estadosRecibos([]string{"1/2024", ""}, cfgRecibos, "", 0)
	if res["1/2024"] != ReciboSinVerificar || res[""] != ReciboSinRecibo || len(s.bloques) != 1 {
		t.Errorf("%v llamadas %d", res, len(s.bloques))
	}
}

func TestRecibosSinNadaQueConsultarNoLlama(t *testing.T) {
	s := &servicioFalso{responde: todos("PAGADO")}
	s.montar(t)
	estadosRecibos([]string{"", "0/<nil>"}, cfgRecibos, "Bearer x", 0)
	if len(s.bloques) != 0 {
		t.Errorf("llamadas: %d", len(s.bloques))
	}
}

func TestRecibosFallosQuedanSinVerificarYNoSeRecuerdan(t *testing.T) {
	for _, codigo := range []int{401, 500, 302} {
		s := &servicioFalso{codigo: codigo, responde: todos("PAGADO")}
		s.montar(t)
		res := estadosRecibos(muchos(250), cfgRecibos, "Bearer x", 0)
		for r, e := range res {
			if e != ReciboSinVerificar {
				t.Fatalf("%d: %s quedó %s", codigo, r, e)
			}
		}
		esperadas := 2
		if codigo == 401 { // con 401 no se insiste con los demás bloques
			esperadas = 1
		}
		if len(res) != 250 || len(s.bloques) != esperadas {
			t.Errorf("%d: %d recibos, %d llamadas", codigo, len(res), len(s.bloques))
		}
		s.codigo = 0
		if r := estadosRecibos([]string{"1/2024"}, cfgRecibos, "Bearer x", 0); r["1/2024"] != ReciboPago {
			t.Errorf("%d: el fallo quedó recordado: %s", codigo, r["1/2024"])
		}
	}
}

func TestRecibosServicioCaido(t *testing.T) {
	antes := beego.AppConfig.String("CondorService")
	beego.AppConfig.Set("CondorService", "http://127.0.0.1:1/")
	defer beego.AppConfig.Set("CondorService", antes)
	limpiarCachePago()
	if r := estadosRecibosDescarga([]string{"1/2024"}, cfgRecibos, "Bearer x", time.Second); r["1/2024"] != ReciboSinVerificar {
		t.Errorf("%v", r)
	}
}

func TestRecibosDemora(t *testing.T) {
	s := &servicioFalso{demora: time.Second, responde: todos("PAGADO")}
	s.montar(t)
	recibos := []string{"", "1/2024", "2/2024"}
	// presupuesto de la petición agotado: en pantalla "Sin verificar", en la descarga quedan sin procesar
	if r := estadosRecibos(recibos, cfgRecibos, "Bearer x", 100*time.Millisecond); r["1/2024"] != ReciboSinVerificar {
		t.Errorf("pantalla: %v", r)
	}
	r := estadosRecibosDescarga(recibos, cfgRecibos, "Bearer x", 100*time.Millisecond)
	if len(r) != 1 || r[""] != ReciboSinRecibo {
		t.Errorf("descarga: %v", r)
	}
	// tiempo por consulta agotado: es un fallo del servicio, también en la descarga
	corta := cfgRecibos
	corta.TimeoutPago = 100 * time.Millisecond
	if r := estadosRecibosDescarga(recibos, corta, "Bearer x", 10*time.Second); r["2/2024"] != ReciboSinVerificar {
		t.Errorf("por consulta: %v", r)
	}
}

func TestRecibosElTokenNoSeGuarda(t *testing.T) {
	s := &servicioFalso{responde: todos("PAGADO")}
	s.montar(t)
	estadosRecibos([]string{"1/2024"}, cfgRecibos, "Bearer secreto-uno", 0)
	estadosRecibos([]string{"2/2024"}, cfgRecibos, "Bearer secreto-dos", 0)
	if s.tokens[0] != "Bearer secreto-uno" || s.tokens[1] != "Bearer secreto-dos" {
		t.Errorf("tokens %v", s.tokens)
	}
	if v := fmt.Sprintf("%v", cachePago); strings.Contains(v, "secreto") {
		t.Error("el token quedó en la caché")
	}
}

func TestDireccionConsultaPagos(t *testing.T) {
	const condor = "http://servidor.invalid/condor_crud"
	esperada := condor + "/v1/recibos-inscripcion/consulta-pagos"
	for nombre, caso := range map[string]struct{ valor, direccion string }{
		"sin barra":     {condor, esperada},
		"con barra":     {condor + "/", esperada},
		"vacía":         {"", ""},
		"solo espacios": {"  ", ""},
	} {
		if d := direccionConsultaPagos(caso.valor); d != caso.direccion {
			t.Errorf("%s: %q, se esperaba %q", nombre, d, caso.direccion)
		}
	}
}

func TestRecibosSinCondorService(t *testing.T) {
	antes := beego.AppConfig.String("CondorService")
	beego.AppConfig.Set("CondorService", "")
	defer beego.AppConfig.Set("CondorService", antes)
	limpiarCachePago()
	r := estadosRecibos([]string{"1/2024", ""}, cfgRecibos, "Bearer x", 0)
	if r["1/2024"] != ReciboSinVerificar || r[""] != ReciboSinRecibo {
		t.Errorf("%v", r)
	}
}
