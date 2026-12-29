package services

// Listado de SNP de pregrado — issue #389.
//
// Devuelve, paginado, a los aspirantes de pregrado de un periodo que tienen ficha activa del examen de Estado
// (inscripcion_pregrado), de cualquier estado de inscripción y sin importar si pagaron. Facultad y programa son solo
// filtros de consulta. Todo se pide en bloque: no hay una petición por fila a los CRUD.
//
// El estado del pago se verifica solo para las filas de la página devuelta. Esa verificación está aislada en
// consultaEstadosRecibo: recibe la lista de recibos y devuelve el estado de cada uno. Hoy lo resuelve
// estadosRecibosJbpm con una llamada al JBPM por recibo (concurrencia limitada y caché); si el JBPM ofrece una
// consulta por lote, solo se cambia esa función.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/astaxie/beego"
	"github.com/udistrital/admisiones_mid/models"
	"github.com/udistrital/utils_oas/requestresponse"
)

// Estados del recibo que devuelve el listado.
const (
	ReciboPago         = "Pago"
	ReciboPendiente    = "Pendiente pago"
	ReciboVencido      = "Vencido"
	ReciboSinRecibo    = "Sin recibo"           // la inscripción no tiene número de recibo
	ReciboNoEncontrado = "Recibo no encontrado" // tiene número, pero el JBPM no conoce ese recibo
	ReciboSinVerificar = "Sin verificar"        // el JBPM no respondió bien o a tiempo: no se sabe si pagó
)

// reciboConEstadosDistintos es el valor interno (y el que se guarda en la caché) de un número para el que el JBPM
// devolvió varios recibos que no dicen lo mismo. Hacia afuera sale como "Sin verificar" con su motivo.
const (
	reciboConEstadosDistintos = "Varios recibos"
	MotivoVariosRecibos       = "el JBPM devolvió varios recibos con ese número y estados distintos"
)

// ---------------------------------------------------------------------------------------------------------------
// Configuración

type configListadoSnp struct {
	LimiteDefecto     int
	LimiteMaximo      int
	TrabajadoresPago  int
	TimeoutPago       time.Duration // por consulta al JBPM (la descarga usa solo este límite)
	PresupuestoPagina time.Duration // tiempo total para verificar los pagos de una página del listado
	CachePago         time.Duration // recibos pagados: un pago no se revierte
	CacheNoPago       time.Duration // el resto de estados; "Sin verificar" nunca se guarda
}

func leerConfiguracionListadoSnp() configListadoSnp {
	positivo := func(clave string, def int) int {
		if v := beego.AppConfig.DefaultInt(clave, def); v > 0 {
			return v
		}
		return def
	}
	return configListadoSnp{
		LimiteDefecto:     positivo("ListadoSnpLimiteDefecto", 25),
		LimiteMaximo:      positivo("ListadoSnpLimiteMaximo", 100),
		TrabajadoresPago:  positivo("ListadoSnpTrabajadoresPago", 8),
		TimeoutPago:       time.Duration(positivo("ListadoSnpTimeoutPagoSegundos", 15)) * time.Second,
		PresupuestoPagina: time.Duration(positivo("ListadoSnpPresupuestoPagoSegundos", 5)) * time.Second,
		CachePago:         time.Duration(positivo("ListadoSnpCachePagoSegundos", 600)) * time.Second,
		CacheNoPago:       time.Duration(positivo("ListadoSnpCacheNoPagoSegundos", 60)) * time.Second,
	}
}

// ---------------------------------------------------------------------------------------------------------------
// Estructuras de la respuesta

// FilaListadoSnp es una fila del listado.
type FilaListadoSnp struct {
	Orden           int         `json:"Orden"`
	FichaId         int         `json:"FichaId"`
	InscripcionId   int         `json:"InscripcionId"`
	PersonaId       int         `json:"PersonaId"`
	ProgramaId      int         `json:"ProgramaId"`
	Credencial      int         `json:"Credencial"`
	Snp             string      `json:"Snp"`
	DocumentoExamen string      `json:"DocumentoExamen"` // NumeroIdentificacionIcfes de la ficha
	Documento       string      `json:"Documento"`       // documento(s) actuales de la persona
	Nombre          string      `json:"Nombre"`
	Correo          string      `json:"Correo"`
	Telefono        string      `json:"Telefono"`
	TipoInscripcion string      `json:"TipoInscripcion"`
	Estado          string      `json:"Estado"`
	EstadoCodigo    string      `json:"EstadoCodigo"`
	NotaFinal       interface{} `json:"NotaFinal"`
	Recibo          string      `json:"Recibo"`
	EstadoRecibo    string      `json:"EstadoRecibo"`
	MotivoRecibo    string      `json:"MotivoRecibo,omitempty"` // por qué quedó "Sin verificar", cuando no es un fallo del JBPM
	FechaLimite     string      `json:"FechaLimite,omitempty"`  // AAAA-MM-DD; solo en recibos pendientes o vencidos que el JBPM conoce
}

