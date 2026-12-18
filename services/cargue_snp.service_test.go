package services

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---- doble de los CRUD ------------------------------------------------------------------------------------------

type falsoCargue struct {
	mu              sync.Mutex
	terceros        map[string][]int
	inscripciones   map[int][]inscripcionCargue
	pregrado        map[int]bool
	fichas          []fichaCargue
	catalogo        map[int]string
	configs         map[int]*configuracionCargue
	cargadas        map[int]map[int]bool
	docs            map[int][]string
	nombres         map[int]string
	falla           map[int]bool
	fallaTiempo     map[int]bool
	retrasoConsulta time.Duration
	errTerceros     error
	retraso         time.Duration

	creados        map[int][]map[string]interface{}
	enCursoPorInsc map[int]int
	maxPorInsc     int
	llamadasTercer int
}

func nuevoFalso() *falsoCargue {
	return &falsoCargue{
		terceros: map[string][]int{}, inscripciones: map[int][]inscripcionCargue{}, pregrado: map[int]bool{10: true, 20: true, 30: true},
		catalogo: map[int]string{4: "PLC", 5: "PMA", 6: "PSC", 7: "PCN", 8: "PIN"},
		configs:  map[int]*configuracionCargue{}, cargadas: map[int]map[int]bool{}, docs: map[int][]string{}, falla: map[int]bool{}, fallaTiempo: map[int]bool{},
		creados: map[int][]map[string]interface{}{}, enCursoPorInsc: map[int]int{},
	}
}

// configuración con las cinco áreas y los pesos dados (en el orden PLC, PMA, PSC, PCN, PIN)
func configuracion(rpaId int, general float64, pesos [5]float64) *configuracionCargue {
	areas := []interface{}{}
	for i, p := range pesos {
		areas = append(areas, map[string]interface{}{"Id": float64(4 + i), "Porcentaje": p})
	}
	return &configuracionCargue{
		RequisitoProgramaAcademico: map[string]interface{}{"Id": float64(rpaId)},
		Id:                         rpaId, PorcentajeGeneral: general,
		PorcentajeEspecifico: map[string]interface{}{"areas": areas}, Asistencia: false,
	}
}

