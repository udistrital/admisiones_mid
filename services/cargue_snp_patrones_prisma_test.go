package services

// Casos FICTICIOS que imitan los patrones de los archivos de resultados de PRISMA (2016–2025): apellidos primero o
// nombres primero, dobles espacios, espacio al final, Ñ y tildes, TI de 11 dígitos, VG con CC y sin colegio, y
// población especial sin inglés. No hay ningún dato de una persona real.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var encabezadoPrisma = []string{"CODREGSNP", "NOMBRE", "TIPODOCIDE", "NODOCIDENT", "CODCOLEGIO", "NOMCIUDADCOLEGIO", "ACTA", "FECHAACTA",
	"PERPGLOB", "PERPGLOBPE", "GLOBAL", "PLC", "PMA", "PSC", "PCN", "PIN", "PERLC", "PERMA", "PERSC", "PERCN", "PERIN", "NLC", "NMA",
	"NSC", "NCN", "NIN", "IPEM", "PERPELC", "PERPEMA", "PERPESC", "PERPECN", "PERPEIN", "OBSERVACIONES"}

// filaPrisma arma una línea de 33 columnas como las del archivo. Por defecto: TI, colegio lleno, inglés y PERPGLOB llenos, sin IPEM.
func filaPrisma(linea int, snp, tipo, doc, nombre string) FilaCargueSnp {
	cols := make([]string, 33)
	cols[0], cols[1], cols[2], cols[3], cols[4] = snp, nombre, tipo, doc, "000000"
	cols[8], cols[10] = "88", "310"
	for i, a := range []string{"60", "70", "80", "90", "55"} {
		cols[11+i] = a
	}
	return FilaCargueSnp{Linea: linea, Columnas: cols}
}

func clasificarPrisma(t *testing.T, conEncabezado bool, filas ...FilaCargueSnp) ([]filaCargue, *acumulador) {
	t.Helper()
	var enc []string
	if conEncabezado {
		enc = encabezadoPrisma
	}
	cfg := configPrueba()
	idx, err := resolverIndices(enc, cfg)
	if err != nil {
		t.Fatal(err)
	}
	acc := &acumulador{reporte: ReporteCargueSnp{Conteos: map[string]int{}}}
	return clasificarFilasCargue(filas, idx, cfg, acc), acc
}

func TestPrismaDocumentosYPrefijosDeLosArchivos(t *testing.T) {
	// TI de 11 dígitos; VG con CC y sin colegio; AC con CC
	ti11 := filaPrisma(2, "AC986000000101", "TI", "98600000011", "ROJAS MUÑOZ JUAN CARLOS")
	vg := filaPrisma(3, "VG986000000102", "CC", "9860000012", "PRUEBA VALIDANTE")
	vg.Columnas[4] = "" // sin colegio
	cc := filaPrisma(4, "AC986000000103", "CC", "9860000013", "PRUEBA ADULTA")
	for _, conEncabezado := range []bool{true, false} {
		cand, acc := clasificarPrisma(t, conEncabezado, ti11, vg, cc)
		if len(cand) != 3 || len(acc.reporte.Detalle) != 0 {
			t.Fatalf("encabezado=%v: las tres debían pasar la lectura; candidatas %d, detalle %+v", conEncabezado, len(cand), acc.reporte.Detalle)
		}
		if cand[0].Documento != "98600000011" || cand[1].SnpClave != "VG986000000102" {
			t.Errorf("encabezado=%v: documento o SNP mal leídos: %+v", conEncabezado, cand[:2])
		}
	}
}

