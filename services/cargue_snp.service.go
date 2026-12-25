package services

// Cargue masivo del archivo plano de PRISMA (resultados del examen de Estado) — issue #386.
//
// El archivo del SNP es único para toda la universidad: trae a todas las personas sin importar a qué programa
// se inscribieron. Este servicio recibe un bloque de filas crudas, resuelve a qué persona e inscripciones del
// periodo corresponde cada una y escribe la evaluación del criterio ICFES en cada inscripción de pregrado, con
// la ponderación del programa de esa inscripción.
//
// Reglas (ver la issue):
//   - Cruce: primero por número de documento (sin mirar el tipo). Si no aparece y el SNP coincide exactamente con una
//     ficha ICFES: (1) si el documento del archivo es el que la ficha guarda como documento del examen
//     (NumeroIdentificacionIcfes, ignorando el valor de relleno <= 1) se escribe, con una nota; (2) si no, se compara
//     el nombre del archivo con el NombreCompleto de la persona dueña (sin tildes, mayúsculas, sin importar el orden);
//     si coincide se escribe, con una nota; (3) si tampoco, "pendiente de separación". No se buscan documentos inactivos.
//   - Una fila puede caer en varias inscripciones de la misma persona (una por programa).
//   - OBSERVACIONES con cualquier valor: la fila se aparta. Prefijo de SNP fuera de la lista configurada: se reporta.
//   - Filas ya cargadas: no se recalculan (este servicio nunca desactiva ni modifica evaluaciones previas).
//   - Ninguna fila se descarta en silencio: solo se omiten el encabezado y las líneas vacías.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/astaxie/beego"
	"github.com/udistrital/utils_oas/request"
	"github.com/udistrital/utils_oas/requestresponse"
)

// Categorías del reporte. Cada resultado (una fila puede producir varios: uno por inscripción) cae en una.
const (
	CatGuardada               = "guardadas"
	CatYaCargada              = "ya_cargadas"
	CatNoEncontrada           = "no_encontradas"
	CatPendienteSeparacion    = "pendientes_separacion"
	CatPrefijoDesconocido     = "prefijo_desconocido"
	CatConObservaciones       = "con_observaciones"
	CatConflicto              = "conflicto"
	CatProgramaSinConfig      = "programa_sin_configuracion"
	CatDocumentoAmbiguo       = "documento_ambiguo"
	CatSinFichaIcfes          = "sin_ficha_icfes"
	CatPoblacionEspecial      = "poblacion_especial"
	CatFilaInvalida           = "fila_invalida"
	CatErrorEscritura         = "error_escritura"
	nombreColumnaSnp          = "CODREGSNP"
	nombreColumnaTipoDoc      = "TIPODOCIDE"
	nombreColumnaDocumento    = "NODOCIDENT"
	nombreColumnaGlobal       = "GLOBAL"
	nombreColumnaObservacion  = "OBSERVACIONES"
	maxDocumentosPorPendiente = 5
)

var categoriasCargueSnp = []string{
	CatGuardada, CatYaCargada, CatNoEncontrada, CatPendienteSeparacion, CatPrefijoDesconocido,
	CatConObservaciones, CatConflicto, CatProgramaSinConfig, CatDocumentoAmbiguo, CatSinFichaIcfes, CatPoblacionEspecial,
	CatFilaInvalida, CatErrorEscritura,
}

// Áreas del Saber 11 que trae el archivo, en el orden de la interpretación de PRISMA, con su posición por defecto
// (cuando el bloque no trae encabezado) y el máximo de su escala.
var areasSaber11 = []struct {
	Abreviacion string
	PosicionDef int
}{{"PLC", 11}, {"PMA", 12}, {"PSC", 13}, {"PCN", 14}, {"PIN", 15}}

const (
	posSnpDef             = 0
	posTipoDocDef         = 2
	posDocumentoDef       = 3
	posGlobalDef          = 10
	posObservacDef        = 32
	posNombreDef          = 1
	nombreColumnaNombre   = "NOMBRE"
	nombreColumnaPerpglob = "PERPGLOB"
	nombreColumnaIpem     = "IPEM"
	posPerpglobDef        = 8
	posIpemDef            = 26
	maxPuntajeArea        = 100.0
	maxPuntajeGlobal      = 500.0
)

var (
	reDocumento = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	reSnp       = regexp.MustCompile(`^([A-Za-z]+)([0-9]*)$`)
)

// ---------------------------------------------------------------------------------------------------------------
// Entrada y salida

// FilaCargueSnp es una línea cruda del archivo, ya separada en columnas por el front.
type FilaCargueSnp struct {
	Linea    int      `json:"Linea"`
	Columnas []string `json:"Columnas"`
}

// SolicitudCargueSnp es el cuerpo del endpoint.
type SolicitudCargueSnp struct {
	PeriodoId  int             `json:"PeriodoId"`
	Encabezado []string        `json:"Encabezado"` // opcional: si viene, las columnas se ubican por nombre
	Filas      []FilaCargueSnp `json:"Filas"`
}

// DetalleFilaCargueSnp describe una fila (o una inscripción de una fila) que no se guardó, o que se guardó con una nota.
type DetalleFilaCargueSnp struct {
	Linea                 int      `json:"Linea"`
	Snp                   string   `json:"Snp"`
	Documento             string   `json:"Documento"`
	Categoria             string   `json:"Categoria"`
	ProgramaId            int      `json:"ProgramaId,omitempty"`
	InscripcionId         int      `json:"InscripcionId,omitempty"`
	Motivo                string   `json:"Motivo,omitempty"`
	DocumentosInscripcion []string `json:"DocumentosInscripcion,omitempty"` // pendiente de separación: documento(s) de la persona dueña
	Nota                  string   `json:"Nota,omitempty"`
}

// ReporteCargueSnp es la respuesta del endpoint.
type ReporteCargueSnp struct {
	PeriodoId        int                    `json:"PeriodoId"`
	FilasRecibidas   int                    `json:"FilasRecibidas"`
	Omitidas         int                    `json:"Omitidas"`         // encabezado y líneas vacías
	RepetidasIguales int                    `json:"RepetidasIguales"` // filas repetidas con los mismos puntajes (cuentan como una)
	Conteos          map[string]int         `json:"Conteos"`          // por categoría; cuenta resultados (una fila puede tener varias inscripciones)
	Detalle          []DetalleFilaCargueSnp `json:"Detalle"`
	SinProcesar      []int                  `json:"SinProcesar"` // líneas que el presupuesto de tiempo dejó sin tocar: el front las reenvía
}

// ---------------------------------------------------------------------------------------------------------------
// Configuración

type configCargueSnp struct {
	Prefijos        map[string]bool
	Trabajadores    int
	Presupuesto     time.Duration
	MaxFilas        int
	TrozoConsulta   int
	CacheTTL        time.Duration
	TimeoutPeticion time.Duration
	CriterioId      int
	// Columna de observaciones: nombre con que se busca en el encabezado, posición cuando no hay encabezado y
	// valores que se consideran «sin observación» (el vacío siempre lo es). Se ajustan sin recompilar.
	ColumnaObservaciones  string
	PosicionObservaciones int
	SinObservacion        map[string]bool
}

