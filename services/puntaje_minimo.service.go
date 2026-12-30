package services

// Filtro de puntaje mínimo del examen de Estado para pregrado — issue #398.
//
// El mínimo es PuntajeMinimoExamenEstado del criterio del programa y periodo marcado como examen de Estado, y se compara
// con el puntaje global de la evaluación vigente del ICFES. Solo entran las inscripciones activas de aspirantes nuevos
// de pregrado en estado Inscrito; quien no alcanza el mínimo pasa a No admitido. Sin "aplicar" no se escribe nada.

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/astaxie/beego/logs"
	"github.com/udistrital/utils_oas/requestresponse"
)

const (
	estadoInscrito         = 5
	estadoNoAdmitido       = 4
	tipoNuevoPregrado      = "NUEPRE"
	puntajeGlobalMaximo    = 500
	motivoSinCriterio      = "sin_criterio"
	motivoVariosCriterios  = "varios_criterios"
	motivoSinMinimo        = "sin_minimo"
	motivoMinimoFueraRango = "minimo_fuera_de_rango"
	motivoMinimoCambio     = "minimo_cambio"
	motivoSinInscritos     = "sin_inscritos"
	pendienteSinIcfes      = "sin_icfes"
	pendienteSinGlobal     = "sin_global"
	pendienteIlegible      = "global_ilegible"
	omitidoNoRevisado      = "no_estaba_en_la_vista_previa"
	omitidoCambio          = "cambio_desde_la_vista_previa"
	errorGuardar           = "no_se_pudo_guardar"
	errorComprobar         = "no_se_pudo_comprobar"
	errorCupo              = "cambio_el_tipo_de_cupo"
)

// AspirantePuntaje es una inscripción dentro del resultado del filtro.
type AspirantePuntaje struct {
	InscripcionId int         `json:"InscripcionId"`
	PersonaId     int         `json:"PersonaId"`
	Nombre        string      `json:"Nombre"`
	Documento     string      `json:"Documento"`
	Global        interface{} `json:"Global"`
	Detalle       string      `json:"Detalle,omitempty"`
}

// ResultadoPuntajeMinimo es la respuesta del filtro, tanto de la vista previa como de la aplicación.
type ResultadoPuntajeMinimo struct {
	Aplicado    bool               `json:"Aplicado"`
	Motivos     []string           `json:"Motivos,omitempty"` // por qué no se cambia a nadie
	Criterios   []string           `json:"Criterios,omitempty"`
	Minimo      int                `json:"Minimo"`
	Revisados   int                `json:"Revisados"`
	Conservan   int                `json:"Conservan"`
	NoAdmitidos []AspirantePuntaje `json:"NoAdmitidos"` // en la vista previa, los que pasarían; al aplicar, los que pasaron
	Pendientes  []AspirantePuntaje `json:"Pendientes"`
	Errores     []AspirantePuntaje `json:"Errores"`
	Omitidos    []AspirantePuntaje `json:"Omitidos"`
}

type solicitudPuntajeMinimo struct {
	Proyecto      interface{} `json:"proyecto"`
	Periodo       interface{} `json:"periodo"`
	Aplicar       bool        `json:"aplicar"`
	Minimo        int         `json:"minimo"`        // el que se mostró en la vista previa
	Inscripciones []int       `json:"inscripciones"` // las que se mostraron como No admitido
}

type clientesPuntajeMinimo interface {
	escrituraInscripciones
	consultaPersonas
	RequisitosPrograma(periodo, programa int) ([]map[string]interface{}, error)
	Inscritos(periodo, programa int) ([]map[string]interface{}, error)
	DetallesIcfes(periodo, programa int) ([]map[string]interface{}, error)
}

// PutAspirantePuntajeMinimo es el servicio detrás de PUT /v1/admision/puntaje-minimo.
func PutAspirantePuntajeMinimo(data []byte) requestresponse.APIResponse {
	var s solicitudPuntajeMinimo
	if err := json.Unmarshal(data, &s); err != nil {
		return requestresponse.APIResponseDTO(false, 400, nil, "no se pudo leer la solicitud")
	}
	periodo, errPeriodo := strconv.Atoi(fmt.Sprint(s.Periodo))
	programa, errPrograma := strconv.Atoi(fmt.Sprint(s.Proyecto))
	if errPeriodo != nil || errPrograma != nil || periodo <= 0 || programa <= 0 {
		return requestresponse.APIResponseDTO(false, 400, nil, "periodo y proyecto son obligatorios")
	}
	res, err := filtrarPorPuntajeMinimo(periodo, programa, s, nuevosClientesPuntajeMinimo(configPuntajeMinimo()))
	if err != nil {
		return respuesta502(err, "No se pudo aplicar el puntaje mínimo: "+err.Error()+".")
	}
	return requestresponse.APIResponseDTO(true, 200, res)
}

