package services

import (
	"fmt"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

// mmPorCaracter es el factor de ancho (WFx) con el que se convierte el listado a PDF.
const mmPorCaracter = 2.02

// prepararListadoParaPdf deja la hoja de un listado (admitidos u oficializados) como la entiende el conversor a PDF: los encabezados con
// colores RGB (los colores de tema de la plantilla salen negro sobre negro) y las columnas anchas según su contenido.
// Devuelve el ancho de página, en milímetros, que necesita la tabla.
func prepararListadoParaPdf(file *excelize.File, hoja string, ultimaFila int) (float64, error) {
	encabezado, err := file.NewStyle(estiloEncabezado())
	if err != nil {
		return 0, err
	}
	for _, rango := range [][2]string{{"A6", "J6"}, {"A7", "J7"}} {
		if err := file.SetCellStyle(hoja, rango[0], rango[1], encabezado); err != nil {
			return 0, err
		}
	}

	total := 0.0
	for col := 1; col <= 10; col++ {
		nombre, err := excelize.ColumnNumberToName(col)
		if err != nil {
			return 0, err
		}
		ancho := 18.0 // la columna A lleva el escudo
		if col > 1 {
			ancho = 12
			for fila := 7; fila <= ultimaFila; fila++ {
				valor, err := file.GetCellValue(hoja, fmt.Sprintf("%s%d", nombre, fila))
				if err != nil {
					return 0, err
				}
				if largo := float64(utf8.RuneCountInString(valor)) + 3; largo > ancho {
					ancho = largo
				}
			}
		}
		if err := file.SetColWidth(hoja, nombre, nombre, ancho); err != nil {
			return 0, err
		}
		total += ancho
	}

	margenes, err := file.GetPageMargins(hoja)
	if err != nil {
		return 0, err
	}
	milimetros := total * mmPorCaracter
	if margenes.Left != nil && margenes.Right != nil {
		milimetros += (*margenes.Left + *margenes.Right) * 25.4
	}
	return milimetros, nil
}
