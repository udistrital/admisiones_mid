package services

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astaxie/beego"
	"github.com/udistrital/utils_oas/request"
	"github.com/xuri/excelize/v2"
)

const plantillaInscripcionEvaluacion = "static/templates/ListadoInscripcionEvaluacion.xlsx"

type areaReporte struct {
	Id          string
	Nombre      string
	Abreviacion string
}

// criterioReporte es un criterio activo del programa y periodo. Sin áreas lleva un único puntaje.
type criterioReporte struct {
	RequisitoProgramaId string
	Nombre              string
	Porcentaje          string
	Areas               []areaReporte
}

type filaReporte struct {
	TipoDocumento, Documento, Nombre, TipoInscripcion interface{}
	Detalles                                          []map[string]interface{} // los vigentes, uno por criterio
}

func armarCriterioReporte(requisito map[string]interface{}) (criterioReporte, error) {
	criterio, _ := requisito["RequisitoId"].(map[string]interface{})
	var subcriterios []map[string]interface{}
	err := request.GetJson(beego.AppConfig.String("EvaluacionInscripcionService")+"requisito?limit=0&query=RequisitoPadreId:"+texto(criterio["Id"]), &subcriterios)
	if err != nil {
		return criterioReporte{}, err
	}
	return criterioDeReporte(requisito, subcriterios), nil
}

// criterioDeReporte toma las áreas configuradas para el programa. El nombre de cada área es el que traiga la
// configuración, el del subcriterio en el catálogo o la abreviación, en ese orden.
func criterioDeReporte(requisito map[string]interface{}, subcriterios []map[string]interface{}) criterioReporte {
	datos, _ := requisito["RequisitoId"].(map[string]interface{})
	criterio := criterioReporte{
		RequisitoProgramaId: texto(requisito["Id"]),
		Nombre:              texto(datos["Nombre"]),
		Porcentaje:          texto(requisito["PorcentajeGeneral"]),
	}

	nombres := map[string]string{}
	for _, subcriterio := range subcriterios {
		nombres[texto(subcriterio["Id"])] = texto(subcriterio["Nombre"])
	}

	var especifico map[string]interface{}
	crudo, _ := requisito["PorcentajeEspecifico"].(string)
	// sin configuración legible el criterio sale con un único puntaje
	_ = json.Unmarshal([]byte(crudo), &especifico)
	areas, _ := especifico["areas"].([]interface{})
	for _, area := range areas {
		a, _ := area.(map[string]interface{})
		abreviacion := texto(a["Abreviación"])
		if abreviacion == "" {
			abreviacion = texto(a["Abreviacion"])
		}
		nombre := texto(a["Nombre"])
		if nombre == "" {
			nombre = nombres[texto(a["Id"])]
		}
		if nombre == "" {
			nombre = abreviacion
		}
		if nombre != "" {
			criterio.Areas = append(criterio.Areas, areaReporte{Id: texto(a["Id"]), Nombre: nombre, Abreviacion: abreviacion})
		}
	}
	return criterio
}

func texto(valor interface{}) string {
	switch v := valor.(type) {
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", v))
	}
}

// numero devuelve el valor como número si lo es; vacío si no hay nada
func numero(valor interface{}) interface{} {
	t := texto(valor)
	if t == "" {
		return nil
	}
	if n, err := strconv.ParseFloat(t, 64); err == nil {
		return n
	}
	return t
}

// puntajeDeArea busca el área en el detalle por Id, por título o como clave, que son las formas en que se ha guardado
func puntajeDeArea(entradas []map[string]interface{}, area areaReporte) interface{} {
	for _, entrada := range entradas {
		titulo := texto(entrada["Titulo"])
		if (area.Id != "" && texto(entrada["Id"]) == area.Id) ||
			(titulo != "" && (strings.EqualFold(titulo, area.Nombre) || strings.EqualFold(titulo, area.Abreviacion))) {
			return numero(entrada["Puntaje"])
		}
	}
	for _, entrada := range entradas {
		for _, clave := range []string{area.Nombre, area.Abreviacion} {
			if valor, ok := entrada[clave]; ok && clave != "" {
				return numero(valor)
			}
		}
	}
	return nil
}