// ListadoSnpPregrado es la respuesta del endpoint.
type ListadoSnpPregrado struct {
	PeriodoId       int              `json:"PeriodoId"`
	ProgramaId      int              `json:"ProgramaId,omitempty"`
	FacultadId      int              `json:"FacultadId,omitempty"`
	Limite          int              `json:"Limite"`
	Desplazamiento  int              `json:"Desplazamiento"`
	ConFicha        int              `json:"ConFicha"`                  // aspirantes de pregrado del periodo con ficha activa (dentro del filtro)
	SinFicha        int              `json:"SinFicha"`                  // inscripciones activas de pregrado del periodo sin ficha (dentro del filtro)
	SinDatosPersona bool             `json:"SinDatosPersona,omitempty"` // no se pudieron consultar nombres, documentos o correos
	Busqueda        string           `json:"Busqueda,omitempty"`        // texto buscado (SNP, documento o nombre); si viene, el listado son solo las coincidencias
	Coincidencias   int              `json:"Coincidencias"`             // con Busqueda: fichas que coinciden dentro del periodo y el filtro
	Truncado        bool             `json:"Truncado,omitempty"`        // con Busqueda: hubo más coincidencias de las que se traen; hay que precisar el texto
	Filas           []FilaListadoSnp `json:"Filas"`
}

// ---------------------------------------------------------------------------------------------------------------
// Acceso a los CRUD (interfaz para poder probar la lógica sin red)

type fichaListado struct {
	FichaId         int
	InscripcionId   int
	PersonaId       int
	ProgramaId      int
	Credencial      int
	Snp             string
	DocumentoExamen string
	Recibo          string
	Estado          string
	EstadoCodigo    string
	Tipo            string
	NotaFinal       interface{}
}

type personaListado struct {
	Nombre     string
	Correo     string
	Telefono   string
	Documentos []string
}

type clientesListadoSnp interface {
	// ProgramasDeFacultad devuelve los programas de pregrado de la facultad, en el orden que da el servicio.
	ProgramasDeFacultad(facultad int) ([]int, error)
	// ContarFichas cuenta las fichas activas del periodo; programa 0 = todo el pregrado del periodo.
	ContarFichas(periodo, programa int) (int, error)
	// ContarInscripciones cuenta las inscripciones activas de pregrado del periodo; programas nil = todas.
	ContarInscripciones(periodo int, programas []int) (int, error)
	// PaginaFichas devuelve las fichas de [offset, offset+limite) ordenadas por Id; programa 0 = todo el pregrado.
	PaginaFichas(periodo, programa, offset, limite int) ([]fichaListado, error)
	// BuscarFichas devuelve las fichas activas del periodo (y del programa, si es > 0) cuyo SNP o documento del examen
	// contienen el texto, o cuya persona tiene un nombre o un documento que lo contiene. Trae a lo sumo `tope`
	// coincidencias; truncado indica que había más. Ordenadas por Id de ficha.
	BuscarFichas(periodo, programa int, texto string, tope int) (fichas []fichaListado, truncado bool, err error)
	// Personas resuelve nombre, correo, teléfono y documentos de varias personas en una consulta por tipo de dato.
	Personas(ids []int) (map[int]personaListado, error)
}

// consultaEstadosRecibo recibe una lista de números de recibo y devuelve el estado de cada uno (una de las
// constantes Recibo*). Toda clave pedida debe estar en el resultado. Es el único punto que habla con el JBPM.
type consultaEstadosRecibo func(recibos []string) map[string]string

// ---------------------------------------------------------------------------------------------------------------
// Punto de entrada

// ConsultarListadoSnpPregrado es el servicio detrás de GET /v1/admision/listado-snp-pregrado.
func ConsultarListadoSnpPregrado(periodo, programa, facultad, limite, desplazamiento int, busqueda string) requestresponse.APIResponse {
	cfg := leerConfiguracionListadoSnp()
	if limite <= 0 {
		limite = cfg.LimiteDefecto
	}
	if limite > cfg.LimiteMaximo {
		limite = cfg.LimiteMaximo
	}
	if periodo <= 0 || desplazamiento < 0 {
		return requestresponse.APIResponseDTO(false, 400, nil, "periodo es obligatorio y el desplazamiento no puede ser negativo")
	}
	cli := nuevosClientesListadoSnp(leerConfiguracionCargueSnp())
	pago := func(recibos []string) map[string]string {
		return estadosRecibosJbpm(recibos, cfg, cfg.PresupuestoPagina)
	}
	res, err := construirListadoSnp(periodo, programa, facultad, limite, desplazamiento, strings.TrimSpace(busqueda), cli, pago, cfg.TrabajadoresPago)
	if err != nil {
		return respuesta502(err, "No se pudo consultar el listado: "+err.Error()+".")
	}
	return requestresponse.APIResponseDTO(true, 200, res)
}

// ---------------------------------------------------------------------------------------------------------------
// Núcleo

type tramoFichas struct {
	programa int // 0 = todo el pregrado del periodo
	cuantas  int
}

