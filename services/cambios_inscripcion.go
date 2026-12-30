package services

// Consultas en bloque y cambios por persona sobre las inscripciones de un programa y periodo — issue #398.
// Las lecturas van en bloque; por persona solo hay el GET y el PUT de quien cambia, con pocos en paralelo. Lo escrito
// se comprueba con una sola consulta al final.

import (
	"fmt"
	"sync"

	"github.com/astaxie/beego/logs"
)

const (
	trabajadoresCambio  = 4
	tamanoBloquePersona = 100 // para que la consulta a terceros no crezca sin límite
)

type resultadoCambio int

const (
	cambioHecho    resultadoCambio = iota
	cambioOmitido                  // ya no correspondía cambiarla
	cambioFallido                  // no se pudo leer o guardar
	cambioDudoso                   // se envió, pero no se pudo comprobar
	cambioAlteroDe                 // quedó el cambio, pero también cambió el tipo de cupo
)

// planCambio dice qué campos cambiar de la inscripción recién leída y cómo saber que quedaron. ok=false: no tocarla.
type planCambio func(id int, antes map[string]interface{}) (campos map[string]interface{}, quedo func(map[string]interface{}) bool, ok bool)

type escrituraInscripciones interface {
	Inscripcion(id int) (map[string]interface{}, error)
	GuardarInscripcion(id int, cuerpo map[string]interface{}) error
	InscripcionesPrograma(periodo, programa int) ([]map[string]interface{}, error)
}

// cambiarInscripciones aplica el plan a cada inscripción. Un fallo en una no detiene a las demás y repetirlo completa
// lo que haya faltado, porque cada una se relee antes de escribir.
func cambiarInscripciones(periodo, programa int, ids []int, cli escrituraInscripciones, plan planCambio) []resultadoCambio {
	res := make([]resultadoCambio, len(ids))
	cupos := make([]string, len(ids))
	quedaron := make([]func(map[string]interface{}) bool, len(ids))

	cola := make(chan int)
	var wg sync.WaitGroup
	for t := 0; t < trabajadoresCambio; t++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range cola {
				antes, err := cli.Inscripcion(ids[i])
				if err != nil {
					logs.Error("no se pudo leer la inscripción", ids[i], err)
					res[i] = cambioFallido
					continue
				}
				campos, quedo, ok := plan(ids[i], antes)
				if !ok {
					res[i] = cambioOmitido
					continue
				}
				cuerpo := map[string]interface{}{}
				for k, v := range antes {
					cuerpo[k] = v
				}
				for k, v := range campos {
					cuerpo[k] = v
				}
				cupos[i], quedaron[i] = fmt.Sprint(antes["TipoCupo"]), quedo
				if err := cli.GuardarInscripcion(ids[i], cuerpo); err != nil {
					logs.Error("no se pudo guardar la inscripción", ids[i], err)
					res[i] = cambioFallido // si aun así quedó guardada, la comprobación lo corrige
				}
			}
		}()
	}
	for i := range ids {
		cola <- i
	}
	close(cola)
	wg.Wait()

	escritas := false
	for _, q := range quedaron {
		escritas = escritas || q != nil
	}
	if !escritas {
		return res
	}
	guardadas, err := cli.InscripcionesPrograma(periodo, programa)
	if err != nil {
		logs.Error("no se pudo comprobar lo guardado", err)
	}
	porId := map[int]map[string]interface{}{}
	for _, g := range guardadas {
		if id, ok := entero(g["Id"]); ok {
			porId[id] = g
		}
	}
	for i, quedo := range quedaron {
		if quedo == nil {
			continue
		}
		g := porId[ids[i]]
		switch {
		case g == nil:
			if res[i] == cambioHecho {
				res[i] = cambioDudoso
			}
		case !quedo(g):
			res[i] = cambioFallido
		case fmt.Sprint(g["TipoCupo"]) != cupos[i]:
			logs.Error("la inscripción cambió de tipo de cupo al guardar", ids[i], cupos[i], g["TipoCupo"])
			res[i] = cambioAlteroDe
		default:
			res[i] = cambioHecho
		}
	}
	return res
}

type consultaPersonas interface {
	Personas(ids []int) (map[int]personaListado, error)
}

// personasPorBloques consulta los nombres de muchas personas en varias peticiones.
func personasPorBloques(cli consultaPersonas, ids []int) (map[int]personaListado, error) {
	res := map[int]personaListado{}
	for i := 0; i < len(ids); i += tamanoBloquePersona {
		fin := i + tamanoBloquePersona
		if fin > len(ids) {
			fin = len(ids)
		}
		bloque, err := cli.Personas(ids[i:fin])
		if err != nil {
			return res, err
		}
		for k, v := range bloque {
			res[k] = v
		}
	}
	return res, nil
}