// minimoDelPrograma busca el mínimo entre las asignaciones activas de criterios activos marcados como examen de Estado.
// El motivo, si no es vacío, dice por qué no se puede filtrar.
func minimoDelPrograma(requisitos []map[string]interface{}) (minimo int, criterios []string, motivo string) {
	var valor interface{}
	for _, r := range requisitos {
		criterio, _ := r["RequisitoId"].(map[string]interface{})
		if r["Activo"] != true || criterio["Activo"] == false || criterio["ExamenEstado"] != true {
			continue
		}
		criterios = append(criterios, valorTexto(criterio["Nombre"]))
		valor = r["PuntajeMinimoExamenEstado"]
	}
	switch {
	case len(criterios) == 0:
		return 0, criterios, motivoSinCriterio
	case len(criterios) > 1:
		return 0, criterios, motivoVariosCriterios
	}
	minimo, _ = entero(valor)
	if minimo == 0 {
		return 0, criterios, motivoSinMinimo
	}
	if minimo < 0 || minimo > puntajeGlobalMaximo {
		return minimo, criterios, motivoMinimoFueraRango
	}
	return minimo, criterios, ""
}

// leerGlobal devuelve el puntaje global de la evaluación vigente del ICFES (número o texto). Si no sirve, el motivo de
// quedar pendiente y el valor tal como está guardado.
func leerGlobal(detalles []map[string]interface{}) (float64, interface{}, string) {
	vigentes := detallesVigentes(detalles)
	if len(vigentes) == 0 {
		return 0, nil, pendienteSinIcfes
	}
	sort.Slice(vigentes, func(a, b int) bool { return vigentes[a]["Id"].(float64) > vigentes[b]["Id"].(float64) })
	var calificacion map[string]interface{}
	texto, _ := vigentes[0]["DetalleCalificacion"].(string)
	if err := json.Unmarshal([]byte(texto), &calificacion); err != nil {
		return 0, nil, pendienteIlegible
	}
	crudo := puntajeGlobal(calificacion)
	if crudo == nil || strings.TrimSpace(fmt.Sprint(crudo)) == "" {
		return 0, nil, pendienteSinGlobal
	}
	valor, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(crudo)), 64)
	if err != nil || math.IsNaN(valor) || valor < 0 || valor > puntajeGlobalMaximo {
		return 0, crudo, pendienteIlegible
	}
	return valor, crudo, ""
}

func estadoDe(inscripcion map[string]interface{}) int {
	estado, _ := inscripcion["EstadoInscripcionId"].(map[string]interface{})
	id, _ := entero(estado["Id"])
	return id
}

func esNuevoPregradoInscrito(inscripcion map[string]interface{}) bool {
	tipo, _ := inscripcion["TipoInscripcionId"].(map[string]interface{})
	return inscripcion["Activo"] == true && estadoDe(inscripcion) == estadoInscrito && tipo["CodigoAbreviacion"] == tipoNuevoPregrado
}