func leerConfiguracionCargueSnp() configCargueSnp {
	prefijos := map[string]bool{}
	for _, p := range strings.Split(beego.AppConfig.DefaultString("CargueSnpPrefijos", "AC,VG"), ",") {
		if p = strings.ToUpper(strings.TrimSpace(p)); p != "" {
			prefijos[p] = true
		}
	}
	if len(prefijos) == 0 {
		prefijos["AC"], prefijos["VG"] = true, true
	}
	positivo := func(clave string, def int) int {
		if v := beego.AppConfig.DefaultInt(clave, def); v > 0 {
			return v
		}
		return def
	}
	sinObs := map[string]bool{}
	for _, v := range strings.Split(beego.AppConfig.DefaultString("CargueSnpValoresSinObservacion", ""), ",") {
		if v = strings.ToUpper(strings.TrimSpace(v)); v != "" {
			sinObs[v] = true
		}
	}
	colObs := strings.ToUpper(strings.TrimSpace(beego.AppConfig.DefaultString("CargueSnpColumnaObservaciones", nombreColumnaObservacion)))
	if colObs == "" {
		colObs = nombreColumnaObservacion
	}
	posObs := beego.AppConfig.DefaultInt("CargueSnpPosicionObservaciones", posObservacDef)
	if posObs < 0 {
		posObs = posObservacDef
	}
	return configCargueSnp{
		ColumnaObservaciones:  colObs,
		PosicionObservaciones: posObs,
		SinObservacion:        sinObs,
		Prefijos:              prefijos,
		Trabajadores:          positivo("CargueSnpTrabajadores", 4),
		Presupuesto:           time.Duration(positivo("CargueSnpPresupuestoSegundos", 20)) * time.Second,
		MaxFilas:              positivo("CargueSnpMaxFilas", 500),
		TrozoConsulta:         positivo("CargueSnpTrozoConsulta", 200),
		CacheTTL:              time.Duration(beego.AppConfig.DefaultInt("CargueSnpCacheSegundos", 60)) * time.Second,
		TimeoutPeticion:       time.Duration(positivo("CargueSnpTimeoutSegundos", 10)) * time.Second,
		CriterioId:            positivo("CargueSnpCriterioId", 1),
	}
}

// ---------------------------------------------------------------------------------------------------------------
// Acceso a los CRUD (interfaz para poder probar la lógica sin red)

type terceroDocumento struct {
	TerceroId int
	Numero    string
}

type inscripcionCargue struct {
	Id         int
	PersonaId  int
	ProgramaId int
}

type fichaCargue struct {
	InscripcionId int
	PersonaId     int
	ProgramaId    int
	Snp           string // en mayúsculas y sin espacios
	// Documento con que se presentó el examen (NumeroIdentificacionIcfes), sin ceros a la izquierda; vacío si la ficha
	// trae el valor de relleno (<= 1) o ninguno.
	DocumentoIcfes string
}

type configuracionCargue struct {
	RequisitoProgramaAcademico map[string]interface{} // objeto completo, tal como lo espera detalle_evaluacion
	Id                         int
	PorcentajeGeneral          interface{}
	PorcentajeEspecifico       map[string]interface{}
	Asistencia                 interface{}
}

type clientesCargueSnp interface {
	TercerosPorDocumento(numeros []string) ([]terceroDocumento, error)
	InscripcionesActivas(periodo int, personas []int) ([]inscripcionCargue, error)
	ProgramasPregrado() (map[int]bool, error)
	FichasDelPeriodo(periodo int) ([]fichaCargue, error)
	CatalogoAbreviaciones(criterioId int) (map[int]string, error)
	ConfiguracionCriterio(programa, periodo, criterioId int) (*configuracionCargue, error)
	InscripcionesConDetalleActivo(requisitoProgramaId int) (map[int]bool, error)
	DocumentosDePersona(personaId int) ([]string, error)
	NombresDePersonas(personas []int) (map[int]string, error)
	CrearDetalle(cuerpo map[string]interface{}) error
}

// ---------------------------------------------------------------------------------------------------------------
// Punto de entrada

// RegistrarCargueSnp es el servicio detrás de POST /v1/admision/cargue-snp.
func RegistrarCargueSnp(data []byte) requestresponse.APIResponse {
	cfg := leerConfiguracionCargueSnp()
	return procesarCargueSnp(data, cfg, nuevosClientesHTTPCargueSnp(cfg), time.Now())
}

// ---------------------------------------------------------------------------------------------------------------
// Estructuras internas

type puntajesFila struct {
	Global *float64
	Areas  map[string]float64
}

func (a puntajesFila) igual(b puntajesFila) bool {
	if (a.Global == nil) != (b.Global == nil) || (a.Global != nil && *a.Global != *b.Global) || len(a.Areas) != len(b.Areas) {
		return false
	}
	for k, v := range a.Areas {
		if w, ok := b.Areas[k]; !ok || w != v {
			return false
		}
	}
	return true
}

type filaCargue struct {
	Linea     int
	Snp       string // tal como viene (recortado)
	SnpClave  string // mayúsculas, para cruzar
	Documento string
	Nombre    string // columna NOMBRE del archivo, tal como viene
	Puntajes  puntajesFila
}

type objetivoCargue struct {
	Fila        filaCargue
	Inscripcion inscripcionCargue
	Nota        string
}

type trabajoCargue struct {
	Objetivo objetivoCargue
	Config   *configuracionCargue
	Cuerpo   map[string]interface{}
}

type acumulador struct {
	reporte ReporteCargueSnp
}

func (a *acumulador) agregar(d DetalleFilaCargueSnp) {
	a.reporte.Conteos[d.Categoria]++
	a.reporte.Detalle = append(a.reporte.Detalle, d)
}

func (a *acumulador) fila(f filaCargue, cat, motivo string) {
	a.agregar(DetalleFilaCargueSnp{Linea: f.Linea, Snp: f.Snp, Documento: f.Documento, Categoria: cat, Motivo: motivo})
}

func (a *acumulador) inscripcion(f filaCargue, ins inscripcionCargue, cat, motivo, nota string) {
	a.agregar(DetalleFilaCargueSnp{Linea: f.Linea, Snp: f.Snp, Documento: f.Documento, Categoria: cat,
		ProgramaId: ins.ProgramaId, InscripcionId: ins.Id, Motivo: motivo, Nota: nota})
}