func construirListadoSnp(periodo, programa, facultad, limite, desplazamiento int, busqueda string, cli clientesListadoSnp, pago consultaEstadosRecibo, trabajadores int) (ListadoSnpPregrado, error) {
	res := ListadoSnpPregrado{PeriodoId: periodo, ProgramaId: programa, FacultadId: facultad,
		Limite: limite, Desplazamiento: desplazamiento, Busqueda: busqueda, Filas: []FilaListadoSnp{}}

	// Alcance: el programa manda sobre la facultad; sin ninguno se toma todo el pregrado del periodo (alcance nil).
	var alcance []int
	switch {
	case programa > 0:
		alcance = []int{programa}
	case facultad > 0:
		ps, err := cli.ProgramasDeFacultad(facultad)
		if err != nil {
			return res, err
		}
		if len(ps) == 0 {
			return res, nil
		}
		alcance = ps
	}

	// Cuántas fichas hay en cada programa. El CRUD de fichas no acepta varios valores en el filtro de programa,
	// así que con una facultad se cuenta programa por programa y la página se arma por tramos.
	var tramos []tramoFichas
	if alcance == nil {
		n, err := cli.ContarFichas(periodo, 0)
		if err != nil {
			return res, err
		}
		tramos = []tramoFichas{{0, n}}
	} else {
		cuentas := make([]int, len(alcance))
		errores := make([]error, len(alcance))
		ejecutarEnParalelo(len(alcance), trabajadores, func(i int) {
			cuentas[i], errores[i] = cli.ContarFichas(periodo, alcance[i])
		})
		for i, p := range alcance {
			if errores[i] != nil {
				return res, errores[i]
			}
			tramos = append(tramos, tramoFichas{p, cuentas[i]})
		}
	}
	for _, t := range tramos {
		res.ConFicha += t.cuantas
	}
	inscripciones, err := cli.ContarInscripciones(periodo, alcance)
	if err != nil {
		return res, err
	}
	if res.SinFicha = inscripciones - res.ConFicha; res.SinFicha < 0 {
		res.SinFicha = 0
	}

	// Página: se recorren los tramos y se pide a cada uno solo la parte que cae en [desplazamiento, desplazamiento+limite).
	// Con búsqueda, las coincidencias se traen completas (son pocas, con tope) y se pagina en memoria.
	var fichas []fichaListado
	inicio, restante := desplazamiento, limite
	if busqueda != "" {
		coincidencias, truncado, err := buscarEnAlcance(cli, periodo, programa, alcance, busqueda)
		if err != nil {
			return res, err
		}
		res.Coincidencias, res.Truncado = len(coincidencias), truncado
		if desplazamiento < len(coincidencias) {
			fin := desplazamiento + limite
			if fin > len(coincidencias) {
				fin = len(coincidencias)
			}
			fichas = coincidencias[desplazamiento:fin]
		}
		tramos = nil
	}
	for _, t := range tramos {
		if restante <= 0 {
			break
		}
		if inicio >= t.cuantas {
			inicio -= t.cuantas
			continue
		}
		tomar := t.cuantas - inicio
		if tomar > restante {
			tomar = restante
		}
		pagina, err := cli.PaginaFichas(periodo, t.programa, inicio, tomar)
		if err != nil {
			return res, err
		}
		fichas = append(fichas, pagina...)
		restante -= tomar
		inicio = 0
	}
	if len(fichas) == 0 {
		return res, nil
	}

	// Personas y pagos de las filas de la página.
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
	var wg sync.WaitGroup
	var estados map[string]string
	wg.Add(1)
	go func() { // el pago es lo más lento: corre mientras se consultan las personas
		defer wg.Done()
		estados = pago(recibos)
	}()
	personas, errPersonas := cli.Personas(ids)
	wg.Wait()
	if errPersonas != nil {
		res.SinDatosPersona = true
		personas = map[int]personaListado{}
	}

	res.Filas = armarFilasListado(fichas, desplazamiento, personas, estados)
	return res, nil
}

// topeBusquedaSnp es cuántas coincidencias se traen como máximo por cada forma de buscar y cuántas personas se
// resuelven a fichas. Si se rebasa, la respuesta lleva Truncado y el cliente pide precisar el texto.
const topeBusquedaSnp = 300

// buscarEnAlcance busca el texto en todo el periodo (o en el programa) y deja solo las fichas del alcance de la
// facultad, si lo hay (alcance nil = sin filtro de facultad; con programa, el alcance es ese programa).
func buscarEnAlcance(cli clientesListadoSnp, periodo, programa int, alcance []int, texto string) ([]fichaListado, bool, error) {
	fichas, truncado, err := cli.BuscarFichas(periodo, programa, texto, topeBusquedaSnp)
	if err != nil {
		return nil, false, err
	}
	if programa == 0 && alcance != nil {
		dentro := map[int]bool{}
		for _, p := range alcance {
			dentro[p] = true
		}
		filtradas := fichas[:0:0]
		for _, f := range fichas {
			if dentro[f.ProgramaId] {
				filtradas = append(filtradas, f)
			}
		}
		fichas = filtradas
	}
	return fichas, truncado, nil
}