func (f *falsoCargue) TercerosPorDocumento(numeros []string) ([]terceroDocumento, error) {
	if f.errTerceros != nil {
		return nil, f.errTerceros
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.llamadasTercer++
	var res []terceroDocumento
	for _, n := range numeros {
		for _, t := range f.terceros[n] {
			res = append(res, terceroDocumento{TerceroId: t, Numero: n})
		}
	}
	return res, nil
}
func (f *falsoCargue) InscripcionesActivas(periodo int, personas []int) ([]inscripcionCargue, error) {
	var res []inscripcionCargue
	for _, p := range personas {
		res = append(res, f.inscripciones[p]...)
	}
	return res, nil
}
func (f *falsoCargue) ProgramasPregrado() (map[int]bool, error) {
	time.Sleep(f.retrasoConsulta)
	return f.pregrado, nil
}
func (f *falsoCargue) FichasDelPeriodo(int) ([]fichaCargue, error)       { return f.fichas, nil }
func (f *falsoCargue) CatalogoAbreviaciones(int) (map[int]string, error) { return f.catalogo, nil }
func (f *falsoCargue) ConfiguracionCriterio(programa, _, _ int) (*configuracionCargue, error) {
	return f.configs[programa], nil
}
func (f *falsoCargue) InscripcionesConDetalleActivo(rpa int) (map[int]bool, error) {
	return f.cargadas[rpa], nil
}
func (f *falsoCargue) DocumentosDePersona(id int) ([]string, error) { return f.docs[id], nil }
func (f *falsoCargue) NombresDePersonas(ids []int) (map[int]string, error) {
	res := map[int]string{}
	for _, id := range ids {
		if n, ok := f.nombres[id]; ok {
			res[id] = n
		}
	}
	return res, nil
}
func (f *falsoCargue) CrearDetalle(c map[string]interface{}) error {
	insc := c["InscripcionId"].(int)
	f.mu.Lock()
	f.enCursoPorInsc[insc]++
	if f.enCursoPorInsc[insc] > f.maxPorInsc {
		f.maxPorInsc = f.enCursoPorInsc[insc]
	}
	f.mu.Unlock()
	if f.retraso > 0 {
		time.Sleep(f.retraso)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enCursoPorInsc[insc]--
	if f.fallaTiempo[insc] {
		return fmt.Errorf("%w (más de 10s)", errTiempoAgotado)
	}
	if f.falla[insc] {
		return fmt.Errorf("falla simulada")
	}
	f.creados[insc] = append(f.creados[insc], c)
	return nil
}

// ---- utilidades de prueba ---------------------------------------------------------------------------------------

func configPrueba() configCargueSnp {
	return configCargueSnp{Prefijos: map[string]bool{"AC": true, "VG": true}, Trabajadores: 4, Presupuesto: time.Minute,
		MaxFilas: 500, TrozoConsulta: 2, CriterioId: 1,
		ColumnaObservaciones: "OBSERVACIONES", PosicionObservaciones: 32, SinObservacion: map[string]bool{}}
}

// fila arma una línea de 33 columnas con la forma del archivo de PRISMA
func fila(linea int, snp, doc, obs string, global string, areas [5]string) FilaCargueSnp {
	cols := make([]string, 33)
	cols[0], cols[2], cols[3], cols[10], cols[32] = snp, "TI", doc, global, obs
	for i, a := range areas {
		cols[11+i] = a
	}
	return FilaCargueSnp{Linea: linea, Columnas: cols}
}

var puntajes80 = [5]string{"60", "70", "80", "90", "100"}

func ejecutar(t *testing.T, f *falsoCargue, cfg configCargueSnp, filas []FilaCargueSnp) ReporteCargueSnp {
	t.Helper()
	cuerpo, _ := json.Marshal(SolicitudCargueSnp{PeriodoId: 79, Filas: filas})
	resp := procesarCargueSnp(cuerpo, cfg, f, time.Now())
	if !resp.Success {
		t.Fatalf("respuesta sin éxito: %v %v", resp.Status, resp.Message)
	}
	return resp.Data.(ReporteCargueSnp)
}

func detallesDe(r ReporteCargueSnp, linea int) []DetalleFilaCargueSnp {
	var res []DetalleFilaCargueSnp
	for _, d := range r.Detalle {
		if d.Linea == linea {
			res = append(res, d)
		}
	}
	return res
}

func nota(t *testing.T, f *falsoCargue, insc int) float64 {
	t.Helper()
	c := f.creados[insc]
	if len(c) != 1 {
		t.Fatalf("inscripción %d: se esperaba 1 escritura y hubo %d", insc, len(c))
	}
	return c[0]["NotaRequisito"].(float64)
}

// ---- pruebas ----------------------------------------------------------------------------------------------------

// Una fila por categoría, más una persona con dos inscripciones en programas distintos.
func TestCargueSnpUnaFilaPorCategoria(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20}) // programa A
	f.configs[20] = configuracion(2000, 50, [5]float64{40, 10, 10, 10, 30})  // programa B, otra ponderación
	// programa 30: sin configuración

	// persona 1: dos inscripciones de pregrado en programas distintos
	f.terceros["1001"] = []int{1}
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}, {12, 1, 20}}
	f.fichas = append(f.fichas, fichaCargue{11, 1, 10, "AC000000000001", ""}, fichaCargue{12, 1, 20, "AC000000000001", ""})
	// persona 2: el SNP del archivo es el de la ficha de la persona 3
	f.terceros["1002"] = []int{2}
	f.inscripciones[2] = []inscripcionCargue{{21, 2, 10}}
	f.fichas = append(f.fichas, fichaCargue{21, 2, 10, "AC000000000002", ""})
	// persona 3: programa sin configuración
	f.terceros["1003"] = []int{3}
	f.inscripciones[3] = []inscripcionCargue{{31, 3, 30}}
	f.fichas = append(f.fichas, fichaCargue{31, 3, 30, "AC000000000099", ""})
	// persona 4: ya cargada
	f.terceros["1004"] = []int{4}
	f.inscripciones[4] = []inscripcionCargue{{41, 4, 10}}
	f.fichas = append(f.fichas, fichaCargue{41, 4, 10, "AC000000000004", ""})
	f.cargadas[1000] = map[int]bool{41: true}
	// persona 5: el documento del archivo no está en terceros, pero el SNP es de una inscripción de otra persona
	f.inscripciones[5] = []inscripcionCargue{{51, 5, 10}}
	f.fichas = append(f.fichas, fichaCargue{51, 5, 10, "AC000000000005", ""})
	f.docs[5] = []string{"9005", "9006"}
	// persona 11 y 12 comparten el documento 1011: ambiguo
	f.terceros["1011"] = []int{111, 112}
	f.inscripciones[111] = []inscripcionCargue{{1111, 111, 10}}
	f.inscripciones[112] = []inscripcionCargue{{1121, 112, 10}}
	// persona 12: inscripción de pregrado sin ficha
	f.terceros["1012"] = []int{12}
	f.inscripciones[12] = []inscripcionCargue{{121, 12, 10}}
	// persona 13: prefijo VG aceptado
	f.terceros["1013"] = []int{13}
	f.inscripciones[13] = []inscripcionCargue{{131, 13, 10}}
	f.fichas = append(f.fichas, fichaCargue{131, 13, 10, "VG000000000013", ""})
	// persona 14: solo tiene inscripción de posgrado (programa 99, no es de pregrado)
	f.terceros["1014"] = []int{14}
	f.inscripciones[14] = []inscripcionCargue{{141, 14, 99}}
	// persona 10: fila repetida con los mismos puntajes
	f.terceros["1010"] = []int{10}
	f.inscripciones[10] = []inscripcionCargue{{101, 10, 10}}
	f.fichas = append(f.fichas, fichaCargue{101, 10, 10, "AC000000000010", ""})

	filas := []FilaCargueSnp{
		{Linea: 1, Columnas: append([]string{"CODREGSNP", "NOMBRE", "TIPODOCIDE", "NODOCIDENT"}, make([]string, 29)...)}, // encabezado
		{Linea: 2, Columnas: []string{"", "", ""}}, // vacía
		fila(3, "AC000000000001", "1001", "", "300", puntajes80),
		fila(4, "AC000000000099", "1002", "", "300", puntajes80),
		fila(5, "AC000000000099", "1003", "", "300", puntajes80), // mismo SNP que la línea 4, documentos distintos: conflicto
		fila(6, "AC000000000004", "1004", "", "300", puntajes80),
		fila(7, "AC000000000005", "7777", "", "300", puntajes80),
		fila(8, "AC000000000006", "7778", "", "300", puntajes80),
		fila(9, "EK000000000007", "1007", "", "300", puntajes80),
		fila(10, "AC000000000008", "1008", "1", "300", puntajes80),
		fila(11, "AC000000000009", "1009", "", "300", [5]string{"60", "70", "80", "90", "100"}),
		fila(12, "AC000000000009", "1009", "", "300", [5]string{"61", "70", "80", "90", "100"}),
		fila(13, "AC000000000011", "1011", "", "300", puntajes80),
		fila(14, "AC000000000012", "1012", "", "300", puntajes80),
		fila(15, "VG000000000013", "1013", "", "300", puntajes80),
		fila(16, "AC000000000014", "1014", "", "300", puntajes80),
		fila(17, "AC000000000010", "1010", "", "300", puntajes80),
		fila(18, "AC000000000010", "1010", "", "300", puntajes80),                              // repetida igual
		{Linea: 19, Columnas: []string{"AC1", "x"}},                                            // estructura
		fila(20, "AC000000000015", "1015", "", "300", [5]string{"60", "x", "80", "90", "100"}), // no numérico
	}
	r := ejecutar(t, f, configPrueba(), filas)

	esperado := map[string]int{
		CatGuardada:  4, // persona 1 (2 programas), 13 y 10; la persona 2 es conflicto de SNP con la línea 5
		CatYaCargada: 1, CatNoEncontrada: 2, CatPendienteSeparacion: 1, CatPrefijoDesconocido: 1, CatConObservaciones: 1,
		CatConflicto: 4, CatProgramaSinConfig: 0, CatDocumentoAmbiguo: 1, CatSinFichaIcfes: 1, CatFilaInvalida: 2, CatErrorEscritura: 0,
	}
	// líneas 4 y 5 son conflicto por SNP compartido (2); líneas 11 y 12 conflicto por puntajes distintos (2)
	for cat, n := range esperado {
		if r.Conteos[cat] != n {
			t.Errorf("categoría %s: esperado %d, hubo %d", cat, n, r.Conteos[cat])
		}
	}
	if r.Omitidas != 2 {
		t.Errorf("omitidas: esperado 2, hubo %d", r.Omitidas)
	}
	if r.RepetidasIguales != 1 {
		t.Errorf("repetidas iguales: esperado 1, hubo %d", r.RepetidasIguales)
	}
	// la persona con dos inscripciones recibe notas distintas, según la ponderación de su programa
	if got := nota(t, f, 11); got != 80 {
		t.Errorf("programa A: nota %v, esperada 80", got)
	}
	if got := nota(t, f, 12); got != 39 {
		t.Errorf("programa B: nota %v, esperada 39", got)
	}
	// las personas 10 y 13 también se escribieron, y las demás no
	for _, i := range []int{101, 131} {
		nota(t, f, i)
	}
	for _, i := range []int{31, 41, 51, 121, 141, 1111, 1121} {
		if len(f.creados[i]) != 0 {
			t.Errorf("la inscripción %d no debía escribirse", i)
		}
	}
	// pendiente de separación: documento del archivo y documentos de la persona dueña
	d := detallesDe(r, 7)
	if len(d) != 1 || d[0].Categoria != CatPendienteSeparacion || d[0].Documento != "7777" ||
		strings.Join(d[0].DocumentosInscripcion, ",") != "9005,9006" {
		t.Errorf("detalle de pendiente de separación incorrecto: %+v", d)
	}
	// desacuerdo de SNP por documento: línea 4 (persona 2) se resolvió por documento y lleva nota... pero es conflicto
	// con la línea 5, así que no se escribió; la nota se prueba aparte
	if len(f.creados[21]) != 0 {
		t.Errorf("la línea 4 era conflicto de SNP y no debía escribirse")
	}
	if d := detallesDe(r, 14); len(d) != 1 || d[0].Categoria != CatSinFichaIcfes || d[0].InscripcionId != 121 {
		t.Errorf("detalle sin ficha incorrecto: %+v", d)
	}
	if d := detallesDe(r, 16); len(d) != 1 || d[0].Categoria != CatNoEncontrada {
		t.Errorf("posgrado debe quedar como no encontrada: %+v", d)
	}
	if d := detallesDe(r, 19); len(d) != 1 || d[0].Categoria != CatFilaInvalida {
		t.Errorf("estructura inválida: %+v", d)
	}
}

