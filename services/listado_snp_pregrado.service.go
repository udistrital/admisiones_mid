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
	// Personas resuelve nombre, correo, teléfono y documentos de varias personas en una consulta por tipo de dato.
	Personas(ids []int) (map[int]personaListado, error)
}

// consultaEstadosRecibo recibe una lista de números de recibo y devuelve el estado de cada uno (una de las
// constantes Recibo*). Toda clave pedida debe estar en el resultado. Es el único punto que habla con el JBPM.
type consultaEstadosRecibo func(recibos []string) map[string]string

// ---------------------------------------------------------------------------------------------------------------
// Punto de entrada

// ConsultarListadoSnpPregrado es el servicio detrás de GET /v1/admision/listado-snp-pregrado.
func ConsultarListadoSnpPregrado(periodo, programa, facultad, limite, desplazamiento int) requestresponse.APIResponse {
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
	res, err := construirListadoSnp(periodo, programa, facultad, limite, desplazamiento, cli, pago, cfg.TrabajadoresPago)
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

func construirListadoSnp(periodo, programa, facultad, limite, desplazamiento int, cli clientesListadoSnp, pago consultaEstadosRecibo, trabajadores int) (ListadoSnpPregrado, error) {
	res := ListadoSnpPregrado{PeriodoId: periodo, ProgramaId: programa, FacultadId: facultad,
		Limite: limite, Desplazamiento: desplazamiento, Filas: []FilaListadoSnp{}}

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
	var fichas []fichaListado
	inicio, restante := desplazamiento, limite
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
		filas = append(filas, FilaListadoSnp{
			Orden: desplazamiento + i + 1, FichaId: f.FichaId, InscripcionId: f.InscripcionId, PersonaId: f.PersonaId,
			ProgramaId: f.ProgramaId, Credencial: f.Credencial, Snp: f.Snp, DocumentoExamen: f.DocumentoExamen,
			Documento: strings.Join(p.Documentos, " / "), Nombre: p.Nombre, Correo: p.Correo, Telefono: p.Telefono,
			TipoInscripcion: f.Tipo, Estado: f.Estado, EstadoCodigo: f.EstadoCodigo, NotaFinal: f.NotaFinal,
			Recibo: f.Recibo, EstadoRecibo: estado,
		})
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
	return clasificarReciboJbpm(cuerpo)
}

// clasificarReciboJbpm interpreta la respuesta de consulta_recibo. Una colección vacía significa que el JBPM no
// conoce el recibo ("Recibo no encontrado"); una forma que no se reconoce o una fecha ilegible deja el recibo sin verificar.
func clasificarReciboJbpm(cuerpo interface{}) string {
	raiz, ok := cuerpo.(map[string]interface{})
	if !ok {
		return ReciboSinVerificar
	}
	coleccion, ok := raiz["reciboCollection"].(map[string]interface{})
	if !ok {
		return ReciboSinVerificar
	}
	var recibo map[string]interface{}
	switch v := coleccion["recibo"].(type) {
	case []interface{}:
		if len(v) > 0 {
			recibo, _ = v[0].(map[string]interface{})
		}
	case map[string]interface{}:
		recibo = v
	case nil:
		return ReciboNoEncontrado
	}
	if recibo == nil {
		return ReciboNoEncontrado
	}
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
	return res, nil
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
