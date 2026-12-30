package services

// Estado del pago de los recibos de inscripción, con la consulta por lote del servicio de recibos.
//
// El servicio exige el token del usuario: se reenvía el Authorization que llegó al MID, solo a este servicio. No se
// guarda, no se escribe en el log y no se comparte entre peticiones (viaja como argumento).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/astaxie/beego"
	"github.com/astaxie/beego/logs"
	"github.com/udistrital/utils_oas/time_bogota"
)

const (
	rutaConsultaPagos = "v1/recibos-inscripcion/consulta-pagos" // dentro de condor_crud
	bloqueRecibos     = 200                                     // recibos por llamada; las llamadas van una tras otra
)

var errAutenticacion = errors.New("el servicio de recibos respondió 401")

// claveRecibo identifica un recibo: el número solo se repite entre años.
type claveRecibo struct {
	Ano       int `json:"ano"`
	Secuencia int `json:"secuencia"`
}

type estadoConsultado struct {
	estado      string
	fechaLimite string // AAAA-MM-DD; solo en pendientes y vencidos
}

// direccionConsultaPagos arma la dirección a partir de la de condor_crud, con o sin barra al final. Vacía si no está
// configurada.
func direccionConsultaPagos(condor string) string {
	base := strings.TrimRight(strings.TrimSpace(condor), "/")
	if base == "" {
		return ""
	}
	return base + "/" + rutaConsultaPagos
}

func reciboSinNumero(r string) bool {
	r = strings.TrimSpace(r)
	return r == "" || r == "0/<nil>" || r == "<nil>" || strings.HasPrefix(r, "0/")
}

// leerClaveRecibo interpreta el número guardado en la inscripción, "secuencia/año".
func leerClaveRecibo(recibo string) (claveRecibo, bool) {
	partes := strings.Split(strings.TrimSpace(recibo), "/")
	if len(partes) != 2 {
		return claveRecibo{}, false
	}
	secuencia, errS := strconv.Atoi(partes[0])
	ano, errA := strconv.Atoi(partes[1])
	if errS != nil || errA != nil || secuencia <= 0 || ano <= 0 {
		return claveRecibo{}, false
	}
	return claveRecibo{Ano: ano, Secuencia: secuencia}, true
}

// estadosRecibos es la verificación del listado de pantalla: devuelve el estado de cada recibo (una de las constantes
// Recibo*). Lo que no responda dentro del presupuesto queda "Sin verificar".
func estadosRecibos(recibos []string, cfg configListadoSnp, autorizacion string, presupuesto time.Duration) map[string]string {
	res, noProcesados := resolverRecibos(recibos, cfg, autorizacion, presupuesto)
	for r := range noProcesados {
		res[r] = ReciboSinVerificar
	}
	return res
}

// estadosRecibosDescarga es lo mismo para la descarga por bloques, con una diferencia: lo que no alcanzó a consultarse
// dentro del presupuesto NO aparece en el resultado (queda "sin procesar" y el cliente lo vuelve a pedir).
func estadosRecibosDescarga(recibos []string, cfg configListadoSnp, autorizacion string, presupuesto time.Duration) map[string]string {
	res, _ := resolverRecibos(recibos, cfg, autorizacion, presupuesto)
	return res
}

var (
	cachePagoMu sync.Mutex
	cachePago   = map[string]entradaCache{}
)

