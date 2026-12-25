package routers

import (
	"github.com/astaxie/beego"
	"github.com/astaxie/beego/context/param"
)

func init() {

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "PostCriterioIcfes",
			Router:           "/",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "ListadoAdmitidos",
			Router:           "/Listadoadmitidos/:id_periodo/:id_Nivel/:id_curricular",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetAcademicoAspirantesInscritos",
			Router:           "/academicos/inscritos/:id/:idNivel",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetAspirantesByPeriodoByProyecto",
			Router:           "/aspirantes",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetListaAspirantesDeProyectosActivos",
			Router:           "/aspirantes-de-proyectos-activos",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetAspirantesConEvaluacion",
			Router:           "/aspirantes/evaluados",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetListaAspirantesPor",
			Router:           "/aspirantespor",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "PutNotaFinalAspirantes",
			Router:           "/calcular_nota",
			AllowHTTPMethods: []string{"put"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetDescargaSnpPregrado",
			Router:           "/descarga-snp-pregrado",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetListadoSnpPregrado",
			Router:           "/listado-snp-pregrado",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "PostCargueSnp",
			Router:           "/cargue-snp",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "CriteriosSubcriterios",
			Router:           "/criterio",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "PostCuposAdmision",
			Router:           "/cupos",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetDependenciaPorVinculacionTercero",
			Router:           "/dependencia_vinculacion_tercero/:id_tercero",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "CambioEstadoAspiranteByPeriodoByProyecto",
			Router:           "/estado",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "PostEvaluacionAspirantes",
			Router:           "/evaluacion",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetEvaluacionAspirantes",
			Router:           "/evaluacion/:id_programa/:id_periodo/:id_requisito",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetEvaluarAspirantesPregrado",
			Router:           "/evaluacionpregrado/:id_periodo/:id_programa",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetFacultadAspirantesInscritos",
			Router:           "/facultad/inscritos",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetlistadoGeneralPregrado",
			Router:           "/listadoaspirantegeneral/id_periodo",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "ListadoOficializados",
			Router:           "/listadooficializados/:id_periodo/:id_Nivel/:id_Estado_Formacion",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetPuntajeTotalByPeriodoByProyecto",
			Router:           "/puntaje",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "PutAspirantePuntajeMinimo",
			Router:           "/puntaje-minimo",
			AllowHTTPMethods: []string{"put"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "SoporteConfiguracion",
			Router:           "/soporte/:id_periodo/:id_nivel",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetSuite",
			Router:           "/suite",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "PostSuite",
			Router:           "/suite",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "GetSuitePorId",
			Router:           "/suite/:id",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:AdmisionController"],
		beego.ControllerComments{
			Method:           "PutSuitePorId",
			Router:           "/suite/:id",
			AllowHTTPMethods: []string{"put"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:CodificacionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:CodificacionController"],
		beego.ControllerComments{
			Method:           "GetAdmitidos",
			Router:           "/admitidos/",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:CodificacionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:CodificacionController"],
		beego.ControllerComments{
			Method:           "GuardarCodigo",
			Router:           "/codigos-periodo/",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:CodificacionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:CodificacionController"],
		beego.ControllerComments{
			Method:           "GenerarCodigo",
			Router:           "/codigos/",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:GestionCorreosController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:GestionCorreosController"],
		beego.ControllerComments{
			Method:           "SugerenciaCorreoInstitucional",
			Router:           "/correo-sugerido",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"],
		beego.ControllerComments{
			Method:           "Post",
			Router:           "/",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"],
		beego.ControllerComments{
			Method:           "GetLiquidacion",
			Router:           "/",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"],
		beego.ControllerComments{
			Method:           "Put",
			Router:           "/:id",
			AllowHTTPMethods: []string{"put"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"],
		beego.ControllerComments{
			Method:           "Delete",
			Router:           "/:id",
			AllowHTTPMethods: []string{"delete"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"],
		beego.ControllerComments{
			Method:           "PostInformeposgrado",
			Router:           "/informe/posgrado",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"],
		beego.ControllerComments{
			Method:           "PostInformePregrado",
			Router:           "/informe/pregrado",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:LiquidacionController"],
		beego.ControllerComments{
			Method:           "GetAll",
			Router:           "/lista",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"],
		beego.ControllerComments{
			Method:           "Post",
			Router:           "/",
			AllowHTTPMethods: []string{"post"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"],
		beego.ControllerComments{
			Method:           "GetAll",
			Router:           "/",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"],
		beego.ControllerComments{
			Method:           "Put",
			Router:           "/:id",
			AllowHTTPMethods: []string{"put"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"],
		beego.ControllerComments{
			Method:           "Delete",
			Router:           "/:id",
			AllowHTTPMethods: []string{"delete"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"],
		beego.ControllerComments{
			Method:           "GetInscripcionEvaluacionReporte",
			Router:           "/inscripcion-evaluacion/id_periodo/id_proyecto",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

	beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"] = append(beego.GlobalControllerRouter["github.com/udistrital/admisiones_mid/controllers:ReportesController"],
		beego.ControllerComments{
			Method:           "ReporteCaracterizacion",
			Router:           "/reporte-caracterizacion",
			AllowHTTPMethods: []string{"get"},
			MethodParams:     param.Make(),
			Filters:          nil,
			Params:           nil})

}