func TestCargueSnpProgramaSinConfiguracionNoDetieneOtros(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.terceros["1"], f.terceros["2"] = []int{1}, []int{2}
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}}
	f.inscripciones[2] = []inscripcionCargue{{21, 2, 30}} // programa 30 sin configuración
	f.fichas = []fichaCargue{{11, 1, 10, "AC000000000001", ""}, {21, 2, 30, "AC000000000002", ""}}
	r := ejecutar(t, f, configPrueba(), []FilaCargueSnp{
		fila(1, "AC000000000001", "1", "", "", puntajes80),
		fila(2, "AC000000000002", "2", "", "", puntajes80),
	})
	if r.Conteos[CatGuardada] != 1 || r.Conteos[CatProgramaSinConfig] != 1 {
		t.Errorf("conteos inesperados: %v", r.Conteos)
	}
	nota(t, f, 11)
}

func TestCargueSnpNotaDeDesacuerdoDeSnp(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.terceros["1002"] = []int{2}
	f.inscripciones[2] = []inscripcionCargue{{21, 2, 10}}
	f.inscripciones[3] = []inscripcionCargue{{31, 3, 10}}
	f.fichas = []fichaCargue{{21, 2, 10, "AC000000000002", ""}, {31, 3, 10, "AC000000000099", ""}}
	r := ejecutar(t, f, configPrueba(), []FilaCargueSnp{fila(1, "AC000000000099", "1002", "", "", puntajes80)})
	if r.Conteos[CatGuardada] != 1 {
		t.Fatalf("se esperaba 1 guardada: %v", r.Conteos)
	}
	nota(t, f, 21)
	d := detallesDe(r, 1)
	if len(d) != 1 || d[0].Categoria != CatGuardada || !strings.Contains(d[0].Nota, "otra persona") {
		t.Errorf("la fila guardada debía llevar la nota del desacuerdo: %+v", d)
	}
}

