package services

import (
	"encoding/json"
	"testing"
)

func TestFaltanPorcentajesSubcriterios(t *testing.T) {
	sinSubcriterios := []map[string]interface{}{{}}
	uno := []map[string]interface{}{{"Id": 53.0}}
	varios := []map[string]interface{}{{"Id": 12.0}, {"Id": 13.0}}
	casos := []struct {
		nombre       string
		subcriterios []map[string]interface{}
		porcentaje   string
		faltan       bool
	}{
		{"sin subcriterios", sinSubcriterios, `{}`, false},
		{"un solo subcriterio", uno, `{}`, false},
		{"varios sin configurar", varios, `{}`, true},
		{"varios con solo la vigencia", varios, `{"vigencia":5}`, true},
		{"áreas vacías", varios, `{"areas":[{}]}`, true},
		{"todas en cero", varios, `{"areas":[{"Id":12,"Porcentaje":0}]}`, true},
		{"con porcentajes", varios, `{"areas":[{},{"Id":12,"Porcentaje":100}]}`, false},
		{"porcentaje como texto", varios, `{"areas":[{"Id":12,"Porcentaje":"50"}]}`, false},
	}
	for _, caso := range casos {
		var porcentaje map[string]interface{}
		if err := json.Unmarshal([]byte(caso.porcentaje), &porcentaje); err != nil {
			t.Fatal(err)
		}
		if obtenido := faltanPorcentajesSubcriterios(caso.subcriterios, porcentaje); obtenido != caso.faltan {
			t.Errorf("%s: se esperaba %v y se obtuvo %v", caso.nombre, caso.faltan, obtenido)
		}
	}
}