// notasDelCriterio devuelve los puntajes (uno por área, o uno solo) y la nota ponderada; nil es celda vacía
func notasDelCriterio(criterio criterioReporte, detalles []map[string]interface{}) (puntajes []interface{}, nota interface{}) {
	puntajes = make([]interface{}, len(criterio.Areas))
	if len(criterio.Areas) == 0 {
		puntajes = make([]interface{}, 1)
	}
	for _, detalle := range detalles {
		rpa, _ := detalle["RequisitoProgramaAcademicoId"].(map[string]interface{})
		if texto(rpa["Id"]) != criterio.RequisitoProgramaId {
			continue
		}
		var calificacion struct {
			Areas []map[string]interface{} `json:"areas"`
		}
		crudo, _ := detalle["DetalleCalificacion"].(string)
		_ = json.Unmarshal([]byte(crudo), &calificacion)

		hayPuntaje := false
		for i := range puntajes {
			if len(criterio.Areas) > 0 {
				puntajes[i] = puntajeDeArea(calificacion.Areas, criterio.Areas[i])
			} else {
				for _, entrada := range calificacion.Areas {
					if valor := numero(entrada["Puntaje"]); valor != nil {
						puntajes[i] = valor
						break
					}
				}
			}
			hayPuntaje = hayPuntaje || puntajes[i] != nil
		}
		// una nota en cero sin ningún puntaje es un registro vacío, no una calificación
		nota = numero(detalle["NotaRequisito"])
		if n, ok := nota.(float64); ok && n == 0 && !hayPuntaje {
			nota = nil
		}
		break
	}
	return puntajes, nota
}

func estiloBorde() []excelize.Border {
	var bordes []excelize.Border
	for _, lado := range []string{"left", "right", "top", "bottom"} {
		bordes = append(bordes, excelize.Border{Type: lado, Color: "#000000", Style: 1})
	}
	return bordes
}