func TestCargueSnpPuntajeIncompletoNoSeEscribe(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.terceros["1"] = []int{1}
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}}
	f.fichas = []fichaCargue{{11, 1, 10, "AC000000000001", ""}}
	r := ejecutar(t, f, configPrueba(), []FilaCargueSnp{fila(1, "AC000000000001", "1", "", "", [5]string{"60", "70", "80", "90", ""})})
	if r.Conteos[CatFilaInvalida] != 1 || len(f.creados) != 0 {
		t.Errorf("un puntaje que el programa pondera y falta no debe calcular una nota: %v", r.Conteos)
	}
}

func TestCargueSnpPrefijosConfigurables(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.terceros["1"] = []int{1}
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}}
	f.fichas = []fichaCargue{{11, 1, 10, "EK000000000001", ""}}
	// por defecto EK no se acepta
	r := ejecutar(t, f, configPrueba(), []FilaCargueSnp{fila(1, "EK000000000001", "1", "", "", puntajes80)})
	if r.Conteos[CatPrefijoDesconocido] != 1 {
		t.Errorf("EK debía ser prefijo desconocido: %v", r.Conteos)
	}
	// si la configuración lo incluye, se acepta
	cfg := configPrueba()
	cfg.Prefijos["EK"] = true
	r = ejecutar(t, f, cfg, []FilaCargueSnp{fila(1, "ek000000000001", "1", "", "", puntajes80)})
	if r.Conteos[CatGuardada] != 1 {
		t.Errorf("con EK configurado debía guardarse: %v", r.Conteos)
	}
}

func TestCargueSnpMismaInscripcionPorDosDocumentos(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	// una persona figura con dos documentos (TI y CC) y el archivo trae una fila por cada uno
	f.terceros["2001"], f.terceros["2002"] = []int{20}, []int{20}
	f.inscripciones[20] = []inscripcionCargue{{201, 20, 10}}
	f.fichas = []fichaCargue{{201, 20, 10, "AC000000000020", ""}}
	iguales := ejecutar(t, f, configPrueba(), []FilaCargueSnp{
		fila(1, "AC000000000020", "2001", "", "", puntajes80), fila(2, "AC000000000021", "2002", "", "", puntajes80)})
	if iguales.Conteos[CatGuardada] != 1 || iguales.RepetidasIguales != 1 {
		t.Errorf("iguales: %v repetidas=%d", iguales.Conteos, iguales.RepetidasIguales)
	}
	nota(t, f, 201)

	f2 := nuevoFalso()
	f2.configs, f2.terceros, f2.inscripciones, f2.fichas = f.configs, f.terceros, f.inscripciones, f.fichas
	distintas := ejecutar(t, f2, configPrueba(), []FilaCargueSnp{
		fila(1, "AC000000000020", "2001", "", "", puntajes80), fila(2, "AC000000000021", "2002", "", "", [5]string{"1", "2", "3", "4", "5"})})
	if distintas.Conteos[CatConflicto] != 2 || len(f2.creados) != 0 {
		t.Errorf("distintas: %v", distintas.Conteos)
	}
}

