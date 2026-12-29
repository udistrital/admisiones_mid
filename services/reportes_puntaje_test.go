package services

import "testing"

func TestPuntajeGlobal(t *testing.T) {
	casos := []struct {
		nombre   string
		detalle  map[string]interface{}
		esperado interface{}
	}{
		{"minúscula en texto", map[string]interface{}{"global": "350"}, "350"},
		{"minúscula en número", map[string]interface{}{"global": float64(350)}, float64(350)},
		{"mayúscula en texto", map[string]interface{}{"GLOBAL": "280"}, "280"},
		{"mayúscula en número", map[string]interface{}{"GLOBAL": float64(0)}, float64(0)},
		{"global nulo y GLOBAL con valor", map[string]interface{}{"global": nil, "GLOBAL": "280"}, "280"},
		{"sin puntaje global", map[string]interface{}{"areas": nil}, nil},
	}
	for _, caso := range casos {
		if obtenido := puntajeGlobal(caso.detalle); obtenido != caso.esperado {
			t.Errorf("%s: se esperaba %v y se obtuvo %v", caso.nombre, caso.esperado, obtenido)
		}
	}
}