func estiloEncabezado() *excelize.Style {
	return &excelize.Style{
		Border:    estiloBorde(),
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#A9A9A9"}, Pattern: 1},
		Font:      &excelize.Font{Family: "Calibri", Size: 11, Bold: true, Color: "#000000"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	}
}

// excelInscripcionEvaluacion llena la plantilla: en la fila 7 cada criterio, en la 8 sus áreas (o "Puntaje") y la
// nota ponderada, y desde la 9 una fila por inscripción. Devuelve el archivo en base64.
func excelInscripcionEvaluacion(filas []filaReporte, criterios []criterioReporte, subtitulo string) (string, error) {
	const hoja = "Hoja1"
	file, err := excelize.OpenFile(plantillaInscripcionEvaluacion)
	if err != nil {
		return "", err
	}
	defer file.Close()

	var errores []error
	anotar := func(err error) {
		if err != nil {
			errores = append(errores, err)
		}
	}
	celda := func(col, fila int) string {
		nombre, err := excelize.CoordinatesToCellName(col, fila)
		anotar(err)
		return nombre
	}
	estilo := func(s *excelize.Style) int {
		id, err := file.NewStyle(s)
		anotar(err)
		return id
	}
	encabezado := estilo(estiloEncabezado())
	dato := estilo(&excelize.Style{Border: estiloBorde(), Alignment: &excelize.Alignment{Vertical: "center"}})
	titulo := estilo(&excelize.Style{Border: estiloBorde(), Font: &excelize.Font{Family: "Calibri", Size: 12, Bold: true},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}})

	const primeraColumnaCriterios = 6
	ultimaColumna := primeraColumnaCriterios - 1
	for _, criterio := range criterios {
		ultimaColumna += len(criterio.Areas) + 1
		if len(criterio.Areas) == 0 {
			ultimaColumna++
		}
	}
	ultimaFila := 8 + len(filas)

	// se limpia el formato que trae la plantilla: sus columnas y filas no coinciden con las del reporte
	anotar(file.UnmergeCell(hoja, "B6", "J6"))
	limpiarHasta := ultimaColumna
	if limpiarHasta < 10 {
		limpiarHasta = 10
	}
	for fila := 1; fila <= 17 || fila <= ultimaFila; fila++ {
		for col := 2; col <= limpiarHasta; col++ {
			anotar(file.SetCellValue(hoja, celda(col, fila), nil))
			anotar(file.SetCellStyle(hoja, celda(col, fila), celda(col, fila), 0))
		}
	}
	anotar(file.SetCellValue(hoja, "A6", nil))
	anotar(file.SetCellValue(hoja, "A7", nil))

	anotar(file.SetCellValue(hoja, "B1", "UNIVERSIDAD DISTRITAL FRANCISCO JOSÉ DE CALDAS\nREPORTE DE INSCRIPCIÓN Y EVALUACIÓN\n"+subtitulo))
	anotar(file.MergeCell(hoja, "B1", celda(ultimaColumna, 5)))
	anotar(file.SetCellStyle(hoja, "B1", celda(ultimaColumna, 5), titulo))
	anotar(file.MergeCell(hoja, "A6", celda(ultimaColumna, 6)))
	anotar(file.SetCellStyle(hoja, "A6", celda(ultimaColumna, 6), encabezado))
	anotar(file.SetCellStyle(hoja, "A7", celda(ultimaColumna, 8), encabezado))

	anchos := make([]float64, ultimaColumna+1)
	ajustar := func(col int, valor interface{}) {
		if largo := float64(utf8.RuneCountInString(texto(valor)))*1.1 + 3; largo > anchos[col] {
			anchos[col] = largo
		}
	}

	for i, nombre := range []string{"#", "Tipo Documento", "Número Documento", "Nombre", "Tipo Inscripción"} {
		anotar(file.SetCellValue(hoja, celda(i+1, 7), nombre))
		anotar(file.MergeCell(hoja, celda(i+1, 7), celda(i+1, 8)))
		ajustar(i+1, nombre)
	}

	col := primeraColumnaCriterios
	for _, criterio := range criterios {
		var subtitulos []string
		for _, area := range criterio.Areas {
			subtitulos = append(subtitulos, area.Nombre)
		}
		if len(subtitulos) == 0 {
			subtitulos = []string{"Puntaje"}
		}
		subtitulos = append(subtitulos, "Nota ponderada")

		nombre := fmt.Sprintf("%s (%s %%)", criterio.Nombre, criterio.Porcentaje)
		anotar(file.SetCellValue(hoja, celda(col, 7), nombre))
		anotar(file.MergeCell(hoja, celda(col, 7), celda(col+len(subtitulos)-1, 7)))
		minimo := float64(utf8.RuneCountInString(nombre)+3) / float64(len(subtitulos))
		for i, sub := range subtitulos {
			anotar(file.SetCellValue(hoja, celda(col+i, 8), sub))
			ajustar(col+i, sub)
			if anchos[col+i] < minimo {
				anchos[col+i] = minimo
			}
		}
		col += len(subtitulos)
	}

	for n, f := range filas {
		fila := 9 + n
		valores := []interface{}{n + 1, f.TipoDocumento, f.Documento, f.Nombre, f.TipoInscripcion}
		for _, criterio := range criterios {
			puntajes, nota := notasDelCriterio(criterio, f.Detalles)
			valores = append(append(valores, puntajes...), nota)
		}
		for i, valor := range valores {
			anotar(file.SetCellValue(hoja, celda(i+1, fila), valor))
			ajustar(i+1, valor)
		}
		anotar(file.SetCellStyle(hoja, celda(1, fila), celda(ultimaColumna, fila), dato))
	}

	for c := 2; c <= ultimaColumna; c++ {
		nombre, err := excelize.ColumnNumberToName(c)
		anotar(err)
		ancho := anchos[c]
		if ancho < 10 {
			ancho = 10
		}
		anotar(file.SetColWidth(hoja, nombre, nombre, ancho))
	}
	anotar(file.SetRowHeight(hoja, 7, 20))
	anotar(file.SetRowHeight(hoja, 8, 20))

	anotar(file.SetSheetDimension(hoja, "A1:"+celda(ultimaColumna, ultimaFila)))
	horizontal, unaPagina, sinLimite := "landscape", 1, 0
	ajustarAPagina := true
	anotar(file.SetPageLayout(hoja, &excelize.PageLayoutOptions{Orientation: &horizontal, FitToWidth: &unaPagina, FitToHeight: &sinLimite}))
	anotar(file.SetSheetProps(hoja, &excelize.SheetPropsOptions{FitToPage: &ajustarAPagina}))

	if len(errores) > 0 {
		return "", errores[0]
	}
	buffer, err := file.WriteToBuffer()
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buffer.Bytes()), nil
}
