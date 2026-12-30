package controllers

import (
	"fmt"

	"github.com/astaxie/beego"
	"github.com/udistrital/admisiones_mid/services"
	"github.com/udistrital/utils_oas/errorhandler"
	"github.com/udistrital/utils_oas/requestresponse"
)

// AdmisionController ...
type AdmisionController struct {
	beego.Controller
}

// URLMapping ...
func (c *AdmisionController) URLMapping() {
	c.Mapping("PostCriterioIcfes", c.PostCriterioIcfes)
	c.Mapping("GetPuntajeTotalByPeriodoByProyecto", c.GetPuntajeTotalByPeriodoByProyecto)
	c.Mapping("PostCuposAdmision", c.PostCuposAdmision)
	c.Mapping("CambioEstadoAspiranteByPeriodoByProyecto", c.CambioEstadoAspiranteByPeriodoByProyecto)
	c.Mapping("GetAspirantesByPeriodoByProyecto", c.GetAspirantesByPeriodoByProyecto)
	c.Mapping("SoporteConfiguracion", c.SoporteConfiguracion)
	c.Mapping("PostEvaluacionAspirantes", c.PostEvaluacionAspirantes)
	c.Mapping("PostCargueSnp", c.PostCargueSnp)
	c.Mapping("GetEvaluacionAspirantes", c.GetEvaluacionAspirantes)
	c.Mapping("PutNotaFinalAspirantes", c.PutNotaFinalAspirantes)
	c.Mapping("CriteriosSubcriterios", c.CriteriosSubcriterios)
	c.Mapping("GetListaAspirantesPor", c.GetListaAspirantesPor)
	c.Mapping("GetListaAspirantesPorProyectosActivos", c.GetListaAspirantesDeProyectosActivos)
	c.Mapping("GetDependenciaPorVinculacionTercero", c.GetDependenciaPorVinculacionTercero)
	c.Mapping("GetFacultadAspirantesInscritos", c.GetFacultadAspirantesInscritos)
	c.Mapping("GetAcademicoAspirantesInscritos", c.GetAcademicoAspirantesInscritos)
	c.Mapping("GetEvaluarAspirantesPregrado", c.GetEvaluarAspirantesPregrado)
	c.Mapping("PutAspirantePuntajeMinimo", c.PutAspirantePuntajeMinimo)
	c.Mapping("ListadoOficializados", c.ListadoOficializados)
	c.Mapping("ListadoAdmitidos", c.ListadoAdmitidos)
	c.Mapping("GetAspirantesConEvaluacion", c.GetAspirantesConEvaluacion)
	c.Mapping("GetlistadoGeneralPregrado", c.GetlistadoGeneralPregrado)
	c.Mapping("GetSuite", c.GetSuite)
	c.Mapping("PostSuite", c.PostSuite)
	c.Mapping("GetSuitePorId", c.GetSuitePorId)
	c.Mapping("PutSuitePorId", c.PutSuitePorId)
}