func TestCargueSnpErrorDeEscrituraSeReporta(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	for i := 1; i <= 2; i++ {
		f.terceros[strconv.Itoa(i)] = []int{i}
		f.inscripciones[i] = []inscripcionCargue{{i * 10, i, 10}}
		f.fichas = append(f.fichas, fichaCargue{i * 10, i, 10, fmt.Sprintf("AC00000000000%d", i), ""})
	}
	f.falla[20] = true
	r := ejecutar(t, f, configPrueba(), []FilaCargueSnp{fila(1, "AC000000000001", "1", "", "", puntajes80), fila(2, "AC000000000002", "2", "", "", puntajes80)})
	if r.Conteos[CatGuardada] != 1 || r.Conteos[CatErrorEscritura] != 1 {
		t.Errorf("conteos: %v", r.Conteos)
	}
}

// Con muchas filas y varios trabajadores: nunca dos goroutines sobre la misma inscripción y una escritura por inscripción.
// Correr con -race.
func TestCargueSnpConcurrenciaUnaEscrituraPorInscripcion(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.retraso = time.Millisecond
	var filas []FilaCargueSnp
	for i := 1; i <= 80; i++ {
		doc := strconv.Itoa(5000 + i)
		f.terceros[doc] = []int{i}
		f.inscripciones[i] = []inscripcionCargue{{i * 10, i, 10}}
		snp := fmt.Sprintf("AC%012d", i)
		f.fichas = append(f.fichas, fichaCargue{i * 10, i, 10, snp, ""})
		filas = append(filas, fila(i, snp, doc, "", "", puntajes80))
		if i%4 == 0 { // una de cada cuatro viene repetida, igual
			filas = append(filas, fila(1000+i, snp, doc, "", "", puntajes80))
		}
	}
	cfg := configPrueba()
	cfg.Trabajadores = 8
	r := ejecutar(t, f, cfg, filas)
	if r.Conteos[CatGuardada] != 80 || r.RepetidasIguales != 20 {
		t.Errorf("conteos: %v repetidas=%d", r.Conteos, r.RepetidasIguales)
	}
	if f.maxPorInsc != 1 {
		t.Errorf("hubo %d escrituras simultáneas sobre una misma inscripción", f.maxPorInsc)
	}
	for i := 1; i <= 80; i++ {
		if len(f.creados[i*10]) != 1 {
			t.Fatalf("la inscripción %d tuvo %d escrituras", i*10, len(f.creados[i*10]))
		}
	}
	if f.llamadasTercer < 40 { // 80 documentos en trozos de 2
		t.Errorf("las consultas de terceros no se partieron en trozos: %d", f.llamadasTercer)
	}
}

// Si el presupuesto se agota, lo que no se tocó se devuelve como sin procesar y lo escrito queda reportado.
func TestCargueSnpPresupuestoDeTiempo(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.retraso = 40 * time.Millisecond
	var filas []FilaCargueSnp
	for i := 1; i <= 10; i++ {
		doc := strconv.Itoa(i)
		f.terceros[doc] = []int{i}
		f.inscripciones[i] = []inscripcionCargue{{i * 10, i, 10}}
		snp := fmt.Sprintf("AC%012d", i)
		f.fichas = append(f.fichas, fichaCargue{i * 10, i, 10, snp, ""})
		filas = append(filas, fila(i, snp, doc, "", "", puntajes80))
	}
	cfg := configPrueba()
	cfg.Trabajadores = 1
	cfg.Presupuesto = 100 * time.Millisecond
	r := ejecutar(t, f, cfg, filas)
	if len(r.SinProcesar) == 0 || len(r.SinProcesar) == 10 {
		t.Fatalf("debía quedar una parte sin procesar: %v", r.SinProcesar)
	}
	if r.Conteos[CatGuardada]+len(r.SinProcesar) != 10 {
		t.Errorf("guardadas %d + sin procesar %d deben sumar 10", r.Conteos[CatGuardada], len(r.SinProcesar))
	}
}

func TestCargueSnpEncabezadoPorNombre(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.terceros["1"] = []int{1}
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}}
	f.fichas = []fichaCargue{{11, 1, 10, "AC000000000001", ""}}
	// columnas en otro orden y con observaciones vacías
	enc := []string{"OBSERVACIONES", "GLOBAL", "PLC", "PMA", "PSC", "PCN", "PIN", "NODOCIDENT", "CODREGSNP"}
	cuerpo, _ := json.Marshal(SolicitudCargueSnp{PeriodoId: 79, Encabezado: enc, Filas: []FilaCargueSnp{
		{Linea: 2, Columnas: []string{"", "300", "60", "70", "80", "90", "100", "1", "AC000000000001"}}}})
	resp := procesarCargueSnp(cuerpo, configPrueba(), f, time.Now())
	if !resp.Success || resp.Data.(ReporteCargueSnp).Conteos[CatGuardada] != 1 {
		t.Fatalf("no se guardó con encabezado por nombre: %+v", resp)
	}
	if got := nota(t, f, 11); got != 80 {
		t.Errorf("nota %v, esperada 80", got)
	}
}