func filtrarPorPuntajeMinimo(periodo, programa int, s solicitudPuntajeMinimo, cli clientesPuntajeMinimo) (ResultadoPuntajeMinimo, error) {
	res := ResultadoPuntajeMinimo{NoAdmitidos: []AspirantePuntaje{}, Pendientes: []AspirantePuntaje{}, Errores: []AspirantePuntaje{}, Omitidos: []AspirantePuntaje{}}
	requisitos, err := cli.RequisitosPrograma(periodo, programa)
	if err != nil {
		return res, err
	}
	minimo, criterios, motivo := minimoDelPrograma(requisitos)
	res.Minimo, res.Criterios = minimo, criterios
	if motivo != "" {
		res.Motivos = append(res.Motivos, motivo)
	} else if s.Aplicar && s.Minimo != res.Minimo {
		res.Motivos = append(res.Motivos, motivoMinimoCambio)
	}
	// las inscripciones se consultan aunque el mínimo no sirva: se informan todos los motivos a la vez
	inscritos, err := cli.Inscritos(periodo, programa)
	if err != nil {
		return res, err
	}
	hayInscritos := false
	for _, i := range inscritos {
		hayInscritos = hayInscritos || esNuevoPregradoInscrito(i)
	}
	if !hayInscritos {
		res.Motivos = append(res.Motivos, motivoSinInscritos)
	}
	if len(res.Motivos) > 0 {
		return res, nil
	}

	detalles, err := cli.DetallesIcfes(periodo, programa)
	if err != nil {
		return res, err
	}
	detallesDe := map[string][]map[string]interface{}{}
	for _, d := range detalles {
		clave := idDeRelacion(d["InscripcionId"])
		detallesDe[clave] = append(detallesDe[clave], d)
	}

	var bajoElMinimo []AspirantePuntaje
	for _, inscripcion := range inscritos {
		if !esNuevoPregradoInscrito(inscripcion) {
			continue
		}
		id, okId := entero(inscripcion["Id"])
		persona, _ := entero(inscripcion["PersonaId"])
		if !okId {
			continue
		}
		res.Revisados++
		a := AspirantePuntaje{InscripcionId: id, PersonaId: persona}
		global, crudo, pendiente := leerGlobal(detallesDe[strconv.Itoa(id)])
		a.Global = crudo
		switch {
		case pendiente != "":
			a.Detalle = pendiente
			res.Pendientes = append(res.Pendientes, a)
		case global < float64(res.Minimo):
			bajoElMinimo = append(bajoElMinimo, a)
		default:
			res.Conservan++
		}
	}

	if !s.Aplicar {
		res.NoAdmitidos = append(res.NoAdmitidos, bajoElMinimo...)
	} else {
		res.Aplicado = true
		aplicarNoAdmitidos(periodo, programa, &res, bajoElMinimo, s.Inscripciones, cli)
	}
	ponerNombres(&res, cli)
	return res, nil
}

// aplicarNoAdmitidos cambia solo a quienes se mostraron en la vista previa y siguen por debajo del mínimo en Inscrito.
func aplicarNoAdmitidos(periodo, programa int, res *ResultadoPuntajeMinimo, bajoElMinimo []AspirantePuntaje, revisadas []int, cli clientesPuntajeMinimo) {
	vistas := map[int]bool{}
	for _, id := range revisadas {
		vistas[id] = true
	}
	candidatas := map[int]bool{}
	var porCambiar []AspirantePuntaje
	var ids []int
	for _, a := range bajoElMinimo {
		candidatas[a.InscripcionId] = true
		if !vistas[a.InscripcionId] {
			a.Detalle = omitidoNoRevisado
			res.Omitidos = append(res.Omitidos, a)
			continue
		}
		porCambiar = append(porCambiar, a)
		ids = append(ids, a.InscripcionId)
	}
	resultados := cambiarInscripciones(periodo, programa, ids, cli, planNoAdmitido)
	for i, a := range porCambiar {
		switch resultados[i] {
		case cambioHecho:
			res.NoAdmitidos = append(res.NoAdmitidos, a)
			continue
		case cambioOmitido:
			a.Detalle = omitidoCambio
			res.Omitidos = append(res.Omitidos, a)
			continue
		case cambioDudoso:
			a.Detalle = errorComprobar
		case cambioAlteroDe:
			a.Detalle = errorCupo
		default:
			a.Detalle = errorGuardar
		}
		res.Errores = append(res.Errores, a)
	}
	for _, id := range revisadas {
		if !candidatas[id] {
			res.Omitidos = append(res.Omitidos, AspirantePuntaje{InscripcionId: id, Detalle: omitidoCambio})
		}
	}
}

// planNoAdmitido cambia solo el estado, y solo si sigue activa en Inscrito.
func planNoAdmitido(_ int, antes map[string]interface{}) (map[string]interface{}, func(map[string]interface{}) bool, bool) {
	if antes["Activo"] != true || estadoDe(antes) != estadoInscrito {
		return nil, nil, false
	}
	quedo := func(g map[string]interface{}) bool { return estadoDe(g) == estadoNoAdmitido }
	return map[string]interface{}{"EstadoInscripcionId": map[string]interface{}{"Id": estadoNoAdmitido}}, quedo, true
}