// armarFilasListado une cada ficha con los datos de su persona y el estado de su recibo. Un recibo que falta en
// estados queda "Sin verificar" (listado de pantalla). Nunca devuelve nil, para que el JSON lleve [] y no null.
func armarFilasListado(fichas []fichaListado, desplazamiento int, personas map[int]personaListado, estados map[string]string) []FilaListadoSnp {
	filas := make([]FilaListadoSnp, 0, len(fichas))
	for i, f := range fichas {
		p := personas[f.PersonaId]
		estado, ok := estados[f.Recibo]
		if !ok {
			estado = ReciboSinVerificar
		}
		motivo := ""
		if estado == reciboConEstadosDistintos {
			estado, motivo = ReciboSinVerificar, MotivoVariosRecibos
		}
		filas = append(filas, FilaListadoSnp{
			Orden: desplazamiento + i + 1, FichaId: f.FichaId, InscripcionId: f.InscripcionId, PersonaId: f.PersonaId,
			ProgramaId: f.ProgramaId, Credencial: f.Credencial, Snp: f.Snp, DocumentoExamen: f.DocumentoExamen,
			Documento: strings.Join(p.Documentos, " / "), Nombre: p.Nombre, Correo: p.Correo, Telefono: p.Telefono,
			TipoInscripcion: f.Tipo, Estado: f.Estado, EstadoCodigo: f.EstadoCodigo, NotaFinal: f.NotaFinal,
			Recibo: f.Recibo, EstadoRecibo: estado, MotivoRecibo: motivo,
		})
		if estado == ReciboPendiente || estado == ReciboVencido {
			filas[len(filas)-1].FechaLimite = fechaLimiteConocida(f.Recibo)
		}
	}
	return filas
}

// ---------------------------------------------------------------------------------------------------------------
// Estado del pago (JBPM)

var (
	cachePagoMu sync.Mutex
	cachePago   = map[string]entradaCache{}
)

func reciboSinNumero(r string) bool {
	r = strings.TrimSpace(r)
	return r == "" || r == "0/<nil>" || r == "<nil>" || strings.HasPrefix(r, "0/")
}

// estadosRecibosJbpm es la función que consulta el pago de una lista de recibos para el listado de pantalla: devuelve
// el estado de cada uno (una de las constantes Recibo*). Hoy hace una llamada al JBPM por recibo distinto; si el JBPM
// ofrece una consulta por lote, solo se cambia esta función (y estadosRecibosJbpmDescarga).
//
// presupuesto es el tiempo total que se le da a toda la verificación (0 = sin presupuesto: cada consulta solo tiene el
// límite cfg.TimeoutPago). Lo que no responda dentro del presupuesto queda "Sin verificar".
func estadosRecibosJbpm(recibos []string, cfg configListadoSnp, presupuesto time.Duration) map[string]string {
	res, noProcesados := resolverRecibosJbpm(recibos, cfg, presupuesto)
	for r := range noProcesados {
		res[r] = ReciboSinVerificar
	}
	return res
}

// estadosRecibosJbpmDescarga es lo mismo para la descarga por bloques, con una diferencia: lo que no alcanzó a
// consultarse dentro del presupuesto NO aparece en el resultado (queda "sin procesar", el cliente lo vuelve a pedir),
// y "Sin verificar" queda solo para los recibos cuya consulta falló de verdad (error, tiempo por consulta, respuesta ilegible).
func estadosRecibosJbpmDescarga(recibos []string, cfg configListadoSnp, presupuesto time.Duration) map[string]string {
	res, _ := resolverRecibosJbpm(recibos, cfg, presupuesto)
	return res
}

// resolverRecibosJbpm es el núcleo de las dos: usa a lo sumo cfg.TrabajadoresPago llamadas a la vez y una caché por
// recibo (un recibo pagado se recuerda cfg.CachePago, los demás estados cfg.CacheNoPago y "Sin verificar" no se
// recuerda: el siguiente intento vuelve a preguntar). Devuelve el estado de los recibos resueltos y el conjunto de los
// que el presupuesto no dejó consultar (ni intentados ni cortados a medias).
func resolverRecibosJbpm(recibos []string, cfg configListadoSnp, presupuesto time.Duration) (map[string]string, map[string]bool) {
	res := map[string]string{}
	noProcesados := map[string]bool{}
	var pendientes []string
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
		if e, ok := cachePago[r]; ok && ahora.Before(e.expira) {
			res[r] = e.valor.(string)
			continue
		}
		res[r] = ""
		pendientes = append(pendientes, r)
	}
	cachePagoMu.Unlock()
	if len(pendientes) == 0 {
		return res, noProcesados
	}

	cliente := &http.Client{Timeout: cfg.TimeoutPago}
	base := beego.AppConfig.String("ConsultarReciboJbpmService")
	ctx := context.Background()
	if presupuesto > 0 {
		var cancelar context.CancelFunc
		ctx, cancelar = context.WithTimeout(ctx, presupuesto)
		defer cancelar()
	}
	obtenidos := make([]string, len(pendientes)) // "" = el presupuesto no alcanzó
	ejecutarEnParalelo(len(pendientes), cfg.TrabajadoresPago, func(i int) {
		if ctx.Err() != nil { // se acabó el presupuesto: esta consulta ni se intenta
			return
		}
		estado := consultarReciboJbpm(ctx, cliente, base, strings.TrimSpace(pendientes[i]))
		if estado == ReciboSinVerificar && ctx.Err() != nil { // la cortó el presupuesto: no es un fallo del JBPM
			return
		}
		obtenidos[i] = estado
	})

	cachePagoMu.Lock()
	defer cachePagoMu.Unlock()
	for i, r := range pendientes {
		if obtenidos[i] == "" {
			delete(res, r)
			noProcesados[r] = true
			continue
		}
		res[r] = obtenidos[i]
		switch obtenidos[i] {
		case ReciboSinVerificar:
		case ReciboPago:
			cachePago[r] = entradaCache{expira: time.Now().Add(cfg.CachePago), valor: obtenidos[i]}
		default:
			cachePago[r] = entradaCache{expira: time.Now().Add(cfg.CacheNoPago), valor: obtenidos[i]}
		}
	}
	return res, noProcesados
}