func TestCargueSnpSolicitudInvalida(t *testing.T) {
	f := nuevoFalso()
	for nombre, cuerpo := range map[string]string{
		"json roto":                `{`,
		"sin periodo":              `{"Filas":[{"Linea":1,"Columnas":["a"]}]}`,
		"sin filas":                `{"PeriodoId":79,"Filas":[]}`,
		"encabezado sin documento": `{"PeriodoId":79,"Encabezado":["CODREGSNP"],"Filas":[{"Linea":1,"Columnas":["a"]}]}`,
	} {
		if resp := procesarCargueSnp([]byte(cuerpo), configPrueba(), f, time.Now()); resp.Success || resp.Status != 400 {
			t.Errorf("%s: se esperaba 400, hubo %d", nombre, resp.Status)
		}
	}
	cfg := configPrueba()
	cfg.MaxFilas = 1
	cuerpo, _ := json.Marshal(SolicitudCargueSnp{PeriodoId: 79, Filas: []FilaCargueSnp{fila(1, "AC1", "1", "", "", puntajes80), fila(2, "AC2", "2", "", "", puntajes80)}})
	if resp := procesarCargueSnp(cuerpo, cfg, f, time.Now()); resp.Success || resp.Status != 400 {
		t.Errorf("bloque demasiado grande: se esperaba 400, hubo %d", resp.Status)
	}
}

// Una escritura que agota el tiempo es error_escritura (resultado incierto), no sin procesar.
func TestCargueSnpEscrituraConTiempoAgotado(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	for i := 1; i <= 2; i++ {
		f.terceros[strconv.Itoa(i)] = []int{i}
		f.inscripciones[i] = []inscripcionCargue{{i * 10, i, 10}}
		f.fichas = append(f.fichas, fichaCargue{i * 10, i, 10, fmt.Sprintf("AC00000000000%d", i), ""})
	}
	f.fallaTiempo[20] = true
	r := ejecutar(t, f, configPrueba(), []FilaCargueSnp{fila(1, "AC000000000001", "1", "", "", puntajes80), fila(2, "AC000000000002", "2", "", "", puntajes80)})
	if r.Conteos[CatGuardada] != 1 || r.Conteos[CatErrorEscritura] != 1 || len(r.SinProcesar) != 0 {
		t.Fatalf("conteos: %v sin procesar: %v", r.Conteos, r.SinProcesar)
	}
	d := detallesDe(r, 2)
	if len(d) != 1 || !strings.Contains(d[0].Motivo, "tiempo agotado") || !strings.Contains(d[0].Motivo, "pudo haberse creado") {
		t.Errorf("el motivo debe explicar que el resultado es incierto: %+v", d)
	}
}

// Una consulta previa que agota el tiempo aborta el bloque sin escribir nada.
func TestCargueSnpConsultaConTiempoAgotadoNoEscribe(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.errTerceros = fmt.Errorf("%w (más de 10s)", errTiempoAgotado)
	cuerpo, _ := json.Marshal(SolicitudCargueSnp{PeriodoId: 79, Filas: []FilaCargueSnp{fila(1, "AC000000000001", "1", "", "", puntajes80)}})
	resp := procesarCargueSnp(cuerpo, configPrueba(), f, time.Now())
	if resp.Success || resp.Status != 502 || !strings.Contains(fmt.Sprint(resp.Message), "Tiempo agotado") || len(f.creados) != 0 {
		t.Errorf("se esperaba 502 con aviso de tiempo agotado y sin escrituras: %+v", resp)
	}
}

// El cliente HTTP propio corta una petición colgada y entiende las formas de respuesta del CRUD.
func TestClienteHTTPCargueSnpTiempoYFormas(t *testing.T) {
	lento := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/lento"):
			select {
			case <-lento:
			case <-time.After(2 * time.Second):
			}
		case strings.HasPrefix(r.URL.Path, "/vacio"):
			w.Write([]byte(`[{}]`))
		case strings.HasPrefix(r.URL.Path, "/no-hay"):
			w.Write([]byte(`{"Status":404,"Message":"not found"}`))
		case strings.HasPrefix(r.URL.Path, "/error"):
			w.Write([]byte(`{"Status":500,"Message":"se cayó"}`))
		case strings.HasPrefix(r.URL.Path, "/datos"):
			w.Write([]byte(`[{"Id":1},{}]`))
		case strings.HasPrefix(r.URL.Path, "/detalle_evaluacion"):
			w.WriteHeader(201)
			w.Write([]byte(`{"Id":77}`))
		default:
			w.WriteHeader(500)
			w.Write([]byte(`{"Message":"mal"}`))
		}
	}))
	defer srv.Close()
	defer close(lento)
	c := &clientesHTTPCargueSnp{cfg: configCargueSnp{TimeoutPeticion: 80 * time.Millisecond}, http: &http.Client{Timeout: 80 * time.Millisecond}, evaluacion: srv.URL + "/"}

	inicio := time.Now()
	if _, err := c.lista(srv.URL + "/lento"); !esTiempoAgotado(err) {
		t.Errorf("la consulta colgada debía dar tiempo agotado: %v", err)
	}
	if time.Since(inicio) > time.Second {
		t.Errorf("tardó %s en cortar", time.Since(inicio))
	}
	if l, err := c.lista(srv.URL + "/vacio"); err != nil || len(l) != 0 {
		t.Errorf("[{}] debe ser lista vacía: %v %v", l, err)
	}
	if l, err := c.lista(srv.URL + "/no-hay"); err != nil || len(l) != 0 {
		t.Errorf("404 del CRUD debe ser lista vacía: %v %v", l, err)
	}
	if _, err := c.lista(srv.URL + "/error"); err == nil || esTiempoAgotado(err) {
		t.Errorf("un error del servicio debe ser error, no tiempo agotado: %v", err)
	}
	if l, err := c.lista(srv.URL + "/datos"); err != nil || len(l) != 1 {
		t.Errorf("debe ignorar los objetos vacíos: %v %v", l, err)
	}
	if err := c.CrearDetalle(map[string]interface{}{"InscripcionId": 1}); err != nil {
		t.Errorf("la creación debía salir bien: %v", err)
	}
	c.evaluacion = srv.URL + "/lento/"
	if err := c.CrearDetalle(map[string]interface{}{"InscripcionId": 1}); !esTiempoAgotado(err) {
		t.Errorf("la escritura colgada debía dar tiempo agotado: %v", err)
	}
	c.evaluacion = srv.URL + "/otra/"
	if err := c.CrearDetalle(map[string]interface{}{"InscripcionId": 1}); err == nil || esTiempoAgotado(err) {
		t.Errorf("un 500 es error de escritura, no tiempo agotado: %v", err)
	}
}