// resolverRecibos consulta en bloques los recibos que no estén en la caché (un pagado se recuerda cfg.CachePago, los
// demás cfg.CacheNoPago y "Sin verificar" no se recuerda). Devuelve el estado de los resueltos y el conjunto de los que
// el presupuesto no dejó consultar.
func resolverRecibos(recibos []string, cfg configListadoSnp, autorizacion string, presupuesto time.Duration) (map[string]string, map[string]bool) {
	res := map[string]string{}
	noProcesados := map[string]bool{}
	textos := map[claveRecibo][]string{} // textos del recibo que corresponden a cada par año y secuencia
	var claves []claveRecibo
	sinToken := strings.TrimSpace(autorizacion) == ""
	porAutenticacion, ilegibles := 0, 0

	ahora := time.Now()
	cachePagoMu.Lock()
	for _, r := range recibos {
		if _, hecho := res[r]; hecho {
			continue
		}
		if reciboSinNumero(r) {
			res[r] = ReciboSinRecibo
			continue
		}
		clave, legible := leerClaveRecibo(r)
		if !legible {
			res[r] = ReciboSinVerificar
			ilegibles++
			continue
		}
		if sinToken {
			res[r] = ReciboSinVerificar
			porAutenticacion++
			continue
		}
		if e, ok := cachePago[r]; ok && ahora.Before(e.expira) {
			res[r] = e.valor.(string)
			continue
		}
		res[r] = ReciboSinVerificar // hasta que el servicio diga otra cosa
		if _, visto := textos[clave]; !visto {
			claves = append(claves, clave)
		}
		textos[clave] = append(textos[clave], r)
	}
	cachePagoMu.Unlock()

	if ilegibles > 0 {
		logs.Warn(fmt.Sprintf("consulta de recibos: %d número(s) de recibo sin el formato secuencia/año quedan Sin verificar", ilegibles))
	}
	if porAutenticacion > 0 {
		logs.Warn(fmt.Sprintf("consulta de recibos: %d recibo(s) Sin verificar por autenticación: la petición llegó sin cabecera Authorization", porAutenticacion))
	}
	direccion := direccionConsultaPagos(beego.AppConfig.String("CondorService"))
	if direccion == "" && len(claves)+porAutenticacion > 0 {
		logs.Error(fmt.Sprintf("consulta de recibos: %d recibo(s) Sin verificar: CONDOR_SERVICE no está configurada", len(claves)+porAutenticacion))
		return res, noProcesados
	}
	if len(claves) == 0 {
		return res, noProcesados
	}

	ctx := context.Background()
	if presupuesto > 0 {
		var cancelar context.CancelFunc
		ctx, cancelar = context.WithTimeout(ctx, presupuesto)
		defer cancelar()
	}
	// no se siguen redirecciones: el token solo va al servicio configurado
	cliente := &http.Client{Timeout: cfg.TimeoutPago, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	for inicio := 0; inicio < len(claves); inicio += bloqueRecibos {
		fin := inicio + bloqueRecibos
		if fin > len(claves) {
			fin = len(claves)
		}
		bloque := claves[inicio:fin]
		var estados map[claveRecibo]estadoConsultado
		var err error
		if ctx.Err() == nil {
			estados, err = consultarPagos(ctx, cliente, direccion, autorizacion, bloque)
		}
		if ctx.Err() != nil && estados == nil { // se acabó el presupuesto: este bloque y los siguientes quedan sin procesar
			logs.Warn(fmt.Sprintf("consulta de recibos: el tiempo de la petición no alcanzó para %d recibo(s)", len(claves)-inicio))
			for _, clave := range claves[inicio:] {
				for _, r := range textos[clave] {
					delete(res, r)
					noProcesados[r] = true
				}
			}
			break
		}
		if errors.Is(err, errAutenticacion) { // los demás bloques irían con el mismo token
			logs.Warn(fmt.Sprintf("consulta de recibos: %d recibo(s) Sin verificar por autenticación: %v", len(claves)-inicio, err))
			break
		}
		if err != nil {
			logs.Error(fmt.Sprintf("consulta de recibos: %d recibo(s) Sin verificar: %v", len(bloque), err))
			continue
		}
		guardarEstados(res, textos, estados, cfg)
	}
	return res, noProcesados
}

// guardarEstados lleva la respuesta de un bloque a los textos de recibo, cruzando por año y secuencia. Lo que no vino
// en la respuesta se queda "Sin verificar".
func guardarEstados(res map[string]string, textos map[claveRecibo][]string, estados map[claveRecibo]estadoConsultado, cfg configListadoSnp) {
	cachePagoMu.Lock()
	defer cachePagoMu.Unlock()
	fechasLimiteMu.Lock()
	defer fechasLimiteMu.Unlock()
	for clave, c := range estados {
		if c.estado == ReciboSinVerificar {
			continue
		}
		duracion := cfg.CacheNoPago
		if c.estado == ReciboPago {
			duracion = cfg.CachePago
		}
		for _, r := range textos[clave] {
			res[r] = c.estado
			cachePago[r] = entradaCache{expira: time.Now().Add(duracion), valor: c.estado}
			if c.fechaLimite != "" {
				fechasLimiteRecibo[strings.TrimSpace(r)] = c.fechaLimite
			}
		}
	}
}

// consultarPagos hace una llamada con un bloque de recibos. Los errores nunca incluyen la cabecera Authorization.
func consultarPagos(ctx context.Context, cliente *http.Client, direccion, autorizacion string, bloque []claveRecibo) (map[claveRecibo]estadoConsultado, error) {
	cuerpo, err := json.Marshal(map[string]interface{}{"recibos": bloque})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, direccion, bytes.NewReader(cuerpo))
	if err != nil {
		return nil, errors.New("la dirección del servicio de recibos no es válida")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", autorizacion)
	resp, err := cliente.Do(req)
	if err != nil {
		return nil, fmt.Errorf("el servicio de recibos no respondió: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errAutenticacion
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("el servicio de recibos respondió %d", resp.StatusCode)
	}
	var respuesta struct {
		Success *bool
		Data    []map[string]interface{}
	}
	decodificador := json.NewDecoder(resp.Body)
	decodificador.UseNumber()
	if err := decodificador.Decode(&respuesta); err != nil {
		return nil, fmt.Errorf("la respuesta del servicio de recibos no se pudo leer: %v", err)
	}
	if respuesta.Success != nil && !*respuesta.Success {
		return nil, errors.New("el servicio de recibos informó un error")
	}

	hoy := time_bogota.Tiempo_bogota().Format("2006-01-02")
	estados := map[claveRecibo]estadoConsultado{}
	for _, d := range respuesta.Data {
		ano, errA := strconv.Atoi(fmt.Sprint(d["ano"]))
		secuencia, errS := strconv.Atoi(fmt.Sprint(d["secuencia"]))
		if errA != nil || errS != nil {
			continue
		}
		clave := claveRecibo{Ano: ano, Secuencia: secuencia}
		actual := clasificarPago(fmt.Sprint(d["resultado"]), d["fechaLimite"], hoy)
		if previo, repetido := estados[clave]; repetido && previo != actual {
			actual = estadoConsultado{estado: ReciboSinVerificar}
		}
		estados[clave] = actual
	}
	return estados, nil
}

// clasificarPago traduce el resultado del servicio. Lo que no se reconoce queda "Sin verificar": nunca se da por
// pagado ni por no pagado. hoy es la fecha de Bogotá (AAAA-MM-DD); el día de la fecha límite todavía se puede pagar.
func clasificarPago(resultado string, fechaLimite interface{}, hoy string) estadoConsultado {
	switch resultado {
	case "PAGADO":
		return estadoConsultado{estado: ReciboPago}
	case "NO_ENCONTRADO":
		return estadoConsultado{estado: ReciboNoEncontrado}
	case "SIN_PAGAR":
		texto, _ := fechaLimite.(string)
		if len(texto) < 10 {
			break
		}
		limite := texto[:10]
		if _, err := time.Parse("2006-01-02", limite); err != nil {
			break
		}
		if limite < hoy {
			return estadoConsultado{estado: ReciboVencido, fechaLimite: limite}
		}
		return estadoConsultado{estado: ReciboPendiente, fechaLimite: limite}
	}
	return estadoConsultado{estado: ReciboSinVerificar}
}

// fechasLimiteRecibo guarda, por número de recibo, la fecha límite de pago de los pendientes y vencidos. Es un dato
// accesorio para explicar el estado: no interviene en la clasificación.
var (
	fechasLimiteMu     sync.Mutex
	fechasLimiteRecibo = map[string]string{}
)

func fechaLimiteConocida(recibo string) string {
	fechasLimiteMu.Lock()
	defer fechasLimiteMu.Unlock()
	return fechasLimiteRecibo[strings.TrimSpace(recibo)]
}