// fechasLimiteRecibo guarda, por número de recibo, la fecha límite de pago (AAAA-MM-DD) que informó el JBPM en la última
// consulta de un recibo pendiente o vencido. Es un dato accesorio para explicar el estado: no interviene en la clasificación.
var (
	fechasLimiteMu     sync.Mutex
	fechasLimiteRecibo = map[string]string{}
)

func fechaLimiteConocida(recibo string) string {
	fechasLimiteMu.Lock()
	defer fechasLimiteMu.Unlock()
	return fechasLimiteRecibo[strings.TrimSpace(recibo)]
}

// fechaLimiteReciboJbpm extrae la fecha límite (solo el día) de la respuesta del JBPM; vacío si no viene.
func fechaLimiteReciboJbpm(cuerpo interface{}) string {
	raiz, _ := cuerpo.(map[string]interface{})
	coleccion, _ := raiz["reciboCollection"].(map[string]interface{})
	var recibo map[string]interface{}
	switch v := coleccion["recibo"].(type) {
	case []interface{}:
		if len(v) > 0 {
			recibo, _ = v[0].(map[string]interface{})
		}
	case map[string]interface{}:
		recibo = v
	}
	f, _ := recibo["fecha_extraordinario"].(string)
	if len(f) >= 10 {
		return f[:10]
	}
	return ""
}

func consultarReciboJbpm(ctx context.Context, cliente *http.Client, base, recibo string) string {
	req, err := http.NewRequestWithContext(ctx, "GET", base+"consulta_recibo/"+recibo, nil)
	if err != nil {
		return ReciboSinVerificar
	}
	req.Header.Set("Accept", "application/json")
	resp, err := cliente.Do(req)
	if err != nil {
		return ReciboSinVerificar
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ReciboSinVerificar
	}
	var cuerpo interface{}
	if err := json.NewDecoder(resp.Body).Decode(&cuerpo); err != nil {
		return ReciboSinVerificar
	}
	estado := clasificarReciboJbpm(cuerpo)
	if estado == ReciboPendiente || estado == ReciboVencido {
		if f := fechaLimiteReciboJbpm(cuerpo); f != "" {
			fechasLimiteMu.Lock()
			fechasLimiteRecibo[recibo] = f
			fechasLimiteMu.Unlock()
		}
	}
	return estado
}

// clasificarReciboJbpm interpreta la respuesta de consulta_recibo. Una colección vacía significa que el JBPM no
// conoce el recibo ("Recibo no encontrado"); una forma que no se reconoce o una fecha ilegible deja el recibo sin
// verificar. El JBPM puede devolver varias filas para un número (una por pago, o recibos de personas distintas): si
// todas dicen lo mismo ese es el estado; si no, no se sabe cuál es el del aspirante.
func clasificarReciboJbpm(cuerpo interface{}) string {
	raiz, ok := cuerpo.(map[string]interface{})
	if !ok {
		return ReciboSinVerificar
	}
	coleccion, ok := raiz["reciboCollection"].(map[string]interface{})
	if !ok {
		return ReciboSinVerificar
	}
	var filas []interface{}
	switch v := coleccion["recibo"].(type) {
	case []interface{}:
		filas = v
	case map[string]interface{}:
		filas = []interface{}{v}
	case nil:
		return ReciboNoEncontrado
	}
	if len(filas) == 0 {
		return ReciboNoEncontrado
	}
	estado := ""
	for i, f := range filas {
		recibo, _ := f.(map[string]interface{})
		actual := ReciboNoEncontrado
		if recibo != nil {
			actual = clasificarFilaRecibo(recibo)
		}
		if i > 0 && actual != estado {
			return reciboConEstadosDistintos
		}
		estado = actual
	}
	return estado
}

// clasificarFilaRecibo da el estado de una de las filas de la respuesta.
func clasificarFilaRecibo(recibo map[string]interface{}) string {
	if fmt.Sprint(recibo["estado"]) == "A" && fmt.Sprint(recibo["pago"]) == "S" {
		return ReciboPago
	}
	limite, ok := recibo["fecha_extraordinario"].(string)
	if !ok {
		return ReciboSinVerificar
	}
	enTiempo, err := models.VerificarFechaLimite(limite)
	if err != nil {
		return ReciboSinVerificar
	}
	if enTiempo {
		return ReciboPendiente
	}
	return ReciboVencido
}

// ---------------------------------------------------------------------------------------------------------------
// Clientes HTTP

type clientesHTTPListadoSnp struct {
	*clientesHTTPCargueSnp
	infoTelefonoMu sync.Mutex
}

func nuevosClientesListadoSnp(cfg configCargueSnp) clientesListadoSnp {
	return &clientesHTTPListadoSnp{clientesHTTPCargueSnp: nuevosClientesHTTPCargueSnp(cfg).(*clientesHTTPCargueSnp)}
}

