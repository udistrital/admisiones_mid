package services

// Descarga del archivo de SNP de pregrado, por bloques — issue #389.
//
// El archivo es de todo el periodo y de toda la universidad: este servicio ignora facultad y programa. El cliente pide
// bloques consecutivos (desplazamiento + límite) y arma el archivo con las filas pagadas. Cada bloque verifica el pago
// de sus filas con la consulta de pagos por lote (estadosRecibosDescarga), con caché y el
// mismo presupuesto de tiempo por llamada que el cargue de la #386. Lo que el presupuesto no alcanza no se devuelve:
// la respuesta trae solo el tramo inicial de filas resueltas y `Siguiente` indica desde dónde pedir el resto.

import (
	"github.com/astaxie/beego"
	"github.com/udistrital/utils_oas/requestresponse"
)

// BloqueDescargaSnp es la respuesta del endpoint de descarga.
type BloqueDescargaSnp struct {
	PeriodoId       int              `json:"PeriodoId"`
	Total           int              `json:"Total"` // fichas activas de pregrado del periodo (toda la universidad)
	Desplazamiento  int              `json:"Desplazamiento"`
	Limite          int              `json:"Limite"`
	Siguiente       int              `json:"Siguiente"`   // desplazamiento desde el que se pide el próximo bloque
	SinProcesar     int              `json:"SinProcesar"` // filas del bloque que el presupuesto no alcanzó (vuelven a pedirse)
	Terminado       bool             `json:"Terminado"`
	SinDatosPersona bool             `json:"SinDatosPersona,omitempty"`
	Filas           []FilaListadoSnp `json:"Filas"`
}

type configDescargaSnp struct {
	LimiteDefecto int
	LimiteMaximo  int
}

func leerConfiguracionDescargaSnp() configDescargaSnp {
	positivo := func(clave string, def int) int {
		if v := beego.AppConfig.DefaultInt(clave, def); v > 0 {
			return v
		}
		return def
	}
	return configDescargaSnp{
		LimiteDefecto: positivo("DescargaSnpLimiteDefecto", 100),
		LimiteMaximo:  positivo("DescargaSnpLimiteMaximo", 200),
	}
}

// ConsultarDescargaSnpPregrado es el servicio detrás de GET /v1/admision/descarga-snp-pregrado.
func ConsultarDescargaSnpPregrado(periodo, desplazamiento, limite int, autorizacion string) requestresponse.APIResponse {
	cfgDescarga := leerConfiguracionDescargaSnp()
	if limite <= 0 {
		limite = cfgDescarga.LimiteDefecto
	}
	if limite > cfgDescarga.LimiteMaximo {
		limite = cfgDescarga.LimiteMaximo
	}
	if periodo <= 0 || desplazamiento < 0 {
		return requestresponse.APIResponseDTO(false, 400, nil, "periodo es obligatorio y el desplazamiento no puede ser negativo")
	}
	cfgPago := leerConfiguracionListadoSnp()
	// El tiempo total de la llamada es el mismo que el del cargue de la #386 (debe quedar por debajo del tiempo del gateway).
	presupuesto := leerConfiguracionCargueSnp().Presupuesto
	cli := nuevosClientesListadoSnp(leerConfiguracionCargueSnp())
	pago := func(recibos []string) map[string]string {
		return estadosRecibosDescarga(recibos, cfgPago, autorizacion, presupuesto)
	}
	res, err := construirBloqueDescarga(periodo, desplazamiento, limite, cli, pago)
	if err != nil {
		return respuesta502(err, "No se pudo consultar el bloque de la descarga: "+err.Error()+".")
	}
	return requestresponse.APIResponseDTO(true, 200, res)
}

// construirBloqueDescarga arma un bloque. pago devuelve el estado de cada recibo que alcanzó a resolver; un recibo que
// falta en su resultado es una fila sin procesar. Solo se devuelve el tramo inicial de filas resueltas, de modo que el
// cliente avanza con `Siguiente` sin perder ni repetir filas.
func construirBloqueDescarga(periodo, desplazamiento, limite int, cli clientesListadoSnp, pago consultaEstadosRecibo) (BloqueDescargaSnp, error) {
	res := BloqueDescargaSnp{PeriodoId: periodo, Desplazamiento: desplazamiento, Limite: limite, Siguiente: desplazamiento, Filas: []FilaListadoSnp{}}
	total, err := cli.ContarFichas(periodo, 0)
	if err != nil {
		return res, err
	}
	res.Total = total
	if desplazamiento >= total {
		res.Terminado = true
		return res, nil
	}
	fichas, err := cli.PaginaFichas(periodo, 0, desplazamiento, limite)
	if err != nil {
		return res, err
	}
	if len(fichas) == 0 { // el total cambió entre las dos consultas
		res.Terminado = true
		return res, nil
	}

	ids := make([]int, 0, len(fichas))
	vistos := map[int]bool{}
	recibos := make([]string, 0, len(fichas))
	for _, f := range fichas {
		if !vistos[f.PersonaId] {
			vistos[f.PersonaId] = true
			ids = append(ids, f.PersonaId)
		}
		recibos = append(recibos, f.Recibo)
	}
	var estados map[string]string
	hecho := make(chan struct{})
	go func() { // el pago es lo más lento: corre mientras se consultan las personas
		defer close(hecho)
		estados = pago(recibos)
	}()
	personas, errPersonas := cli.Personas(ids)
	<-hecho
	if errPersonas != nil {
		res.SinDatosPersona = true
		personas = map[int]personaListado{}
	}

	resueltas := 0
	for resueltas < len(fichas) {
		if _, ok := estados[fichas[resueltas].Recibo]; !ok {
			break
		}
		resueltas++
	}
	res.Filas = armarFilasListado(fichas[:resueltas], desplazamiento, personas, estados)
	res.SinProcesar = len(fichas) - resueltas
	res.Siguiente = desplazamiento + resueltas
	res.Terminado = res.Siguiente >= total
	return res, nil
}