func TestPrismaPoblacionEspecialSinIngles(t *testing.T) {
	// sin PIN ni PERPGLOB y con IPEM: población especial (no es una fila inválida y no se calcula nota)
	especial := filaPrisma(2, "AC986000000201", "TI", "9860000021", "PRUEBA ESPECIAL")
	especial.Columnas[15], especial.Columnas[8], especial.Columnas[26] = "", "", "7"
	especial.Columnas[20], especial.Columnas[25], especial.Columnas[31] = "", "", "" // PERIN, NIN, PERPEIN vacíos como en el archivo
	// IPEM lleno pero con inglés y PERPGLOB: población especial que sí presentó inglés, fila normal
	conIngles := filaPrisma(3, "AC986000000202", "TI", "9860000022", "PRUEBA ESPECIAL CON INGLES")
	conIngles.Columnas[26] = "7"
	// sin inglés pero sin IPEM: no es población especial; sigue como candidata (el puntaje faltante lo resuelve el cruce)
	sinIpem := filaPrisma(4, "AC986000000203", "TI", "9860000023", "PRUEBA SIN IPEM")
	sinIpem.Columnas[15], sinIpem.Columnas[8] = "", ""
	// PIN vacío pero con PERPGLOB: tampoco
	soloPin := filaPrisma(5, "AC986000000204", "TI", "9860000024", "PRUEBA SOLO PIN")
	soloPin.Columnas[15], soloPin.Columnas[26] = "", "7"
	for _, conEncabezado := range []bool{true, false} {
		cand, acc := clasificarPrisma(t, conEncabezado, especial, conIngles, sinIpem, soloPin)
		if acc.reporte.Conteos[CatPoblacionEspecial] != 1 || acc.reporte.Conteos[CatFilaInvalida] != 0 || len(cand) != 3 {
			t.Fatalf("encabezado=%v: conteos %v, candidatas %d", conEncabezado, acc.reporte.Conteos, len(cand))
		}
		d := acc.reporte.Detalle[0]
		if d.Linea != 2 || d.Categoria != CatPoblacionEspecial || !strings.Contains(d.Motivo, "puntaje de inglés vacío, población especial") {
			t.Errorf("encabezado=%v: detalle inesperado: %+v", conEncabezado, d)
		}
	}
	// un archivo con encabezado que no trae IPEM ni PERPGLOB no detecta población especial (no hay con qué)
	cfg := configPrueba()
	idx, err := resolverIndices([]string{"CODREGSNP", "NODOCIDENT", "GLOBAL", "PLC", "PMA", "PSC", "PCN", "PIN", "OBSERVACIONES"}, cfg)
	if err != nil || idx.ipem != -1 || idx.perpglob != -1 {
		t.Errorf("sin las columnas no debe haber detección: %+v %v", idx, err)
	}
}

func TestCarguePoblacionEspecialNoEscribeNota(t *testing.T) {
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20}) // el programa pondera inglés
	f.terceros["9860000031"] = []int{1}
	f.terceros["9860000032"] = []int{2}
	f.inscripciones[1] = []inscripcionCargue{{11, 1, 10}}
	f.inscripciones[2] = []inscripcionCargue{{21, 2, 10}}
	f.fichas = []fichaCargue{{11, 1, 10, "AC986000000301", ""}, {21, 2, 10, "AC986000000302", ""}}
	especial := filaPrisma(2, "AC986000000301", "TI", "9860000031", "PRUEBA ESPECIAL")
	especial.Columnas[15], especial.Columnas[8], especial.Columnas[26] = "", "", "7"
	normal := filaPrisma(3, "AC986000000302", "TI", "9860000032", "PRUEBA NORMAL")
	cuerpo := SolicitudCargueSnp{PeriodoId: 79, Encabezado: encabezadoPrisma, Filas: []FilaCargueSnp{especial, normal}}
	r := ejecutarSolicitud(t, f, cuerpo)
	if r.Conteos[CatPoblacionEspecial] != 1 || r.Conteos[CatGuardada] != 1 || r.Conteos[CatFilaInvalida] != 0 {
		t.Fatalf("conteos inesperados: %v", r.Conteos)
	}
	if len(f.creados[11]) != 0 {
		t.Errorf("la población especial no debe escribir nota: %v", f.creados[11])
	}
	if len(f.creados[21]) != 1 {
		t.Errorf("la fila normal debía escribirse")
	}
}