// Si las consultas previas ya agotaron el presupuesto, no se escribe nada y todo vuelve como sin procesar.
func TestCargueSnpPresupuestoAgotadoEnLasConsultas(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.retrasoConsulta = 60 * time.Millisecond
	f.terceros["1"] = []int{1}
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}}
	f.fichas = []fichaCargue{{11, 1, 10, "AC000000000001", ""}}
	cfg := configPrueba()
	cfg.Presupuesto = 20 * time.Millisecond
	r := ejecutar(t, f, cfg, []FilaCargueSnp{fila(1, "AC000000000001", "1", "", "", puntajes80), fila(2, "EK000000000002", "2", "", "", puntajes80)})
	if len(r.SinProcesar) != 1 || r.SinProcesar[0] != 1 || len(f.creados) != 0 {
		t.Errorf("sin procesar %v, escrituras %d", r.SinProcesar, len(f.creados))
	}
	// lo que se clasificó antes de consultar (prefijo desconocido) sí queda reportado
	if r.Conteos[CatPrefijoDesconocido] != 1 {
		t.Errorf("la fila EK debía quedar reportada: %v", r.Conteos)
	}
}

// Los valores configurados como «sin observación» no apartan la fila; cualquier otro valor sí.
func TestCargueSnpValoresSinObservacionConfigurables(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.terceros["1"] = []int{1}
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}}
	f.fichas = []fichaCargue{{11, 1, 10, "AC000000000001", ""}}
	cfg := configPrueba()
	cfg.SinObservacion = map[string]bool{"PUBLICADO": true}
	r := ejecutar(t, f, cfg, []FilaCargueSnp{fila(1, "AC000000000001", "1", "publicado", "", puntajes80), fila(2, "AC000000000002", "2", "otra cosa", "", puntajes80)})
	if r.Conteos[CatGuardada] != 1 || r.Conteos[CatConObservaciones] != 1 {
		t.Errorf("conteos inesperados: %v", r.Conteos)
	}
}

// La columna de observaciones puede llamarse distinto y estar en otra posición.
func TestCargueSnpColumnaObservacionesConfigurable(t *testing.T) {
	cfg := configPrueba()
	cfg.ColumnaObservaciones, cfg.PosicionObservaciones = "NOVEDAD", 20
	if idx, err := resolverIndices(nil, cfg); err != nil || idx.observ != 20 {
		t.Errorf("sin encabezado debía usar la posición configurada: %v %v", idx.observ, err)
	}
	enc := []string{"CODREGSNP", "NODOCIDENT", "GLOBAL", "PLC", "PMA", "PSC", "PCN", "PIN", "NOVEDAD"}
	idx, err := resolverIndices(enc, cfg)
	if err != nil || idx.observ != 8 {
		t.Errorf("con encabezado debía buscar NOVEDAD por nombre: %v %v", idx.observ, err)
	}
}

// filaConNombre arma una fila como `fila` pero con el nombre del archivo en la columna NOMBRE.
func filaConNombre(linea int, snp, doc, nombre string) FilaCargueSnp {
	f := fila(linea, snp, doc, "", "300", puntajes80)
	f.Columnas[1] = nombre
	return f
}