// ponerNombres completa nombre y documento de los listados; si terceros falla, salen sin ellos.
func ponerNombres(res *ResultadoPuntajeMinimo, cli clientesPuntajeMinimo) {
	grupos := [][]AspirantePuntaje{res.NoAdmitidos, res.Pendientes, res.Errores, res.Omitidos}
	var ids []int
	for _, g := range grupos {
		for _, a := range g {
			if a.PersonaId > 0 {
				ids = append(ids, a.PersonaId)
			}
		}
	}
	personas, err := personasPorBloques(cli, ids)
	if err != nil {
		logs.Error("puntaje mínimo: no se pudieron consultar los nombres", err)
		return
	}
	for _, g := range grupos {
		for i := range g {
			p := personas[g[i].PersonaId]
			g[i].Nombre, g[i].Documento = p.Nombre, strings.Join(p.Documentos, " / ")
		}
	}
}

// ---------------------------------------------------------------------------------------------------------------
// Implementación sobre los CRUD

type clientesHTTPPuntajeMinimo struct{ *clientesHTTPListadoSnp }

// configPuntajeMinimo da más tiempo por petición que el cargue SNP: aquí una consulta trae todo el programa.
func configPuntajeMinimo() configCargueSnp {
	cfg := leerConfiguracionCargueSnp()
	cfg.TimeoutPeticion = 60 * time.Second
	return cfg
}

func nuevosClientesPuntajeMinimo(cfg configCargueSnp) *clientesHTTPPuntajeMinimo {
	return &clientesHTTPPuntajeMinimo{nuevosClientesListadoSnp(cfg).(*clientesHTTPListadoSnp)}
}

func consultaInscritosPregrado(periodo, programa int) string {
	return fmt.Sprintf("inscripcion?query=Activo:true,PeriodoId:%d,ProgramaAcademicoId:%d,EstadoInscripcionId.Id:%d,TipoInscripcionId.CodigoAbreviacion:%s&sortby=Id&order=asc&limit=0",
		periodo, programa, estadoInscrito, tipoNuevoPregrado)
}

func (c *clientesHTTPPuntajeMinimo) RequisitosPrograma(periodo, programa int) ([]map[string]interface{}, error) {
	return c.lista(fmt.Sprintf("%srequisito_programa_academico?query=Activo:true,ProgramaAcademicoId:%d,PeriodoId:%d&limit=0", c.evaluacion, programa, periodo))
}

func (c *clientesHTTPPuntajeMinimo) Inscritos(periodo, programa int) ([]map[string]interface{}, error) {
	return c.lista(c.inscripcion + consultaInscritosPregrado(periodo, programa))
}

func consultaDetallesPrograma(periodo, programa int) string {
	return fmt.Sprintf("detalle_evaluacion?query=Activo:true,RequisitoProgramaAcademicoId.ProgramaAcademicoId:%d,RequisitoProgramaAcademicoId.PeriodoId:%d&limit=0", programa, periodo)
}

func (c *clientesHTTPPuntajeMinimo) Detalles(periodo, programa int) ([]map[string]interface{}, error) {
	return c.lista(c.evaluacion + consultaDetallesPrograma(periodo, programa))
}

func (c *clientesHTTPPuntajeMinimo) DetallesIcfes(periodo, programa int) ([]map[string]interface{}, error) {
	return c.lista(c.evaluacion + strings.Replace(consultaDetallesPrograma(periodo, programa), "Activo:true,",
		"Activo:true,RequisitoProgramaAcademicoId.RequisitoId.CodigoAbreviacion:ICFES,", 1))
}

func (c *clientesHTTPPuntajeMinimo) InscripcionesPrograma(periodo, programa int) ([]map[string]interface{}, error) {
	return c.lista(fmt.Sprintf("%sinscripcion?query=Activo:true,PeriodoId:%d,ProgramaAcademicoId:%d&limit=0", c.inscripcion, periodo, programa))
}

func (c *clientesHTTPPuntajeMinimo) Inscripcion(id int) (map[string]interface{}, error) {
	codigo, datos, err := c.hacer("GET", c.inscripcion+"inscripcion/"+strconv.Itoa(id), nil)
	if err != nil {
		return nil, err
	}
	var res map[string]interface{}
	if err := json.Unmarshal(datos, &res); err != nil || codigo != 200 || res["Id"] == nil {
		return nil, fmt.Errorf("no se pudo leer la inscripción (respuesta %d)", codigo)
	}
	return res, nil
}

func (c *clientesHTTPPuntajeMinimo) GuardarInscripcion(id int, cuerpo map[string]interface{}) error {
	codigo, _, err := c.hacer("PUT", c.inscripcion+"inscripcion/"+strconv.Itoa(id), cuerpo)
	if err != nil {
		return err
	}
	if codigo != 200 {
		return fmt.Errorf("el servicio de inscripción respondió %d", codigo)
	}
	return nil
}