// ejecutarEnParalelo corre f(0..n-1) con a lo sumo `trabajadores` goroutines. Cada llamada recibe su índice y debe
// escribir solo en su propia posición de los resultados, de modo que no hace falta sincronizar.
func ejecutarEnParalelo(n, trabajadores int, f func(i int)) {
	if n == 0 {
		return
	}
	if trabajadores < 1 {
		trabajadores = 1
	}
	if trabajadores > n {
		trabajadores = n
	}
	indices := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < trabajadores; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range indices {
				f(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		indices <- i
	}
	close(indices)
	wg.Wait()
}

func trozos(n, tam int) [][2]int {
	var res [][2]int
	for i := 0; i < n; i += tam {
		fin := i + tam
		if fin > n {
			fin = n
		}
		res = append(res, [2]int{i, fin})
	}
	return res
}

// ---------------------------------------------------------------------------------------------------------------
// Núcleo

type indicesColumnas struct {
	snp, tipoDoc, documento, global, observ int
	nombre                                  int // -1 si el archivo no trae la columna
	perpglob, ipem                          int // -1 si el archivo no trae la columna (sin ellas no se detecta la población especial)
	areas                                   map[string]int
	minimo                                  int // columnas que debe tener cada fila
}

func resolverIndices(encabezado []string, cfg configCargueSnp) (indicesColumnas, error) {
	idx := indicesColumnas{snp: posSnpDef, tipoDoc: posTipoDocDef, documento: posDocumentoDef, global: posGlobalDef,
		observ: cfg.PosicionObservaciones, nombre: posNombreDef, perpglob: posPerpglobDef, ipem: posIpemDef, areas: map[string]int{}}
	for _, a := range areasSaber11 {
		idx.areas[a.Abreviacion] = a.PosicionDef
	}
	if len(encabezado) > 0 {
		pos := map[string]int{}
		for i, nombre := range encabezado {
			pos[strings.ToUpper(strings.TrimSpace(nombre))] = i
		}
		busca := func(nombre string) (int, error) {
			i, ok := pos[nombre]
			if !ok {
				return 0, fmt.Errorf("el encabezado no trae la columna %s", nombre)
			}
			return i, nil
		}
		var err error
		if idx.snp, err = busca(nombreColumnaSnp); err != nil {
			return idx, err
		}
		if idx.documento, err = busca(nombreColumnaDocumento); err != nil {
			return idx, err
		}
		if idx.observ, err = busca(cfg.ColumnaObservaciones); err != nil {
			return idx, err
		}
		if idx.global, err = busca(nombreColumnaGlobal); err != nil {
			return idx, err
		}
		idx.tipoDoc = -1
		if i, ok := pos[nombreColumnaTipoDoc]; ok {
			idx.tipoDoc = i
		}
		idx.nombre = -1
		if i, ok := pos[nombreColumnaNombre]; ok {
			idx.nombre = i
		}
		idx.perpglob, idx.ipem = -1, -1
		if i, ok := pos[nombreColumnaPerpglob]; ok {
			idx.perpglob = i
		}
		if i, ok := pos[nombreColumnaIpem]; ok {
			idx.ipem = i
		}
		for _, a := range areasSaber11 {
			if idx.areas[a.Abreviacion], err = busca(a.Abreviacion); err != nil {
				return idx, err
			}
		}
	}
	idx.minimo = 0
	for _, i := range []int{idx.snp, idx.documento, idx.global, idx.observ} {
		if i+1 > idx.minimo {
			idx.minimo = i + 1
		}
	}
	for _, i := range idx.areas {
		if i+1 > idx.minimo {
			idx.minimo = i + 1
		}
	}
	return idx, nil
}

func columna(cols []string, i int) string {
	if i < 0 || i >= len(cols) {
		return ""
	}
	return strings.TrimSpace(cols[i])
}

func esFilaVacia(cols []string) bool {
	for _, c := range cols {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// leerPuntaje interpreta un puntaje opcional: vacío es válido (devuelve nil).
func leerPuntaje(texto string, max float64) (*float64, error) {
	if texto == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(texto, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > max {
		return nil, fmt.Errorf("valor %q fuera de rango o no numérico", texto)
	}
	return &v, nil
}

// clasificarFilasCargue es la lectura y clasificación previa del cargue, sin red: estructura, observaciones, prefijo,
// formato y valores. Deja en el acumulador lo que no puede seguir y devuelve las filas candidatas a cruzarse con las
// inscripciones.
func clasificarFilasCargue(filas []FilaCargueSnp, idx indicesColumnas, cfg configCargueSnp, acc *acumulador) []filaCargue {
	var candidatas []filaCargue
	for i, f := range filas {
		if esFilaVacia(f.Columnas) || strings.EqualFold(columna(f.Columnas, idx.snp), nombreColumnaSnp) {
			acc.reporte.Omitidas++
			continue
		}
		linea := f.Linea
		if linea == 0 {
			linea = i + 1
		}
		fila := filaCargue{Linea: linea, Snp: columna(f.Columnas, idx.snp), Documento: columna(f.Columnas, idx.documento),
			Nombre: columna(f.Columnas, idx.nombre)}
		fila.SnpClave = strings.ToUpper(fila.Snp)
		if len(f.Columnas) < idx.minimo {
			acc.fila(fila, CatFilaInvalida, fmt.Sprintf("tiene %d columnas y se esperaban al menos %d", len(f.Columnas), idx.minimo))
			continue
		}
		if obs := columna(f.Columnas, idx.observ); obs != "" && !cfg.SinObservacion[strings.ToUpper(obs)] {
			acc.fila(fila, CatConObservaciones, "OBSERVACIONES: "+obs)
			continue
		}
		m := reSnp.FindStringSubmatch(fila.Snp)
		if m == nil {
			acc.fila(fila, CatPrefijoDesconocido, "el código SNP no empieza por letras (formato no reconocido)")
			continue
		}
		prefijo := strings.ToUpper(m[1])
		if !cfg.Prefijos[prefijo] {
			acc.fila(fila, CatPrefijoDesconocido, "prefijo "+prefijo+" no está entre los aceptados")
			continue
		}
		if m[2] == "" {
			acc.fila(fila, CatFilaInvalida, "el código SNP no trae dígitos después del prefijo")
			continue
		}
		if !reDocumento.MatchString(fila.Documento) {
			acc.fila(fila, CatFilaInvalida, "número de documento vacío o con caracteres no válidos")
			continue
		}
		global, errG := leerPuntaje(columna(f.Columnas, idx.global), maxPuntajeGlobal)
		if errG != nil {
			acc.fila(fila, CatFilaInvalida, "GLOBAL: "+errG.Error())
			continue
		}
		fila.Puntajes = puntajesFila{Global: global, Areas: map[string]float64{}}
		valida := true
		for _, a := range areasSaber11 {
			v, errA := leerPuntaje(columna(f.Columnas, idx.areas[a.Abreviacion]), maxPuntajeArea)
			if errA != nil {
				acc.fila(fila, CatFilaInvalida, a.Abreviacion+": "+errA.Error())
				valida = false
				break
			}
			if v != nil {
				fila.Puntajes.Areas[a.Abreviacion] = *v
			}
		}
		if !valida {
			continue
		}
		// Población especial: no presentó inglés (sin PIN ni PERPGLOB) y trae IPEM. No se calcula nota: se reporta aparte
		// para que no se confunda con una fila mal formada ni se escriba una nota sin el puntaje de inglés.
		if idx.ipem >= 0 && columna(f.Columnas, idx.ipem) != "" &&
			columna(f.Columnas, idx.areas["PIN"]) == "" && columna(f.Columnas, idx.perpglob) == "" {
			acc.fila(fila, CatPoblacionEspecial, "puntaje de inglés vacío, población especial; no se calcula la nota")
			continue
		}
		candidatas = append(candidatas, fila)
	}
	return candidatas
}

func procesarCargueSnp(data []byte, cfg configCargueSnp, cli clientesCargueSnp, inicio time.Time) requestresponse.APIResponse {
	var sol SolicitudCargueSnp
	if err := json.Unmarshal(data, &sol); err != nil {
		return requestresponse.APIResponseDTO(false, 400, nil, "error: no se pudo decodificar el json.")
	}
	if sol.PeriodoId <= 0 {
		return requestresponse.APIResponseDTO(false, 400, nil, "error: falta el periodo.")
	}
	if len(sol.Filas) == 0 {
		return requestresponse.APIResponseDTO(false, 400, nil, "error: el bloque no trae filas.")
	}
	if len(sol.Filas) > cfg.MaxFilas {
		return requestresponse.APIResponseDTO(false, 400, nil,
			fmt.Sprintf("error: el bloque trae %d filas y el máximo es %d.", len(sol.Filas), cfg.MaxFilas))
	}
	idx, err := resolverIndices(sol.Encabezado, cfg)
	if err != nil {
		return requestresponse.APIResponseDTO(false, 400, nil, "error: "+err.Error())
	}
	limite := inicio.Add(cfg.Presupuesto)

	acc := &acumulador{reporte: ReporteCargueSnp{PeriodoId: sol.PeriodoId, FilasRecibidas: len(sol.Filas),
		Conteos: map[string]int{}, Detalle: []DetalleFilaCargueSnp{}, SinProcesar: []int{}}}
	for _, c := range categoriasCargueSnp {
		acc.reporte.Conteos[c] = 0
	}

	// 1. Lectura y clasificación previa (sin red): estructura, observaciones, prefijo, formato y valores.
	candidatas := clasificarFilasCargue(sol.Filas, idx, cfg, acc)

	// 2. Repetidas dentro del bloque. El front agrupa por documento antes de partir en bloques, así que todas las
	// copias de un documento llegan juntas.
	filas := separarRepetidas(candidatas, acc)

	if len(filas) == 0 {
		return finalizarReporte(acc)
	}

	// 3. Resolución documento -> tercero -> inscripciones de pregrado del periodo.
	pregrado, err := cli.ProgramasPregrado()
	if err != nil {
		return respuesta502(err, "error: no se pudo consultar los programas de pregrado.")
	}
	fichas, err := cli.FichasDelPeriodo(sol.PeriodoId)
	if err != nil {
		return respuesta502(err, "error: no se pudo consultar las fichas ICFES del periodo.")
	}
	snpPorInscripcion := map[int]string{}
	fichasPorSnp := map[string][]fichaCargue{}
	for _, f := range fichas {
		snpPorInscripcion[f.InscripcionId] = f.Snp
		fichasPorSnp[f.Snp] = append(fichasPorSnp[f.Snp], f)
	}

	documentos := map[string]bool{}
	for _, f := range filas {
		documentos[f.Documento] = true
	}
	listaDocs := make([]string, 0, len(documentos))
	for d := range documentos {
		listaDocs = append(listaDocs, d)
	}
	sort.Strings(listaDocs)
	tercerosPorDoc, err := consultarTercerosPorDocumento(cli, cfg, listaDocs)
	if err != nil {
		return respuesta502(err, "error: no se pudo consultar los terceros por documento.")
	}
	personasSet := map[int]bool{}
	for _, ids := range tercerosPorDoc {
		for _, id := range ids {
			personasSet[id] = true
		}
	}
	personas := make([]int, 0, len(personasSet))
	for p := range personasSet {
		personas = append(personas, p)
	}
	sort.Ints(personas)
	inscPorPersona, err := consultarInscripcionesPregrado(cli, cfg, sol.PeriodoId, personas, pregrado)
	if err != nil {
		return respuesta502(err, "error: no se pudo consultar las inscripciones del periodo.")
	}

	// Si las consultas ya agotaron el presupuesto de tiempo, no se sigue: todo lo que falta queda sin procesar y el
	// front reenvía el bloque. Nada se ha escrito todavía.
	if time.Now().After(limite) {
		for _, f := range filas {
			acc.reporte.SinProcesar = append(acc.reporte.SinProcesar, f.Linea)
		}
		sort.Ints(acc.reporte.SinProcesar)
		return finalizarReporte(acc)
	}

	// 4. Cada fila: por documento, o por SNP. Se arman los objetivos (fila, inscripción).
	var objetivos []objetivoCargue
	type pendiente struct {
		fila     filaCargue
		personas []int
		fichas   map[int][]fichaCargue // por persona dueña, sus fichas con el SNP de la fila
	}
	var pendientes []pendiente
	for _, f := range filas {
		var candidatos []int
		for _, tid := range tercerosPorDoc[f.Documento] {
			if len(inscPorPersona[tid]) > 0 {
				candidatos = append(candidatos, tid)
			}
		}
		switch {
		case len(candidatos) > 1:
			acc.fila(f, CatDocumentoAmbiguo, fmt.Sprintf("el documento corresponde a %d personas con inscripción de pregrado en el periodo", len(candidatos)))
		case len(candidatos) == 1:
			for _, ins := range inscPorPersona[candidatos[0]] {
				snpFicha, hayFicha := snpPorInscripcion[ins.Id]
				if !hayFicha {
					acc.inscripcion(f, ins, CatSinFichaIcfes, "la inscripción de pregrado no tiene ficha ICFES", "")
					continue
				}
				nota := ""
				if snpFicha != f.SnpClave {
					nota = "el SNP del archivo no es el de la ficha de esta inscripción"
					for _, otra := range fichasPorSnp[f.SnpClave] {
						if otra.PersonaId != ins.PersonaId {
							nota += " y corresponde a la inscripción de otra persona"
							break
						}
					}
					nota += "; se escribió por documento"
				}
				objetivos = append(objetivos, objetivoCargue{Fila: f, Inscripcion: ins, Nota: nota})
			}
		default:
			duenos := map[int][]fichaCargue{}
			for _, fc := range fichasPorSnp[f.SnpClave] {
				duenos[fc.PersonaId] = append(duenos[fc.PersonaId], fc)
			}
			if len(duenos) == 0 {
				acc.fila(f, CatNoEncontrada, "ni el documento ni el SNP corresponden a una inscripción de pregrado del periodo")
				continue
			}
			ids := make([]int, 0, len(duenos))
			for p := range duenos {
				ids = append(ids, p)
			}
			sort.Ints(ids)
			pendientes = append(pendientes, pendiente{fila: f, personas: ids, fichas: duenos})
		}
	}

	// 4a. El SNP coincide con una ficha y el documento no: (1) documento de la ficha igual al del archivo; (2) nombre.
	objetivosPorFicha := func(p pendiente, persona int, nota string) {
		for _, fc := range p.fichas[persona] {
			objetivos = append(objetivos, objetivoCargue{Fila: p.fila,
				Inscripcion: inscripcionCargue{Id: fc.InscripcionId, PersonaId: fc.PersonaId, ProgramaId: fc.ProgramaId}, Nota: nota})
		}
	}
	var porNombre, restantes []pendiente
	personasConNombre := map[int]bool{}
	for _, p := range pendientes {
		doc := normalizarDocumento(p.fila.Documento)
		var coinciden []int
		for _, persona := range p.personas {
			for _, fc := range p.fichas[persona] {
				if doc != "" && pregrado[fc.ProgramaId] && fc.DocumentoIcfes != "" && normalizarDocumento(fc.DocumentoIcfes) == doc {
					coinciden = append(coinciden, persona)
					break
				}
			}
		}
		switch {
		case len(coinciden) == 1:
			objetivosPorFicha(p, coinciden[0], "documento del examen distinto del actual; se identificó por SNP y documento de la ficha ICFES")
		case len(coinciden) == 0 && normalizarNombre(p.fila.Nombre) != "":
			porNombre = append(porNombre, p)
			for _, persona := range p.personas {
				personasConNombre[persona] = true
			}
		default:
			restantes = append(restantes, p)
		}
	}
	nombres := map[int]string{}
	if len(personasConNombre) > 0 {
		lista := make([]int, 0, len(personasConNombre))
		for persona := range personasConNombre {
			lista = append(lista, persona)
		}
		sort.Ints(lista)
		partes := trozos(len(lista), cfg.TrozoConsulta)
		resultados := make([]map[int]string, len(partes))
		errores := make([]error, len(partes))
		ejecutarEnParalelo(len(partes), cfg.Trabajadores, func(i int) {
			resultados[i], errores[i] = cli.NombresDePersonas(lista[partes[i][0]:partes[i][1]])
		})
		for i := range partes {
			if errores[i] != nil {
				return respuesta502(errores[i], "error: no se pudo consultar los nombres de las personas.")
			}
			for id, n := range resultados[i] {
				nombres[id] = n
			}
		}
	}
	for _, p := range porNombre {
		nombreArchivo := normalizarNombre(p.fila.Nombre)
		var coinciden []int
		for _, persona := range p.personas {
			if normalizarNombre(nombres[persona]) == nombreArchivo {
				coinciden = append(coinciden, persona)
			}
		}
		if len(coinciden) == 1 {
			objetivosPorFicha(p, coinciden[0], "documento del examen distinto del actual, se identificó por SNP y nombre")
		} else {
			restantes = append(restantes, p)
		}
	}
	pendientes = restantes

	// 4b. Pendientes de separación: documento(s) de la persona dueña de la inscripción hallada por SNP.
	docsPersona := map[int][]string{}
	var porConsultar []int
	for _, p := range pendientes {
		for _, id := range p.personas {
			if _, ya := docsPersona[id]; !ya {
				docsPersona[id] = nil
				porConsultar = append(porConsultar, id)
			}
		}
	}
	sort.Ints(porConsultar)
	resDocs := make([][]string, len(porConsultar))
	errDocs := make([]error, len(porConsultar))
	ejecutarEnParalelo(len(porConsultar), cfg.Trabajadores, func(i int) {
		resDocs[i], errDocs[i] = cli.DocumentosDePersona(porConsultar[i])
	})
	for i, id := range porConsultar {
		docsPersona[id] = resDocs[i]
	}
	for _, p := range pendientes {
		var docs []string
		for _, id := range p.personas {
			docs = append(docs, docsPersona[id]...)
		}
		docs = sinRepetidos(docs)
		motivo := "el SNP corresponde a una inscripción de pregrado cuya persona tiene otro documento"
		if normalizarNombre(p.fila.Nombre) != "" {
			motivo += " y otro nombre"
		}
		if len(docs) == 0 {
			motivo += " (no se pudo leer el documento de esa persona)"
		}
		if len(docs) > maxDocumentosPorPendiente {
			docs = docs[:maxDocumentosPorPendiente]
		}
		acc.agregar(DetalleFilaCargueSnp{Linea: p.fila.Linea, Snp: p.fila.Snp, Documento: p.fila.Documento,
			Categoria: CatPendienteSeparacion, Motivo: motivo, DocumentosInscripcion: docs})
	}

	// 5. Dos filas que caen en la misma inscripción (p. ej. la persona figura con dos documentos): nunca dos
	// escrituras sobre la misma inscripción.
	objetivos = unificarPorInscripcion(objetivos, acc)

	// 6. Configuración del criterio por programa y evaluaciones ya cargadas (una consulta por programa, en paralelo).
	programasSet := map[int]bool{}
	for _, o := range objetivos {
		programasSet[o.Inscripcion.ProgramaId] = true
	}
	programas := make([]int, 0, len(programasSet))
	for p := range programasSet {
		programas = append(programas, p)
	}
	sort.Ints(programas)
	configs := make([]*configuracionCargue, len(programas))
	cargadas := make([]map[int]bool, len(programas))
	errProg := make([]error, len(programas))
	var catalogo map[int]string
	if len(programas) > 0 {
		catalogo, err = cli.CatalogoAbreviaciones(cfg.CriterioId)
		if err != nil {
			return respuesta502(err, "error: no se pudo consultar el catálogo de áreas del criterio.")
		}
	}
	ejecutarEnParalelo(len(programas), cfg.Trabajadores, func(i int) {
		c, e := cli.ConfiguracionCriterio(programas[i], sol.PeriodoId, cfg.CriterioId)
		if e != nil {
			errProg[i] = e
			return
		}
		configs[i] = c
		if c != nil {
			cargadas[i], errProg[i] = cli.InscripcionesConDetalleActivo(c.Id)
		}
	})
	for i, e := range errProg {
		if e != nil {
			return respuesta502(e, fmt.Sprintf("error: no se pudo consultar la configuración del programa %d.", programas[i]))
		}
	}
	configPrograma := map[int]*configuracionCargue{}
	cargadasPrograma := map[int]map[int]bool{}
	for i, p := range programas {
		configPrograma[p] = configs[i]
		cargadasPrograma[p] = cargadas[i]
	}

	if time.Now().After(limite) {
		pendientes := map[int]bool{}
		for _, o := range objetivos {
			pendientes[o.Fila.Linea] = true
		}
		for l := range pendientes {
			acc.reporte.SinProcesar = append(acc.reporte.SinProcesar, l)
		}
		sort.Ints(acc.reporte.SinProcesar)
		return finalizarReporte(acc)
	}

	// 7. Decisión por inscripción: sin configuración, ya cargada, puntaje incompleto, o trabajo de escritura.
	var trabajos []trabajoCargue
	for _, o := range objetivos {
		cfgProg := configPrograma[o.Inscripcion.ProgramaId]
		if cfgProg == nil {
			acc.inscripcion(o.Fila, o.Inscripcion, CatProgramaSinConfig, "el programa no tiene el criterio ICFES activo configurado en el periodo", o.Nota)
			continue
		}
		subcriterios, areas, motivo := construirSubcriterios(cfgProg, catalogo, o.Fila)
		if motivo != "" {
			cat := CatProgramaSinConfig
			if areas == "incompleto" {
				cat = CatFilaInvalida
			}
			acc.inscripcion(o.Fila, o.Inscripcion, cat, motivo, o.Nota)
			continue
		}
		if cargadasPrograma[o.Inscripcion.ProgramaId][o.Inscripcion.Id] {
			acc.inscripcion(o.Fila, o.Inscripcion, CatYaCargada, "la inscripción ya tiene una evaluación activa del criterio; no se recalcula", o.Nota)
			continue
		}
		aspirante := map[string]interface{}{"Id": float64(o.Inscripcion.PersonaId), "Asistencia": nil, "subcriterios": subcriterios}
		if o.Fila.Puntajes.Global != nil {
			aspirante["global"] = *o.Fila.Puntajes.Global
		}
		ponderado, detalle := calcularPonderadoConSubcriterios(cfgProg.PorcentajeGeneral, cfgProg.PorcentajeEspecifico, aspirante, cfgProg.Asistencia)
		ahora := time.Now()
		trabajos = append(trabajos, trabajoCargue{Objetivo: o, Config: cfgProg, Cuerpo: map[string]interface{}{
			"InscripcionId":                o.Inscripcion.Id,
			"RequisitoProgramaAcademicoId": cfgProg.RequisitoProgramaAcademico,
			"Activo":                       true,
			"FechaCreacion":                ahora,
			"FechaModificacion":            ahora,
			"DetalleCalificacion":          strings.ReplaceAll(detalle, "<nil>", "null"),
			"NotaRequisito":                ponderado,
		}})
	}

	// 8. Escritura concurrente. El reparto es por inscripción (ya unificadas): nunca dos goroutines sobre la misma.
	// Cada trabajador escribe solo en su posición de `resultados`. Si el presupuesto de tiempo se agota, el resto
	// queda sin procesar y el front lo reenvía.
	type resultadoEscritura struct {
		hecho bool
		err   error
	}
	resultados := make([]resultadoEscritura, len(trabajos))
	ejecutarEnParalelo(len(trabajos), cfg.Trabajadores, func(i int) {
		if time.Now().After(limite) {
			return
		}
		resultados[i] = resultadoEscritura{hecho: true, err: cli.CrearDetalle(trabajos[i].Cuerpo)}
	})
	lineasSinProcesar := map[int]bool{}
	for i, t := range trabajos {
		switch {
		case !resultados[i].hecho:
			lineasSinProcesar[t.Objetivo.Fila.Linea] = true
		case resultados[i].err != nil:
			motivo := "no se pudo registrar la evaluación: " + resultados[i].err.Error()
			if esTiempoAgotado(resultados[i].err) {
				motivo = "tiempo agotado al registrar la evaluación; pudo haberse creado. Al volver a cargar el archivo saldrá como ya cargada si se creó, o se escribirá si no"
			}
			acc.inscripcion(t.Objetivo.Fila, t.Objetivo.Inscripcion, CatErrorEscritura, motivo, t.Objetivo.Nota)
		default:
			// las guardadas solo aparecen en el detalle si llevan una nota
			acc.reporte.Conteos[CatGuardada]++
			if t.Objetivo.Nota != "" {
				acc.reporte.Detalle = append(acc.reporte.Detalle, DetalleFilaCargueSnp{Linea: t.Objetivo.Fila.Linea, Snp: t.Objetivo.Fila.Snp,
					Documento: t.Objetivo.Fila.Documento, Categoria: CatGuardada, ProgramaId: t.Objetivo.Inscripcion.ProgramaId,
					InscripcionId: t.Objetivo.Inscripcion.Id, Nota: t.Objetivo.Nota})
			}
		}
	}
	for l := range lineasSinProcesar {
		acc.reporte.SinProcesar = append(acc.reporte.SinProcesar, l)
	}
	sort.Ints(acc.reporte.SinProcesar)

	return finalizarReporte(acc)
}

// respuesta502 es la respuesta cuando una consulta previa a escribir falla: no se escribió nada y el front puede
// reintentar el bloque. Si fue por tiempo agotado se dice.
func respuesta502(err error, mensaje string) requestresponse.APIResponse {
	if esTiempoAgotado(err) {
		mensaje += " Tiempo agotado: el servicio tardó demasiado; no se escribió nada, se puede reintentar el bloque."
	}
	return requestresponse.APIResponseDTO(false, 502, nil, mensaje)
}

func finalizarReporte(acc *acumulador) requestresponse.APIResponse {
	sort.SliceStable(acc.reporte.Detalle, func(i, j int) bool {
		a, b := acc.reporte.Detalle[i], acc.reporte.Detalle[j]
		if a.Linea != b.Linea {
			return a.Linea < b.Linea
		}
		return a.ProgramaId < b.ProgramaId
	})
	return requestresponse.APIResponseDTO(true, 200, acc.reporte)
}

// documentoDeExamen deja el documento que la ficha guarda del examen como texto sin ceros a la izquierda; el valor de
// relleno que escribía el flujo antiguo (1) o ninguno se devuelve vacío.
func documentoDeExamen(v interface{}) string {
	var n float64
	switch x := v.(type) {
	case float64:
		n = x
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return ""
		}
		n = f
	default:
		return ""
	}
	if n <= 1 {
		return ""
	}
	return strconv.FormatFloat(n, 'f', 0, 64)
}

// normalizarDocumento deja solo letras y dígitos en mayúsculas y sin ceros a la izquierda, para comparar el documento
// del archivo con el de la ficha.
func normalizarDocumento(d string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(d) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return strings.TrimLeft(b.String(), "0")
}

var sinTildes = strings.NewReplacer(
	"Á", "A", "À", "A", "Ä", "A", "Â", "A", "É", "E", "È", "E", "Ë", "E", "Ê", "E",
	"Í", "I", "Ì", "I", "Ï", "I", "Î", "I", "Ó", "O", "Ò", "O", "Ö", "O", "Ô", "O",
	"Ú", "U", "Ù", "U", "Ü", "U", "Û", "U", "Ñ", "N", "Ç", "C",
)

// normalizarNombre: mayúsculas, sin tildes ni apóstrofos, solo letras y dígitos, y las palabras ordenadas, de modo
// que el orden de nombres y apellidos no importe. Devuelve vacío si no queda ninguna palabra.
func normalizarNombre(n string) string {
	n = sinTildes.Replace(strings.ToUpper(n))
	n = strings.NewReplacer("'", "", "’", "", "`", "", "´", "").Replace(n)
	palabras := strings.FieldsFunc(n, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	sort.Strings(palabras)
	return strings.Join(palabras, " ")
}

func sinRepetidos(l []string) []string {
	vistos := map[string]bool{}
	var res []string
	for _, s := range l {
		if !vistos[s] {
			vistos[s] = true
			res = append(res, s)
		}
	}
	sort.Strings(res)
	return res
}

// separarRepetidas aplica la decisión 3: mismas filas con los mismos puntajes cuentan como una; si difieren, conflicto
// y no se escribe ninguna. También es conflicto un mismo SNP con documentos distintos.
func separarRepetidas(candidatas []filaCargue, acc *acumulador) []filaCargue {
	porDoc := map[string][]int{}
	for i, f := range candidatas {
		porDoc[f.Documento] = append(porDoc[f.Documento], i)
	}
	docsPorSnp := map[string]map[string]bool{}
	for _, f := range candidatas {
		if docsPorSnp[f.SnpClave] == nil {
			docsPorSnp[f.SnpClave] = map[string]bool{}
		}
		docsPorSnp[f.SnpClave][f.Documento] = true
	}
	excluida := make([]bool, len(candidatas))
	for i, f := range candidatas {
		if len(docsPorSnp[f.SnpClave]) > 1 {
			acc.fila(f, CatConflicto, "el mismo SNP aparece con documentos distintos en el archivo")
			excluida[i] = true
		}
	}
	var resultado []filaCargue
	for i, f := range candidatas {
		if excluida[i] {
			continue
		}
		grupo := porDoc[f.Documento]
		primera := -1
		for _, j := range grupo {
			if !excluida[j] {
				primera = j
				break
			}
		}
		if primera != i {
			continue // se resuelve cuando se procesa la primera copia del grupo
		}
		var lineas []int
		iguales := true
		for _, j := range grupo {
			if excluida[j] {
				continue
			}
			lineas = append(lineas, candidatas[j].Linea)
			if !f.Puntajes.igual(candidatas[j].Puntajes) {
				iguales = false
			}
		}
		if len(lineas) == 1 {
			resultado = append(resultado, f)
		} else if iguales {
			acc.reporte.RepetidasIguales += len(lineas) - 1
			resultado = append(resultado, f)
		} else {
			for _, j := range grupo {
				if !excluida[j] {
					acc.fila(candidatas[j], CatConflicto, fmt.Sprintf("documento repetido con puntajes distintos (líneas %s)", unirLineas(lineas)))
				}
			}
		}
	}
	return resultado
}

func unirLineas(l []int) string {
	partes := make([]string, len(l))
	for i, v := range l {
		partes[i] = strconv.Itoa(v)
	}
	return strings.Join(partes, ", ")
}

// unificarPorInscripcion garantiza una sola fila por inscripción: si dos filas apuntan a la misma, con los mismos
// puntajes cuentan como una; si difieren, conflicto y no se escribe ninguna.
func unificarPorInscripcion(objetivos []objetivoCargue, acc *acumulador) []objetivoCargue {
	porIns := map[int][]int{}
	for i, o := range objetivos {
		porIns[o.Inscripcion.Id] = append(porIns[o.Inscripcion.Id], i)
	}
	var resultado []objetivoCargue
	visto := map[int]bool{}
	for _, o := range objetivos {
		id := o.Inscripcion.Id
		if visto[id] {
			continue
		}
		visto[id] = true
		grupo := porIns[id]
		if len(grupo) == 1 {
			resultado = append(resultado, o)
			continue
		}
		iguales := true
		var lineas []int
		for _, j := range grupo {
			lineas = append(lineas, objetivos[j].Fila.Linea)
			if !o.Fila.Puntajes.igual(objetivos[j].Fila.Puntajes) {
				iguales = false
			}
		}
		if iguales {
			acc.reporte.RepetidasIguales += len(grupo) - 1
			resultado = append(resultado, o)
			continue
		}
		for _, j := range grupo {
			acc.inscripcion(objetivos[j].Fila, objetivos[j].Inscripcion, CatConflicto,
				fmt.Sprintf("varias filas del archivo (líneas %s) apuntan a la misma inscripción con puntajes distintos", unirLineas(lineas)), "")
		}
	}
	return resultado
}

// construirSubcriterios cruza las áreas configuradas para el programa (por Id) con los puntajes de la fila (por
// abreviación del catálogo). Devuelve el motivo si el programa o la fila no permiten calcular.
func construirSubcriterios(cfg *configuracionCargue, catalogo map[int]string, f filaCargue) ([]interface{}, string, string) {
	areas, _ := cfg.PorcentajeEspecifico["areas"].([]interface{})
	if len(areas) == 0 {
		return nil, "sin_areas", "la configuración del criterio no tiene áreas (subcriterios)"
	}
	var res []interface{}
	var faltan []string
	for _, a := range areas {
		am, ok := a.(map[string]interface{})
		if !ok {
			continue
		}
		idf, ok := am["Id"].(float64)
		if !ok {
			continue
		}
		peso, _ := strconv.ParseFloat(fmt.Sprintf("%v", am["Porcentaje"]), 64)
		abrev := strings.ToUpper(strings.TrimSpace(catalogo[int(idf)]))
		if abrev == "" {
			if peso > 0 {
				return nil, "sin_abreviacion", fmt.Sprintf("el área %d de la configuración no tiene abreviación en el catálogo", int(idf))
			}
			continue
		}
		v, hay := f.Puntajes.Areas[abrev]
		if !hay {
			if peso > 0 {
				faltan = append(faltan, abrev)
			}
			continue
		}
		res = append(res, map[string]interface{}{"criterioId": idf, "puntaje": v, "titulo": abrev})
	}
	if len(faltan) > 0 {
		sort.Strings(faltan)
		return nil, "incompleto", "falta el puntaje de " + strings.Join(faltan, ", ") + ", que el programa pondera"
	}
	return res, "", ""
}

func consultarTercerosPorDocumento(cli clientesCargueSnp, cfg configCargueSnp, docs []string) (map[string][]int, error) {
	partes := trozos(len(docs), cfg.TrozoConsulta)
	resultados := make([][]terceroDocumento, len(partes))
	errores := make([]error, len(partes))
	ejecutarEnParalelo(len(partes), cfg.Trabajadores, func(i int) {
		resultados[i], errores[i] = cli.TercerosPorDocumento(docs[partes[i][0]:partes[i][1]])
	})
	res := map[string][]int{}
	for i := range partes {
		if errores[i] != nil {
			return nil, errores[i]
		}
		for _, t := range resultados[i] {
			num := strings.TrimSpace(t.Numero)
			repetido := false
			for _, v := range res[num] {
				if v == t.TerceroId {
					repetido = true
				}
			}
			if !repetido {
				res[num] = append(res[num], t.TerceroId)
			}
		}
	}
	return res, nil
}

func consultarInscripcionesPregrado(cli clientesCargueSnp, cfg configCargueSnp, periodo int, personas []int, pregrado map[int]bool) (map[int][]inscripcionCargue, error) {
	partes := trozos(len(personas), cfg.TrozoConsulta)
	resultados := make([][]inscripcionCargue, len(partes))
	errores := make([]error, len(partes))
	ejecutarEnParalelo(len(partes), cfg.Trabajadores, func(i int) {
		resultados[i], errores[i] = cli.InscripcionesActivas(periodo, personas[partes[i][0]:partes[i][1]])
	})
	res := map[int][]inscripcionCargue{}
	for i := range partes {
		if errores[i] != nil {
			return nil, errores[i]
		}
		for _, ins := range resultados[i] {
			if pregrado[ins.ProgramaId] {
				res[ins.PersonaId] = append(res[ins.PersonaId], ins)
			}
		}
	}
	for p := range res {
		sort.Slice(res[p], func(i, j int) bool { return res[p][i].Id < res[p][j].Id })
	}
	return res, nil
}

// ---------------------------------------------------------------------------------------------------------------
// Implementación sobre los CRUD

type clientesHTTPCargueSnp struct {
	cfg         configCargueSnp
	http        *http.Client // propio de este cargue, con tiempo máximo por petición (el de utils_oas no tiene)
	terceros    string
	inscripcion string
	evaluacion  string
	proyecto    string
}

func nuevosClientesHTTPCargueSnp(cfg configCargueSnp) clientesCargueSnp {
	return &clientesHTTPCargueSnp{
		cfg:         cfg,
		http:        &http.Client{Timeout: cfg.TimeoutPeticion},
		terceros:    beego.AppConfig.String("TercerosService"),
		inscripcion: beego.AppConfig.String("InscripcionService"),
		evaluacion:  beego.AppConfig.String("EvaluacionInscripcionService"),
		proyecto:    beego.AppConfig.String("ProyectoAcademicoService"),
	}
}

// errTiempoAgotado marca una petición que superó el tiempo máximo. Al escribir, el resultado es incierto: el CRUD
// pudo haber creado el registro antes de que se agotara la espera.
var errTiempoAgotado = errors.New("tiempo agotado")

func esTiempoAgotado(err error) bool {
	if errors.Is(err, errTiempoAgotado) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func (c *clientesHTTPCargueSnp) hacer(metodo, urlp string, cuerpo interface{}) (int, []byte, error) {
	var lector io.Reader
	if cuerpo != nil {
		b, err := json.Marshal(cuerpo)
		if err != nil {
			return 0, nil, err
		}
		lector = bytes.NewReader(b)
	}
	req, err := http.NewRequest(metodo, urlp, lector)
	if err != nil {
		return 0, nil, err
	}
	// misma cabecera que el resto del MID (vacía si no se configuró)
	req.Header.Set("Authorization", request.GetHeader())
	req.Header.Set("Accept", "application/json")
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if esTiempoAgotado(err) {
			return 0, nil, fmt.Errorf("%w (más de %s)", errTiempoAgotado, c.cfg.TimeoutPeticion)
		}
		return 0, nil, err
	}
	defer resp.Body.Close()
	datos, err := io.ReadAll(resp.Body)
	if err != nil {
		if esTiempoAgotado(err) {
			return resp.StatusCode, nil, fmt.Errorf("%w (más de %s)", errTiempoAgotado, c.cfg.TimeoutPeticion)
		}
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, datos, nil
}

type entradaCache struct {
	expira time.Time
	valor  interface{}
}

var (
	cacheCargueMu sync.Mutex
	cacheCargue   = map[string]entradaCache{}
)

// conCache guarda el resultado unos segundos para que los bloques seguidos de una misma carga compartan lo que no
// cambia (mapa de fichas del periodo, programas de pregrado, catálogo). Con TTL 0 no se guarda nada.
func conCache(ttl time.Duration, clave string, cargar func() (interface{}, error)) (interface{}, error) {
	if ttl <= 0 {
		return cargar()
	}
	cacheCargueMu.Lock()
	defer cacheCargueMu.Unlock()
	if e, ok := cacheCargue[clave]; ok && time.Now().Before(e.expira) {
		return e.valor, nil
	}
	v, err := cargar()
	if err != nil {
		return nil, err
	}
	cacheCargue[clave] = entradaCache{expira: time.Now().Add(ttl), valor: v}
	return v, nil
}

// lista consulta una URL y devuelve solo los registros reales: el CRUD responde [{}] cuando no hay datos y un
// objeto con Status 404 cuando no hay coincidencias. Cualquier otra forma, o un fallo de red, es un error.
func (c *clientesHTTPCargueSnp) lista(urlp string) ([]map[string]interface{}, error) {
	_, datos, err := c.hacer("GET", urlp, nil)
	if err != nil {
		return nil, err
	}
	var crudo interface{}
	if err := json.Unmarshal(datos, &crudo); err != nil {
		return nil, fmt.Errorf("respuesta que no es JSON")
	}
	switch v := crudo.(type) {
	case []interface{}:
		var res []map[string]interface{}
		for _, e := range v {
			if m, ok := e.(map[string]interface{}); ok && len(m) > 0 {
				res = append(res, m)
			}
		}
		return res, nil
	case map[string]interface{}:
		if s, ok := v["Status"].(float64); ok && s == 404 {
			return nil, nil
		}
		if s, ok := v["Status"].(string); ok && s == "404" {
			return nil, nil
		}
		return nil, fmt.Errorf("respuesta inesperada del servicio: %v", v["Message"])
	case nil:
		return nil, nil
	}
	return nil, fmt.Errorf("respuesta inesperada del servicio")
}

func entero(v interface{}) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(n))
		return i, err == nil
	}
	return 0, false
}

func (c *clientesHTTPCargueSnp) TercerosPorDocumento(numeros []string) ([]terceroDocumento, error) {
	if len(numeros) == 0 {
		return nil, nil
	}
	escapados := make([]string, len(numeros))
	for i, n := range numeros {
		escapados[i] = url.QueryEscape(n)
	}
	l, err := c.lista(c.terceros + "datos_identificacion?limit=0&query=Activo:true,Numero__in:" + strings.Join(escapados, "|"))
	if err != nil {
		return nil, err
	}
	var res []terceroDocumento
	for _, r := range l {
		tercero, _ := r["TerceroId"].(map[string]interface{})
		id, ok := entero(tercero["Id"])
		if !ok {
			continue
		}
		res = append(res, terceroDocumento{TerceroId: id, Numero: fmt.Sprintf("%v", r["Numero"])})
	}
	return res, nil
}

func (c *clientesHTTPCargueSnp) InscripcionesActivas(periodo int, personas []int) ([]inscripcionCargue, error) {
	if len(personas) == 0 {
		return nil, nil
	}
	ids := make([]string, len(personas))
	for i, p := range personas {
		ids[i] = strconv.Itoa(p)
	}
	l, err := c.lista(c.inscripcion + "inscripcion?limit=0&sortby=Id&order=asc&query=Activo:true,PeriodoId:" + strconv.Itoa(periodo) + ",PersonaId__in:" + strings.Join(ids, "|"))
	if err != nil {
		return nil, err
	}
	var res []inscripcionCargue
	for _, r := range l {
		id, ok1 := entero(r["Id"])
		persona, ok2 := entero(r["PersonaId"])
		programa, ok3 := entero(r["ProgramaAcademicoId"])
		if ok1 && ok2 && ok3 {
			res = append(res, inscripcionCargue{Id: id, PersonaId: persona, ProgramaId: programa})
		}
	}
	return res, nil
}

func (c *clientesHTTPCargueSnp) ProgramasPregrado() (map[int]bool, error) {
	v, err := conCache(c.cfg.CacheTTL, "programas_pregrado", func() (interface{}, error) {
		l, err := c.lista(c.proyecto + "proyecto_academico_institucion?query=NivelFormacionId:1&limit=0")
		if err != nil {
			return nil, err
		}
		res := map[int]bool{}
		for _, r := range l {
			if id, ok := entero(r["Id"]); ok {
				res[id] = true
			}
		}
		return res, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(map[int]bool), nil
}

func (c *clientesHTTPCargueSnp) FichasDelPeriodo(periodo int) ([]fichaCargue, error) {
	v, err := conCache(c.cfg.CacheTTL, "fichas_"+strconv.Itoa(periodo), func() (interface{}, error) {
		l, err := c.lista(c.inscripcion + "inscripcion_pregrado?limit=0&query=Activo:true,InscripcionId.PeriodoId:" + strconv.Itoa(periodo) + ",InscripcionId.Activo:true")
		if err != nil {
			return nil, err
		}
		var res []fichaCargue
		for _, r := range l {
			ins, _ := r["InscripcionId"].(map[string]interface{})
			id, ok1 := entero(ins["Id"])
			persona, ok2 := entero(ins["PersonaId"])
			programa, ok3 := entero(ins["ProgramaAcademicoId"])
			snp := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", r["CodigoIcfes"])))
			if ok1 && ok2 && ok3 && snp != "" && snp != "<NIL>" {
				res = append(res, fichaCargue{InscripcionId: id, PersonaId: persona, ProgramaId: programa, Snp: snp,
					DocumentoIcfes: documentoDeExamen(r["NumeroIdentificacionIcfes"])})
			}
		}
		return res, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]fichaCargue), nil
}

func (c *clientesHTTPCargueSnp) CatalogoAbreviaciones(criterioId int) (map[int]string, error) {
	v, err := conCache(c.cfg.CacheTTL, "catalogo_"+strconv.Itoa(criterioId), func() (interface{}, error) {
		l, err := c.lista(c.evaluacion + "requisito?limit=0&query=Activo:true,RequisitoPadreId.Id:" + strconv.Itoa(criterioId))
		if err != nil {
			return nil, err
		}
		res := map[int]string{}
		for _, r := range l {
			if id, ok := entero(r["Id"]); ok {
				if a, ok := r["CodigoAbreviacion"].(string); ok {
					res[id] = a
				}
			}
		}
		return res, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(map[int]string), nil
}

func (c *clientesHTTPCargueSnp) ConfiguracionCriterio(programa, periodo, criterioId int) (*configuracionCargue, error) {
	l, err := c.lista(c.evaluacion + fmt.Sprintf("requisito_programa_academico?limit=0&query=Activo:true,ProgramaAcademicoId:%d,PeriodoId:%d,RequisitoId:%d", programa, periodo, criterioId))
	if err != nil {
		return nil, err
	}
	for _, r := range l {
		if activo, ok := r["Activo"].(bool); ok && !activo {
			continue
		}
		id, ok := entero(r["Id"])
		if !ok {
			continue
		}
		var especifico map[string]interface{}
		if texto, ok := r["PorcentajeEspecifico"].(string); !ok || json.Unmarshal([]byte(texto), &especifico) != nil {
			return nil, nil // configuración ilegible: se trata como sin configuración
		}
		requisito, _ := r["RequisitoId"].(map[string]interface{})
		return &configuracionCargue{RequisitoProgramaAcademico: r, Id: id, PorcentajeGeneral: r["PorcentajeGeneral"],
			PorcentajeEspecifico: especifico, Asistencia: requisito["Asistencia"]}, nil
	}
	return nil, nil
}

func (c *clientesHTTPCargueSnp) InscripcionesConDetalleActivo(requisitoProgramaId int) (map[int]bool, error) {
	l, err := c.lista(c.evaluacion + "detalle_evaluacion?limit=0&query=RequisitoProgramaAcademicoId:" + strconv.Itoa(requisitoProgramaId) + ",Activo:true")
	if err != nil {
		return nil, err
	}
	res := map[int]bool{}
	for _, r := range l {
		if id, ok := entero(r["InscripcionId"]); ok {
			res[id] = true
		} else if m, ok := r["InscripcionId"].(map[string]interface{}); ok {
			if id, ok := entero(m["Id"]); ok {
				res[id] = true
			}
		}
	}
	return res, nil
}

func (c *clientesHTTPCargueSnp) DocumentosDePersona(personaId int) ([]string, error) {
	l, err := c.lista(c.terceros + "datos_identificacion?limit=0&query=Activo:true,TerceroId.Id:" + strconv.Itoa(personaId))
	if err != nil {
		return nil, err
	}
	var res []string
	for _, r := range l {
		if n := strings.TrimSpace(fmt.Sprintf("%v", r["Numero"])); n != "" {
			res = append(res, n)
		}
	}
	return res, nil
}

func (c *clientesHTTPCargueSnp) NombresDePersonas(personas []int) (map[int]string, error) {
	res := map[int]string{}
	if len(personas) == 0 {
		return res, nil
	}
	ids := make([]string, len(personas))
	for i, p := range personas {
		ids[i] = strconv.Itoa(p)
	}
	l, err := c.lista(c.terceros + "tercero?limit=0&query=Activo:true,Id__in:" + strings.Join(ids, "|"))
	if err != nil {
		return nil, err
	}
	for _, r := range l {
		if id, ok := entero(r["Id"]); ok {
			res[id] = strings.TrimSpace(fmt.Sprintf("%v", r["NombreCompleto"]))
		}
	}
	return res, nil
}

func (c *clientesHTTPCargueSnp) CrearDetalle(cuerpo map[string]interface{}) error {
	estado, datos, err := c.hacer("POST", c.evaluacion+"detalle_evaluacion", cuerpo)
	if err != nil {
		return err
	}
	var respuesta map[string]interface{}
	if estado < 200 || estado > 299 || json.Unmarshal(datos, &respuesta) != nil || respuesta["Id"] == nil {
		return fmt.Errorf("el CRUD respondió %d sin devolver el registro creado", estado)
	}
	return nil
}