// PutNotaFinalAspirantes ...
// @Title PutNotaFinalAspirantes
// @Description Se calcula la nota final de cada aspirante
// @Param   body        body    {}  true        "body Calcular nota final content"
// @Success 200 {}
// @Failure 403 body is empty
// @router /calcular_nota [put]
func (c *AdmisionController) PutNotaFinalAspirantes() {
	defer errorhandler.HandlePanic(&c.Controller)
	data := c.Ctx.Input.RequestBody

	respuesta := services.CalcularPuntajeFinalDeAspirantes(data)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// PutAspirantePuntajeMinimo ...
// @Title PutAspirantePuntajeMinimo
// @Description Filtro de puntaje mínimo de pregrado. Sin "aplicar" devuelve la vista previa sin escribir; con "aplicar" pasa a No admitido a los inscritos de la vista previa cuyo puntaje global sea menor que el mínimo del criterio del examen de Estado.
// @Param   body        body    {}  true        "body actualizar aspirantes"
// @Success 200 {}
// @Failure 403 body is empty
// @router /puntaje-minimo [put]
func (c *AdmisionController) PutAspirantePuntajeMinimo() {
	defer errorhandler.HandlePanic(&c.Controller)
	data := c.Ctx.Input.RequestBody

	respuesta := services.PutAspirantePuntajeMinimo(data)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// GetEvaluacionAspirantes ...
// @Title GetEvaluacionAspirantes
// @Description Consultar la evaluacion de los aspirantes de acuerdo a los criterios
// @Param	id_requisito	path	int	true	"Id del requisito"
// @Param	id_periodo	path	int	true	"Id del periodo"
// @Param	id_programa	path	int	true	"Id del programa academico"
// @Success 200 {}
// @Failure 403 body is empty
// @router /evaluacion/:id_programa/:id_periodo/:id_requisito [get]
func (c *AdmisionController) GetEvaluacionAspirantes() {
	defer errorhandler.HandlePanic(&c.Controller)

	id_periodo := c.Ctx.Input.Param(":id_periodo")
	id_programa := c.Ctx.Input.Param(":id_programa")
	id_requisito := c.Ctx.Input.Param(":id_requisito")

	respuesta := services.IterarEvaluacion(id_periodo, id_programa, id_requisito)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// PostEvaluacionAspirantes ...
// @Title PostEvaluacionAspirantes
// @Description Agregar la evaluacion de los aspirantes de acuerdo a los criterios
// @Param   body        body    {}  true        "body Agregar evaluacion aspirantes content"
// @Success 200 {}
// @Failure 403 body is empty
// @router /evaluacion [post]
func (c *AdmisionController) PostEvaluacionAspirantes() {
	defer errorhandler.HandlePanic(&c.Controller)

	data := c.Ctx.Input.RequestBody

	respuesta := services.RegistrarEvaluaciones(data)
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// PostCargueSnp ...
// @Title PostCargueSnp
// @Description Carga un bloque de filas del archivo de PRISMA (SNP). Cada fila se cruza por documento; si no aparece y el SNP coincide con una ficha, se identifica por el documento del examen guardado en la ficha o, si no, por el nombre, y se deja en pendiente de separación si ninguno coincide. Se escribe en cada inscripción de pregrado de la persona en el periodo con la ponderación de su programa. Devuelve el reporte por categorías y el detalle de las filas no guardadas.
// @Param   body        body    {}  true        "PeriodoId, Encabezado (opcional) y Filas [{Linea, Columnas}]"
// @Success 200 {}
// @Failure 400 body is empty o inválido
// @Failure 502 un servicio consultado no respondió
// @router /cargue-snp [post]
func (c *AdmisionController) PostCargueSnp() {
	defer errorhandler.HandlePanic(&c.Controller)

	respuesta := services.RegistrarCargueSnp(c.Ctx.Input.RequestBody)
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// GetListadoSnpPregrado ...
// @Title GetListadoSnpPregrado
// @Description Lista, paginado, a los aspirantes de pregrado del periodo con ficha activa del examen de Estado (SNP), de cualquier estado de inscripción. Facultad y programa son solo filtros. Devuelve los contadores con y sin ficha y verifica el pago del recibo únicamente de las filas de la página (Pago, Pendiente pago, Vencido, Sin recibo, Recibo no encontrado o Sin verificar; lo que no responde dentro del presupuesto de la página queda Sin verificar).
// @Param	periodo		query 	int	true	"Id del periodo"
// @Param	programa	query 	int	false	"Id del programa (tiene prioridad sobre la facultad)"
// @Param	facultad	query 	int	false	"Id de la facultad"
// @Param	limite		query 	int	false	"Filas por página (por defecto 25, máximo 100)"
// @Param	desplazamiento	query 	int	false	"Filas que se saltan"
// @Param	busqueda	query 	string	false	"Texto a buscar dentro del periodo (y del filtro): SNP, documento del examen, documento actual o nombre de la persona; con él el listado son solo las coincidencias"
// @Success 200 {}
// @Failure 400 parámetros inválidos
// @Failure 502 un servicio consultado no respondió
// @router /listado-snp-pregrado [get]
func (c *AdmisionController) GetListadoSnpPregrado() {
	defer errorhandler.HandlePanic(&c.Controller)

	periodo, errPeriodo := c.GetInt("periodo")
	programa, errPrograma := c.GetInt("programa", 0)
	facultad, errFacultad := c.GetInt("facultad", 0)
	limite, errLimite := c.GetInt("limite", 0)
	desplazamiento, errDesp := c.GetInt("desplazamiento", 0)
	busqueda := c.GetString("busqueda")

	if errPeriodo != nil || errPrograma != nil || errFacultad != nil || errLimite != nil || errDesp != nil {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "invalid params")
	} else {
		respuesta := services.ConsultarListadoSnpPregrado(periodo, programa, facultad, limite, desplazamiento, busqueda, c.Ctx.Input.Header("Authorization"))
		c.Ctx.Output.SetStatus(respuesta.Status)
		c.Data["json"] = respuesta
	}
	c.ServeJSON()
}

// GetDescargaSnpPregrado ...
// @Title GetDescargaSnpPregrado
// @Description Devuelve un bloque de las fichas activas de SNP de pregrado de todo el periodo y de toda la universidad (sin filtrar por facultad ni programa) con el estado real de su recibo, para armar el archivo de descarga. Las filas que el presupuesto de tiempo de la llamada no alcanza a verificar no se devuelven: Siguiente indica desde dónde pedir el resto.
// @Param	periodo		query 	int	true	"Id del periodo"
// @Param	desplazamiento	query 	int	false	"Filas que se saltan (por defecto 0)"
// @Param	limite		query 	int	false	"Filas por bloque (por defecto 100, máximo 200)"
// @Success 200 {}
// @Failure 400 parámetros inválidos
// @Failure 502 un servicio consultado no respondió
// @router /descarga-snp-pregrado [get]
func (c *AdmisionController) GetDescargaSnpPregrado() {
	defer errorhandler.HandlePanic(&c.Controller)

	periodo, errPeriodo := c.GetInt("periodo")
	desplazamiento, errDesp := c.GetInt("desplazamiento", 0)
	limite, errLimite := c.GetInt("limite", 0)

	if errPeriodo != nil || errDesp != nil || errLimite != nil {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "invalid params")
	} else {
		respuesta := services.ConsultarDescargaSnpPregrado(periodo, desplazamiento, limite, c.Ctx.Input.Header("Authorization"))
		c.Ctx.Output.SetStatus(respuesta.Status)
		c.Data["json"] = respuesta
	}
	c.ServeJSON()
}

// PostCriterioIcfes ...
// @Title PostCriterioIcfes
// @Description Agregar CriterioIcfes
// @Param   body        body    {}  true        "body Agregar CriterioIcfes content"
// @Success 200 {}
// @Failure 403 body is empty
// @router / [post]
func (c *AdmisionController) PostCriterioIcfes() {
	defer errorhandler.HandlePanic(&c.Controller)

	data := c.Ctx.Input.RequestBody

	respuesta := services.CriteriosIcfesPost(data)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// ConsultarPuntajeTotalByPeriodoByProyecto ...
// @Title GetPuntajeTotalByPeriodoByProyecto
// @Description get PuntajeTotalCriteio by id_periodo and id_proyecto
// @Param	body		body 	{}	true		"body for Get Puntaje total content"
// @Success 201 {int}
// @Failure 400 the request contains incorrect syntax
// @router /puntaje [post]
func (c *AdmisionController) GetPuntajeTotalByPeriodoByProyecto() {
	defer errorhandler.HandlePanic(&c.Controller)

	data := c.Ctx.Input.RequestBody

	respuesta := services.PuntajeTotal(data)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// PostCuposAdmision ...
// @Title PostCuposAdmision
// @Description Agregar PostCuposAdmision
// @Param   body        body    {}  true        "body Agregar PostCuposAdmision content"
// @Success 200 {}
// @Failure 403 body is empty
// @router /cupos [post]
func (c *AdmisionController) PostCuposAdmision() {
	defer errorhandler.HandlePanic(&c.Controller)

	data := c.Ctx.Input.RequestBody

	respuesta := services.CuposAdmision(data)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// CambioEstadoAspiranteByPeriodoByProyecto ...
// @Title CambioEstadoAspiranteByPeriodoByProyecto
// @Description post cambioestadoaspirante by id_periodo and id_proyecto
// @Param   body        body    {}  true        "body for  post cambio estadocontent"
// @Success 200 {}
// @Failure 403 body is empty
// @router /estado [post]
func (c *AdmisionController) CambioEstadoAspiranteByPeriodoByProyecto() {
	defer errorhandler.HandlePanic(&c.Controller)

	data := c.Ctx.Input.RequestBody

	respuesta := services.CambioEstadoAspirante(data)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// GetAspirantesByPeriodoByProyecto ...
// @Title GetAspirantesByPeriodoByProyecto
// @Description get Aspirantes by id_periodo and id_proyecto
// @Param	body		body 	{}	true		"body for Get Aspirantes content"
// @Success 201 {int}
// @Failure 400 the request contains incorrect syntax
// @router /aspirantes [post]
func (c *AdmisionController) GetAspirantesByPeriodoByProyecto() {
	defer errorhandler.HandlePanic(&c.Controller)

	data := c.Ctx.Input.RequestBody

	respuesta := services.ConsultaAspirantes(data)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// GetListaAspirantesPor ...
// @Title GetListaAspirantesPor
// @Description get Lista estados aspirantes by id_periodo id_nivel id_proyecto and tipo_lista
// @Param	id_periodo		query 	int	true		"Id del periodo"
// @Param	id_proyecto		query 	int	true		"Id del proyecto"
// @Param	tipo_lista		query 	string	true		"tipo de lista"
// @Success 200 {}
// @Failure 404 not found resource
// @router /aspirantespor [get]
func (c *AdmisionController) GetListaAspirantesPor() {

	defer errorhandler.HandlePanic(&c.Controller)

	idPeriodo, okPeriodo := c.GetInt64("id_periodo")
	idProyecto, okProyecto := c.GetInt64("id_proyecto")
	idLista, okLista := c.GetInt64("tipo_lista")

	if okLista != nil || okProyecto != nil || okPeriodo != nil {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "invalid params")
	} else {

		respuesta := services.ListaAspirantes(idPeriodo, idProyecto, idLista)
		c.Ctx.Output.SetStatus(respuesta.Status)
		c.Data["json"] = respuesta
	}
	c.ServeJSON()
}

// GetListaAspirantesDeProyectosActivos ...
// @Title GetListaAspirantesPorProyectosActivos
// @Description get Lista estados aspirantes de proyectos activos
// @Param	id-nivel	query	string	false	"Se recibe parametro Id de el nivel"
// @Param	id-periodo	query	string	false	"Se recibe parametro Id de el Periodo"
// @Param	tipo-lista	query 	string	false	"Se recibe parametro Id tipo de lista"
// @Success 200 {}
// @Failure 404 not found resource
// @router /aspirantes-de-proyectos-activos [get]
func (c *AdmisionController) GetListaAspirantesDeProyectosActivos() {

	defer errorhandler.HandlePanic(&c.Controller)

	var idPeriodo string
	var idNivel string
	var tipoLista string

	// Id de el periodo
	if v := c.GetString("id-periodo"); v != "" {
		idPeriodo = v
	} else {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "Parametro id periodo vacío")
	}

	// Id de el nivel
	if v := c.GetString("id-nivel"); v != "" {
		idNivel = v
	} else {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "Parametro id nivel vacío")
	}

	// Id de el nivel
	if v := c.GetString("tipo-lista"); v != "" {
		tipoLista = v
	} else {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "Parametro tipo lista vacío")
	}

	resultado, err := services.GetAspirantesDeProyectosActivos(idNivel, idPeriodo, tipoLista)

	if err == nil {
		c.Ctx.Output.SetStatus(200)
		c.Data["json"] = requestresponse.APIResponseDTO(true, 200, resultado)

	} else {
		c.Ctx.Output.SetStatus(404)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 404, nil, err.Error())
	}

	c.ServeJSON()
}

// GetDependenciaPorVinculacionTercero ...
// @Title GetDependenciaPorVinculacionTercero
// @Description get DependenciaId por Vinculacion de tercero, verificando cargo
// @Param	id_tercero	path	int	true	"Id del tercero"
// @Success 200 {}
// @Failure 404 not found resource
// @router /dependencia_vinculacion_tercero/:id_tercero [get]
func (c *AdmisionController) GetDependenciaPorVinculacionTercero() {
	defer errorhandler.HandlePanic(&c.Controller)

	id_tercero_str := c.Ctx.Input.Param(":id_tercero")

	respuesta := services.DependenciaPorVinculacion(id_tercero_str)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// CriteriosSubcriterios ...
// @Title CriteriosSubcriterios
// @Description Consultar los criterios y subcriterios
// @Success 200 {}
// @Failure 403 body is empty
// @router /criterio [get]
func (c *AdmisionController) CriteriosSubcriterios() {
	defer errorhandler.HandlePanic(&c.Controller)

	data := c.Ctx.Input.RequestBody

	respuesta := services.Criterio(data)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// SoporteConfiguracion ...
// @Title SoporteConfiguracion
// @Description Generar PDF Soporte de configuracion
// @Param	id_periodo	path	int	true	"Id del periodo"
// @Param	id_nivel	path	int	true	"Id del nivel"
// @Success 200 {}
// @Failure 403 body is empty
// @router /soporte/:id_periodo/:id_nivel [get]
func (c *AdmisionController) SoporteConfiguracion() {
	defer errorhandler.HandlePanic(&c.Controller)

	id_periodo := c.Ctx.Input.Param(":id_periodo")
	id_nivel := c.Ctx.Input.Param(":id_nivel")

	respuesta := services.Soporte(id_periodo, id_nivel)

	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// GetFacultadAspirantesInscritos  ...
// @Title GetFacultadAspirantesInscritos
// @Description get Lista de facultad inscritos
// @Success 200 {}
// @Failure 404 not found resource
// @router /facultad/inscritos [get]
func (c *AdmisionController) GetFacultadAspirantesInscritos() {

	defer errorhandler.HandlePanic(&c.Controller)

	respuesta := services.GetFacultadAspirantesInscritos()
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// GetAcademicoAspirantesInscritos  ...
// @Title GetAcademicoAspirantesInscritos
// @Description get proyecto curriculares de facultad
// @Param	id		path	int	true		"Id de la facultad"
// @Param	idNivel		path	int	true		"Id del nivel de formacion"
// @Success 200 {}
// @Failure 404 not found resource
// @router /academicos/inscritos/:id/:idNivel [get]
func (c *AdmisionController) GetAcademicoAspirantesInscritos() {

	defer errorhandler.HandlePanic(&c.Controller)

	id := c.Ctx.Input.Param(":id")
	id_nivel := c.Ctx.Input.Param(":idNivel")

	respuesta := services.GetCurricularAspirantesInscritos(id, id_nivel)
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// GetEvaluarAspirantesPregrado ...
// @Title GetEvaluarAspirantesPregrado
// @Description get Lista estados aspirantes Evaluados  by id_periodo id_nivel id_proyecto and tipo_lista
// @Param	id_periodo		path	string	true		"Id del periodo"
// @Param	id_programa		path	string	true		"Id del programa academico"
// @Success 200 {}
// @Failure 404 not found resource
// @router /evaluacionpregrado/:id_periodo/:id_programa [get]
func (c *AdmisionController) GetEvaluarAspirantesPregrado() {

	defer errorhandler.HandlePanic(&c.Controller)

	id_periodo := c.Ctx.Input.Param(":id_periodo")
	id_programa := c.Ctx.Input.Param(":id_programa")

	fmt.Println(id_periodo)
	fmt.Println(id_programa)

	respuesta := services.EvaluacionAspirantePregrado(id_programa, id_periodo)
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta

	c.ServeJSON()
}

// ListadoOficializados ...
// @Title ListadoOficializados
// @Description get Lista estados aspirantes Evaluados  by id_periodo id_nivel id_proyecto and tipo_lista
// @Param	id_periodo		path	string	true		"Id del periodo"
// @Param	id_Nivel		path	string	true		"Id del nivel de formacion"
// @Param	id_Estado_Formacion		path	string	true		"Id del estado de formacion"
// @Success 200 {}
// @Failure 404 not found resource
// @router /listadooficializados/:id_periodo/:id_Nivel/:id_Estado_Formacion [get]
func (c *AdmisionController) ListadoOficializados() {

	defer errorhandler.HandlePanic(&c.Controller)

	id_periodo := c.Ctx.Input.Param(":id_periodo")
	id_Nivel := c.Ctx.Input.Param(":id_Nivel")
	id_Estado_Formacion := c.Ctx.Input.Param(":id_Estado_Formacion")

	respuesta := services.ListadoAspirantesOficializados(id_periodo, id_Nivel, id_Estado_Formacion)
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta

	c.ServeJSON()
}

// ListadoAdmitidos ...
// @Title ListadoAdmitidos
// @Description get Lista estados aspirantes Evaluados  by id_periodo id_nivel id_proyecto and tipo_lista
// @Param	id_periodo		path	string	true		"Id del periodo"
// @Param	id_Nivel		path	int	true		"Id del estado de inscripcion"
// @Param	id_curricular		path	string	true		"Id del proyecto curricular"
// @Success 200 {}
// @Failure 404 not found resource
// @router /Listadoadmitidos/:id_periodo/:id_Nivel/:id_curricular [get]
func (c *AdmisionController) ListadoAdmitidos() {

	defer errorhandler.HandlePanic(&c.Controller)

	id_periodo := c.Ctx.Input.Param(":id_periodo")
	id_Nivel := c.Ctx.Input.Param(":id_Nivel")
	id_curricular := c.Ctx.Input.Param(":id_curricular")

	respuesta := services.ListadoAspirantesAdmitidos(id_periodo, id_Nivel, id_curricular)
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta

	c.ServeJSON()
}

// GetAspirantesConEvaluacion ...
// @Title GetAspirantesConEvaluacion
// @Description get aspirantes con evaluacion por criterio general
// @Param	id_periodo		query 	int	true		"Id del periodo"
// @Param	id_proyecto		query 	int	true		"Id del proyecto"
// @Param	id_nivel		query 	string	true		"tipo de lista"
// @Success 200 {}
// @Failure 404 not found resource
// @router /aspirantes/evaluados [get]
func (c *AdmisionController) GetAspirantesConEvaluacion() {

	defer errorhandler.HandlePanic(&c.Controller)

	idPeriodo, okPeriodo := c.GetInt64("id_periodo")
	idProyecto, okProyecto := c.GetInt64("id_proyecto")
	idNivel, okNivel := c.GetInt64("id_nivel")

	if okNivel != nil || okProyecto != nil || okPeriodo != nil {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "invalid params")
	} else {

		respuesta, _ := services.ConsultarEvaluacionDeAspirantes(idPeriodo, idProyecto, idNivel)
		c.Ctx.Output.SetStatus(respuesta.Status)
		c.Data["json"] = respuesta
	}
	c.ServeJSON()
}

// GetlistadoGeneralPregrado ...
// @Title GetlistadoGeneralPregrado
// @Description get aspirantes con evaluacion por criterio general
// @Param	id_periodo		query 	int	true		"Id del periodo"
// @Success 200 {}
// @Failure 404 not found resource
// @router /listadoaspirantegeneral/id_periodo [get]
func (c *AdmisionController) GetlistadoGeneralPregrado() {

	defer errorhandler.HandlePanic(&c.Controller)

	idPeriodo, okPeriodo := c.GetInt64("id_periodo")

	if okPeriodo != nil {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "invalid params")
	} else {

		respuesta := services.ConsultaGeneralPregradoPorPeriodo(idPeriodo)
		c.Ctx.Output.SetStatus(respuesta.Status)
		c.Data["json"] = respuesta
	}
	c.ServeJSON()
}

// GetSuite ...
// @Title GetSuite
// @Description Obtiene la suite de inscripción de programa por periodo, dependencia y tipo de inscripción
// @Param	periodo_id			query	int	true	"Id del periodo"
// @Param	dependencia_id		query	int	true	"Id de la dependencia (proyecto curricular)"
// @Param	tipo_inscripcion_id	query	int	true	"Id del tipo de inscripción"
// @Success 200 {}
// @Failure 404 not found resource
// @router /suite [get]
func (c *AdmisionController) GetSuite() {
	defer errorhandler.HandlePanic(&c.Controller)

	periodoId := c.GetString("periodo_id")
	dependenciaId := c.GetString("dependencia_id")
	tipoInscripcionId := c.GetString("tipo_inscripcion_id")

	if periodoId == "" || dependenciaId == "" || tipoInscripcionId == "" {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "Faltan parámetros: periodo_id, dependencia_id, tipo_inscripcion_id")
		c.ServeJSON()
		return
	}

	respuesta := services.ObtenerSuite(periodoId, dependenciaId, tipoInscripcionId)
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// PostSuite ...
// @Title PostSuite
// @Description Crea una nueva suite de inscripción de programa
// @Param	body	body	{}	true	"body Crear suite content"
// @Success 201 {}
// @Failure 409 conflict
// @router /suite [post]
func (c *AdmisionController) PostSuite() {
	defer errorhandler.HandlePanic(&c.Controller)

	data := c.Ctx.Input.RequestBody

	respuesta := services.CrearSuite(data)
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// GetSuitePorId ...
// @Title GetSuitePorId
// @Description Obtiene una suite de inscripción por su ID
// @Param	id	path	int	true	"Id de la suite"
// @Success 200 {}
// @Failure 404 not found resource
// @router /suite/:id [get]
func (c *AdmisionController) GetSuitePorId() {
	defer errorhandler.HandlePanic(&c.Controller)

	id := c.Ctx.Input.Param(":id")
	if id == "" {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "Id es requerido")
		c.ServeJSON()
		return
	}

	respuesta := services.ObtenerSuitePorId(id)
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}

// PutSuitePorId ...
// @Title PutSuitePorId
// @Description Actualiza una suite de inscripción por su ID
// @Param	id		path	int	true	"Id de la suite"
// @Param	body	body	{}	true	"body Actualizar suite content"
// @Success 200 {}
// @Failure 403 body is empty
// @router /suite/:id [put]
func (c *AdmisionController) PutSuitePorId() {
	defer errorhandler.HandlePanic(&c.Controller)

	id := c.Ctx.Input.Param(":id")
	if id == "" {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = requestresponse.APIResponseDTO(false, 400, nil, "Id es requerido")
		c.ServeJSON()
		return
	}

	data := c.Ctx.Input.RequestBody

	respuesta := services.ActualizarSuitePorId(id, data)
	c.Ctx.Output.SetStatus(respuesta.Status)
	c.Data["json"] = respuesta
	c.ServeJSON()
}