func consultaFichasListado(periodo, programa int) string {
	q := "Activo:true,InscripcionId.PeriodoId:" + strconv.Itoa(periodo) +
		",InscripcionId.Activo:true,InscripcionId.TipoInscripcionId.NivelId:1"
	if programa > 0 {
		q += ",InscripcionId.ProgramaAcademicoId:" + strconv.Itoa(programa)
	}
	return q
}

func (c *clientesHTTPListadoSnp) ProgramasDeFacultad(facultad int) ([]int, error) {
	l, err := c.lista(c.proyecto + "proyecto_academico_institucion?limit=0&fields=Id&query=NivelFormacionId:1,FacultadId:" + strconv.Itoa(facultad))
	if err != nil {
		return nil, err
	}
	var ids []int
	for _, r := range l {
		if id, ok := entero(r["Id"]); ok {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids, nil
}

func (c *clientesHTTPListadoSnp) ContarFichas(periodo, programa int) (int, error) {
	l, err := c.lista(c.inscripcion + "inscripcion_pregrado?limit=0&fields=Id&query=" + consultaFichasListado(periodo, programa))
	return len(l), err
}

func (c *clientesHTTPListadoSnp) ContarInscripciones(periodo int, programas []int) (int, error) {
	q := "Activo:true,PeriodoId:" + strconv.Itoa(periodo) + ",TipoInscripcionId.NivelId:1"
	if programas != nil {
		ids := make([]string, len(programas))
		for i, p := range programas {
			ids[i] = strconv.Itoa(p)
		}
		q += ",ProgramaAcademicoId__in:" + strings.Join(ids, "|")
	}
	l, err := c.lista(c.inscripcion + "inscripcion?limit=0&fields=Id&query=" + q)
	return len(l), err
}

func (c *clientesHTTPListadoSnp) PaginaFichas(periodo, programa, offset, limite int) ([]fichaListado, error) {
	l, err := c.lista(c.inscripcion + "inscripcion_pregrado?sortby=Id&order=asc&limit=" + strconv.Itoa(limite) +
		"&offset=" + strconv.Itoa(offset) + "&query=" + consultaFichasListado(periodo, programa))
	if err != nil {
		return nil, err
	}
	return fichasDeRegistros(l), nil
}

// fichasDeRegistros convierte los registros de inscripcion_pregrado en fichas; descarta los que no traen sus ids.
func fichasDeRegistros(l []map[string]interface{}) []fichaListado {
	var res []fichaListado
	for _, r := range l {
		ins, _ := r["InscripcionId"].(map[string]interface{})
		est, _ := ins["EstadoInscripcionId"].(map[string]interface{})
		tipo, _ := ins["TipoInscripcionId"].(map[string]interface{})
		f := fichaListado{
			Snp:             strings.TrimSpace(valorTexto(r["CodigoIcfes"])),
			DocumentoExamen: strings.TrimSpace(valorTexto(r["NumeroIdentificacionIcfes"])),
			Recibo:          strings.TrimSpace(valorTexto(ins["ReciboInscripcion"])),
			Estado:          valorTexto(est["Nombre"]),
			EstadoCodigo:    valorTexto(est["CodigoAbreviacion"]),
			Tipo:            valorTexto(tipo["Nombre"]),
			NotaFinal:       ins["NotaFinal"],
		}
		var ok1, ok2, ok3 bool
		f.FichaId, ok1 = entero(r["Id"])
		f.InscripcionId, ok2 = entero(ins["Id"])
		f.PersonaId, ok3 = entero(ins["PersonaId"])
		f.ProgramaId, _ = entero(ins["ProgramaAcademicoId"])
		f.Credencial, _ = entero(ins["Credencial"])
		if ok1 && ok2 && ok3 {
			res = append(res, f)
		}
	}
	return res
}

// palabrasDeBusqueda limpia el texto buscado: quita los caracteres que el CRUD interpreta (coma, dos puntos, barra,
// comillas, porcentaje) y lo separa en palabras.
func palabrasDeBusqueda(texto string) []string {
	limpio := strings.Map(func(r rune) rune {
		switch r {
		case ',', ':', '|', '%', '"', '\'', '&', '#', '+', '=', '?', '\\':
			return ' '
		}
		return r
	}, texto)
	return strings.Fields(limpio)
}

func nombreContieneTodas(nombre string, palabras []string) bool {
	n := strings.ToLower(nombre)
	for _, w := range palabras {
		if !strings.Contains(n, strings.ToLower(w)) {
			return false
		}
	}
	return true
}

func soloDigitos(t string) bool {
	if t == "" {
		return false
	}
	for _, r := range t {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// BuscarFichas: el SNP y el documento del examen se buscan directo en la ficha; el nombre y el documento actual de la
// persona se buscan en terceros, se dejan las personas con inscripción de pregrado en el periodo y de cada una se
// traen sus fichas (el CRUD de fichas no admite varias personas en un solo filtro).
func (c *clientesHTTPListadoSnp) BuscarFichas(periodo, programa int, texto string, tope int) ([]fichaListado, bool, error) {
	palabras := palabrasDeBusqueda(texto)
	if len(palabras) == 0 {
		return nil, false, nil
	}
	texto = strings.Join(palabras, " ")
	// El CRUD solo aplica la última condición si se repite el campo: se filtra por la palabra más larga y el resto
	// de las palabras se comprueba aquí sobre el nombre completo.
	principal := palabras[0]
	for _, w := range palabras {
		if len(w) > len(principal) {
			principal = w
		}
	}
	enc := url.QueryEscape(principal)
	base := consultaFichasListado(periodo, programa)
	truncado := false
	porFicha := map[int]fichaListado{}
	var mu sync.Mutex
	var errores []error
	agregar := func(fs []fichaListado, hayMas bool, err error) {
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			errores = append(errores, err)
			return
		}
		truncado = truncado || hayMas
		for _, f := range fs {
			porFicha[f.FichaId] = f
		}
	}
	directa := func(filtro string) ([]fichaListado, bool, error) {
		l, err := c.lista(c.inscripcion + "inscripcion_pregrado?sortby=Id&order=asc&limit=" + strconv.Itoa(tope) + "&query=" + base + "," + filtro)
		if err != nil {
			return nil, false, err
		}
		return fichasDeRegistros(l), len(l) >= tope, nil
	}

	var wg sync.WaitGroup
	lanzar := func(f func()) {
		wg.Add(1)
		go func() { defer wg.Done(); f() }()
	}
	if len(palabras) == 1 { // un SNP y un documento no llevan espacios
		lanzar(func() { agregar(directa("CodigoIcfes__icontains:" + enc)) })
	}
	if soloDigitos(texto) {
		lanzar(func() { agregar(directa("NumeroIdentificacionIcfes__icontains:" + enc)) })
	}
	lanzar(func() { // por la persona (nombre o documento actual)
		personas, err := c.personasCoincidentes(periodo, programa, palabras, enc, soloDigitos(texto))
		if err != nil {
			agregar(nil, false, err)
			return
		}
		fs, hayMas, err := c.fichasDePersonas(personas, base)
		agregar(fs, hayMas, err)
	})
	wg.Wait()
	if len(errores) > 0 {
		return nil, false, errores[0]
	}
	res := make([]fichaListado, 0, len(porFicha))
	for _, f := range porFicha {
		res = append(res, f)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].FichaId < res[j].FichaId })
	if len(res) > tope {
		res, truncado = res[:tope], true
	}
	return res, truncado, nil
}

// topeFichasDePersonas es cuántas personas coincidentes se resuelven a sus fichas.
const topeFichasDePersonas = 50

// personasCoincidentes devuelve las personas con inscripción activa de pregrado en el periodo (y programa) cuyo nombre
// contiene todas las palabras o cuyo documento actual contiene el texto (si es numérico). Se parte de las inscritas del
// periodo, que son pocas, y se consulta terceros por trozos: filtrar primero en terceros toparía con el límite de
// coincidencias de toda la universidad y dejaría fuera a personas del periodo.
func (c *clientesHTTPListadoSnp) personasCoincidentes(periodo, programa int, palabras []string, enc string, numerico bool) ([]int, error) {
	qIns := "Activo:true,PeriodoId:" + strconv.Itoa(periodo) + ",TipoInscripcionId.NivelId:1"
	if programa > 0 {
		qIns += ",ProgramaAcademicoId:" + strconv.Itoa(programa)
	}
	l, err := c.lista(c.inscripcion + "inscripcion?limit=0&fields=PersonaId&query=" + qIns)
	if err != nil {
		return nil, err
	}
	vistos := map[int]bool{}
	var inscritas []int
	for _, r := range l {
		if id, ok := entero(r["PersonaId"]); ok && !vistos[id] {
			vistos[id] = true
			inscritas = append(inscritas, id)
		}
	}
	sort.Ints(inscritas)
	partes := trozos(len(inscritas), 100)
	encontradas := make([][]int, len(partes))
	errores := make([]error, len(partes))
	ejecutarEnParalelo(len(partes), c.cfg.Trabajadores, func(i int) {
		trozo := inscritas[partes[i][0]:partes[i][1]]
		textos := make([]string, len(trozo))
		for k, id := range trozo {
			textos[k] = strconv.Itoa(id)
		}
		lista := strings.Join(textos, "|")
		porNombre, err := c.lista(c.terceros + "tercero?limit=0&fields=Id,NombreCompleto&query=Activo:true,Id__in:" + lista + ",NombreCompleto__icontains:" + enc)
		if err != nil {
			errores[i] = err
			return
		}
		for _, r := range porNombre {
			if id, ok := entero(r["Id"]); ok && nombreContieneTodas(valorTexto(r["NombreCompleto"]), palabras) {
				encontradas[i] = append(encontradas[i], id)
			}
		}
		if numerico {
			porDocumento, err := c.lista(c.terceros + "datos_identificacion?limit=0&fields=Numero,TerceroId&query=Activo:true,TerceroId.Id__in:" + lista + ",Numero__icontains:" + enc)
			if err != nil {
				errores[i] = err
				return
			}
			for _, r := range porDocumento {
				ter, _ := r["TerceroId"].(map[string]interface{})
				if id, ok := entero(ter["Id"]); ok {
					encontradas[i] = append(encontradas[i], id)
				}
			}
		}
	})
	unicas := map[int]bool{}
	var res []int
	for i := range partes {
		if errores[i] != nil {
			return nil, errores[i]
		}
		for _, id := range encontradas[i] {
			if !unicas[id] {
				unicas[id] = true
				res = append(res, id)
			}
		}
	}
	sort.Ints(res)
	return res, nil
}

// fichasDePersonas trae las fichas de cada persona (hasta topeFichasDePersonas personas, en paralelo): el CRUD de
// fichas no admite varias personas en un solo filtro.
func (c *clientesHTTPListadoSnp) fichasDePersonas(conInscripcion []int, base string) ([]fichaListado, bool, error) {
	if len(conInscripcion) == 0 {
		return nil, false, nil
	}
	truncado := false
	if len(conInscripcion) > topeFichasDePersonas {
		conInscripcion, truncado = conInscripcion[:topeFichasDePersonas], true
	}
	resultados := make([][]fichaListado, len(conInscripcion))
	errores := make([]error, len(conInscripcion))
	ejecutarEnParalelo(len(conInscripcion), c.cfg.Trabajadores, func(i int) {
		l, err := c.lista(c.inscripcion + "inscripcion_pregrado?sortby=Id&order=asc&limit=0&query=" + base + ",InscripcionId.PersonaId:" + strconv.Itoa(conInscripcion[i]))
		if err != nil {
			errores[i] = err
			return
		}
		resultados[i] = fichasDeRegistros(l)
	})
	var res []fichaListado
	for i := range conInscripcion {
		if errores[i] != nil {
			return nil, false, errores[i]
		}
		res = append(res, resultados[i]...)
	}
	return res, truncado, nil
}

// valorTexto convierte a texto un valor del CRUD; nil y "<nil>" quedan vacíos.
func valorTexto(v interface{}) string {
	if v == nil {
		return ""
	}
	if n, ok := v.(float64); ok {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	s := fmt.Sprint(v)
	if s == "<nil>" {
		return ""
	}
	return s
}

func (c *clientesHTTPListadoSnp) idInfoTelefono() (int, bool) {
	c.infoTelefonoMu.Lock()
	defer c.infoTelefonoMu.Unlock()
	v, err := conCache(time.Hour, "info_complementaria_telefono", func() (interface{}, error) {
		l, err := c.lista(c.terceros + "info_complementaria?limit=1&fields=Id&query=Activo:true,CodigoAbreviacion:TELEFONO")
		if err != nil || len(l) == 0 {
			return nil, fmt.Errorf("sin tipo de teléfono")
		}
		id, ok := entero(l[0]["Id"])
		if !ok {
			return nil, fmt.Errorf("sin tipo de teléfono")
		}
		return id, nil
	})
	if err != nil {
		return 0, false
	}
	return v.(int), true
}

func (c *clientesHTTPListadoSnp) Personas(ids []int) (map[int]personaListado, error) {
	res := map[int]personaListado{}
	if len(ids) == 0 {
		return res, nil
	}
	textos := make([]string, len(ids))
	for i, id := range ids {
		textos[i] = strconv.Itoa(id)
	}
	lista := strings.Join(textos, "|")
	var terceros, documentos, telefonos []map[string]interface{}
	var errT, errD error
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		terceros, errT = c.lista(c.terceros + "tercero?limit=0&query=Activo:true,Id__in:" + lista)
	}()
	go func() {
		defer wg.Done()
		documentos, errD = c.lista(c.terceros + "datos_identificacion?limit=0&query=Activo:true,TerceroId.Id__in:" + lista)
	}()
	go func() { // el teléfono es accesorio: si falla, las filas salen sin él
		defer wg.Done()
		if info, ok := c.idInfoTelefono(); ok {
			telefonos, _ = c.lista(c.terceros + "info_complementaria_tercero?limit=0&sortby=Id&order=desc&query=Activo:true,InfoComplementariaId.Id:" +
				strconv.Itoa(info) + ",TerceroId.Id__in:" + lista)
		}
	}()
	wg.Wait()
	if errT != nil {
		return nil, errT
	}
	if errD != nil {
		return nil, errD
	}
	for _, t := range terceros {
		if id, ok := entero(t["Id"]); ok {
			res[id] = personaListado{Nombre: strings.TrimSpace(valorTexto(t["NombreCompleto"])), Correo: valorTexto(t["UsuarioWSO2"])}
		}
	}
	for _, d := range documentos {
		ter, _ := d["TerceroId"].(map[string]interface{})
		if id, ok := entero(ter["Id"]); ok {
			p := res[id]
			if n := strings.TrimSpace(valorTexto(d["Numero"])); n != "" {
				p.Documentos = append(p.Documentos, n)
			}
			res[id] = p
		}
	}
	hecho := map[int]bool{}
	for _, f := range telefonos { // vienen de la más reciente a la más antigua
		ter, _ := f["TerceroId"].(map[string]interface{})
		id, ok := entero(ter["Id"])
		if !ok || hecho[id] {
			continue
		}
		hecho[id] = true
		var dato map[string]interface{}
		if s, ok := f["Dato"].(string); ok && json.Unmarshal([]byte(s), &dato) == nil {
			if t := valorTexto(dato["principal"]); t != "" {
				p := res[id]
				p.Telefono = t
				res[id] = p
			}
		}
	}
	return res, nil
}