func TestPrismaNombresEnLosOrdenesYFormasDeLosArchivos(t *testing.T) {
	base := normalizarNombre("Juan Carlos Rojas Muñoz")
	casos := map[string]string{
		"apellidos primero (2016-2020)": "ROJAS MUÑOZ JUAN CARLOS",
		"nombres primero (desde 2021)":  "JUAN CARLOS ROJAS MUÑOZ",
		"dobles espacios":               "JUAN  CARLOS   ROJAS  MUÑOZ",
		"espacio al final":              "JUAN CARLOS ROJAS MUÑOZ ",
		"espacio al inicio y al final":  "  ROJAS MUÑOZ  JUAN CARLOS  ",
		"minúsculas y sin Ñ":            "juan carlos rojas munoz",
	}
	for nombre, v := range casos {
		if got := normalizarNombre(v); got != base {
			t.Errorf("%s: %q no coincide con la base %q", nombre, got, base)
		}
	}
	// Ñ y tildes en ambos lados
	if normalizarNombre("NÚÑEZ ÁNGEL JOSÉ  ") != normalizarNombre("José Ángel Núñez") || normalizarNombre("NUÑEZ") != normalizarNombre("NUNEZ") {
		t.Errorf("Ñ y tildes: %q vs %q", normalizarNombre("NÚÑEZ ÁNGEL JOSÉ  "), normalizarNombre("José Ángel Núñez"))
	}
	// no debe confundir personas distintas
	if normalizarNombre("ROJAS MUÑOZ JUAN") == normalizarNombre("ROJAS MUÑOZ JUAN CARLOS") {
		t.Error("un nombre de menos no es el mismo nombre")
	}
}

func TestPrismaIdentificaPorSnpYNombreEnCadaPatron(t *testing.T) {
	nombresFichero := []string{
		"ROJAS MUÑOZ JUAN CARLOS",     // apellidos primero
		"JUAN CARLOS ROJAS MUÑOZ",     // nombres primero
		"JUAN  CARLOS  ROJAS   MUÑOZ", // dobles espacios
		"JUAN CARLOS ROJAS MUÑOZ ",    // espacio al final
		"NÚÑEZ ÁNGEL JOSÉ",            // tildes y Ñ (la base trae la misma persona escrita distinto)
	}
	nombreBase := []string{"Juan Carlos Rojas Muñoz", "Rojas Muñoz Juan Carlos", "Juan Carlos Rojas Muñoz", "Juan Carlos Rojas Muñoz", "José Ángel Núñez"}
	f := nuevoFalso()
	f.configs[10] = configuracion(1000, 100, [5]float64{20, 20, 20, 20, 20})
	f.nombres = map[int]string{}
	var filas []FilaCargueSnp
	for i := range nombresFichero {
		persona, insc := i+1, 100+i
		snp := "AC98600000040" + string(rune('1'+i))
		f.inscripciones[persona] = []inscripcionCargue{{insc, persona, 10}}
		f.fichas = append(f.fichas, fichaCargue{insc, persona, 10, snp, "5555"}) // documento del examen distinto del que trae el archivo
		f.nombres[persona] = nombreBase[i]
		f.docs[persona] = []string{"9860000041"}
		filas = append(filas, filaPrisma(i+2, snp, "TI", "7777000"+string(rune('1'+i)), nombresFichero[i]))
	}
	r := ejecutarSolicitud(t, f, SolicitudCargueSnp{PeriodoId: 79, Encabezado: encabezadoPrisma, Filas: filas})
	if r.Conteos[CatGuardada] != len(nombresFichero) || r.Conteos[CatPendienteSeparacion] != 0 {
		t.Fatalf("todas debían identificarse por SNP y nombre: %v", r.Conteos)
	}
	for i := range nombresFichero {
		if len(f.creados[100+i]) != 1 {
			t.Errorf("patrón %d (%q): sin escritura", i, nombresFichero[i])
		}
	}
}

// ejecutarSolicitud como ejecutar, pero con la solicitud completa (para pasar el encabezado).
func ejecutarSolicitud(t *testing.T, f *falsoCargue, sol SolicitudCargueSnp) ReporteCargueSnp {
	t.Helper()
	cuerpo, _ := json.Marshal(sol)
	resp := procesarCargueSnp(cuerpo, configPrueba(), f, time.Now())
	if !resp.Success {
		t.Fatalf("respuesta sin éxito: %v %v", resp.Status, resp.Message)
	}
	return resp.Data.(ReporteCargueSnp)
}