func TestCargueSnpDocumentoDeLaFichaIdentificaLaFila(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	// la persona 1 tiene hoy otro documento; la ficha guarda el del examen (el que trae el archivo)
	f.terceros["9001"] = []int{1}
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}}
	f.fichas = []fichaCargue{{11, 1, 10, "AC000000000001", "5555"}}
	// la persona 2: ficha con el valor de relleno: no sirve para identificar
	f.inscripciones[2] = []inscripcionCargue{{21, 2, 10}}
	f.fichas = append(f.fichas, fichaCargue{21, 2, 10, "AC000000000002", ""})
	f.docs[2] = []string{"9002"}
	r := ejecutar(t, f, configPrueba(), []FilaCargueSnp{
		filaConNombre(1, "AC000000000001", "05555", "CUALQUIER NOMBRE"), // el documento con ceros a la izquierda sigue coincidiendo
		filaConNombre(2, "AC000000000002", "1", ""),                     // el relleno (1) de la ficha nunca coincide
	})
	if r.Conteos[CatGuardada] != 1 || r.Conteos[CatPendienteSeparacion] != 1 {
		t.Fatalf("conteos inesperados: %v", r.Conteos)
	}
	d := detallesDe(r, 1)
	if len(d) != 1 || d[0].InscripcionId != 11 || !strings.Contains(d[0].Nota, "documento de la ficha") {
		t.Errorf("la línea 1 debía escribirse por el documento de la ficha con nota: %+v", d)
	}
	if got := nota(t, f, 11); got != 80 {
		t.Errorf("nota %v, esperada 80", got)
	}
}

func TestCargueSnpIdentificaPorSnpYNombre(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}}
	f.fichas = []fichaCargue{{11, 1, 10, "AC000000000001", "5555"}}
	f.nombres = map[int]string{1: "María Fernanda Pérez Gómez"}
	f.docs[1] = []string{"9001"}
	f.inscripciones[2] = []inscripcionCargue{{21, 2, 10}}
	f.fichas = append(f.fichas, fichaCargue{21, 2, 10, "AC000000000002", "6666"})
	f.nombres[2] = "Juan Carlos Rojas"
	f.docs[2] = []string{"9002"}
	r := ejecutar(t, f, configPrueba(), []FilaCargueSnp{
		filaConNombre(1, "AC000000000001", "7777", "PEREZ GOMEZ, MARIA FERNANDA"), // mismo nombre, otro orden, sin tildes
		filaConNombre(2, "AC000000000002", "7778", "OTRA PERSONA DISTINTA"),       // otro nombre
	})
	if r.Conteos[CatGuardada] != 1 || r.Conteos[CatPendienteSeparacion] != 1 {
		t.Fatalf("conteos inesperados: %v", r.Conteos)
	}
	d := detallesDe(r, 1)
	if len(d) != 1 || !strings.Contains(d[0].Nota, "SNP y nombre") {
		t.Errorf("la línea 1 debía escribirse con la nota de SNP y nombre: %+v", d)
	}
	p := detallesDe(r, 2)
	if len(p) != 1 || p[0].Categoria != CatPendienteSeparacion || len(p[0].DocumentosInscripcion) != 1 || p[0].DocumentosInscripcion[0] != "9002" ||
		!strings.Contains(p[0].Motivo, "otro nombre") {
		t.Errorf("la línea 2 debía quedar pendiente con el documento de la dueña: %+v", p)
	}
}

func TestCargueSnpSinColumnaNombreNoSePuedeComparar(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}}
	f.fichas = []fichaCargue{{11, 1, 10, "AC000000000001", "5555"}}
	f.nombres = map[int]string{1: "ANA PEREZ"}
	enc := []string{"CODREGSNP", "NODOCIDENT", "GLOBAL", "PLC", "PMA", "PSC", "PCN", "PIN", "OBSERVACIONES"}
	cuerpo, _ := json.Marshal(SolicitudCargueSnp{PeriodoId: 79, Encabezado: enc, Filas: []FilaCargueSnp{
		{Linea: 2, Columnas: []string{"AC000000000001", "7777", "300", "80", "80", "80", "80", "80", ""}}}})
	resp := procesarCargueSnp(cuerpo, configPrueba(), f, time.Now())
	if !resp.Success || resp.Data.(ReporteCargueSnp).Conteos[CatPendienteSeparacion] != 1 {
		t.Fatalf("sin columna NOMBRE debía quedar pendiente: %+v", resp)
	}
}

func TestNormalizacionesDelCruce(t *testing.T) {
	if normalizarNombre("  Pérez-Gómez,  Ana María ") != normalizarNombre("ANA MARIA PEREZ GOMEZ") {
		t.Errorf("el nombre no se normalizó igual: %q", normalizarNombre("  Pérez-Gómez,  Ana María "))
	}
	if normalizarNombre("Ñandú D'Angelo") != normalizarNombre("DANGELO NANDU") {
		t.Errorf("ñ y apóstrofo: %q", normalizarNombre("Ñandú D'Angelo"))
	}
	if normalizarNombre("ANA PEREZ") == normalizarNombre("ANA MARIA PEREZ") {
		t.Errorf("un nombre con una palabra de menos no debe coincidir")
	}
	if normalizarNombre("  , ") != "" {
		t.Errorf("sin palabras debe quedar vacío")
	}
	if normalizarDocumento(" 00-1.234 ") != "1234" || normalizarDocumento("000") != "" {
		t.Errorf("documento: %q %q", normalizarDocumento(" 00-1.234 "), normalizarDocumento("000"))
	}
	for entrada, esperado := range map[interface{}]string{float64(1): "", float64(0): "", float64(1022334455): "1022334455", "5555": "5555", nil: "", "x": ""} {
		if got := documentoDeExamen(entrada); got != esperado {
			t.Errorf("documentoDeExamen(%v) = %q, esperado %q", entrada, got, esperado)
		}
	}
}
