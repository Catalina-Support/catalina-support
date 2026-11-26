// Catalina-Support: backend de una mesa de ayuda de dos niveles.
//
// El arranque hace, en este orden: leer configuración, comprobar que se puede escribir
// el log, conectar con la base de datos, comprobar el esquema, montar las rutas y escuchar.
// Sin esquema sólo queda disponible la salud operativa hasta que se migre y reinicie.
//
// Las rutas de los módulos se registran con el prefijo /api/<módulo>/... y nginx las
// pasa tal cual (no las reescribe), así que el backend es el dueño de ese prefijo.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/juanky-estevez/go-logs"

	airepositories "catalina-support/backend/modules/ai/repositories"
	aiservices "catalina-support/backend/modules/ai/services"
	authcontrollers "catalina-support/backend/modules/auth/controllers"
	authrepositories "catalina-support/backend/modules/auth/repositories"
	authservices "catalina-support/backend/modules/auth/services"
	dashboardcontrollers "catalina-support/backend/modules/dashboard/controllers"
	dashboardservices "catalina-support/backend/modules/dashboard/services"
	"catalina-support/backend/modules/mail/controllers"
	"catalina-support/backend/modules/mail/repositories"
	"catalina-support/backend/modules/mail/services"
	settingscontrollers "catalina-support/backend/modules/settings/controllers"
	settingsrepositories "catalina-support/backend/modules/settings/repositories"
	settingsservices "catalina-support/backend/modules/settings/services"
	ticketcontrollers "catalina-support/backend/modules/tickets/controllers"
	ticketrepositories "catalina-support/backend/modules/tickets/repositories"
	ticketservices "catalina-support/backend/modules/tickets/services"
	usercontrollers "catalina-support/backend/modules/users/controllers"
	userrepositories "catalina-support/backend/modules/users/repositories"
	userservices "catalina-support/backend/modules/users/services"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/authz"
	"catalina-support/backend/shared/config"
	"catalina-support/backend/shared/database"
	"catalina-support/backend/shared/httpx"
	"catalina-support/backend/shared/middleware"
	// **La base de zonas horarias va incrustada en el binario**: así `America/Guayaquil` se puede
	// cargar en cualquier contenedor, aunque no traiga `/usr/share/zoneinfo` (decisión 15).
	_ "time/tzdata"
)

const shutdownTimeout = 15 * time.Second

// ajustesDeTickets traduce la configuración de la instalación a lo que `tickets` necesita.
//
// El prefijo y el reparto viven en `settings` —son de la instalación, no de los tickets— y `tickets`
// los lee en cada ticket nuevo. El adaptador vive aquí, en el único sitio donde los dos módulos se
// conocen, y así ninguno de los dos importa al otro (docs/arquitectura.md, sección 4).
type ajustesDeTickets struct {
	settings *settingsservices.Service
}

// TicketSettings devuelve el prefijo y el reparto, tal y como los ve el módulo de tickets.
func (a ajustesDeTickets) TicketSettings() (ticketservices.TicketSettings, error) {
	config, err := a.settings.Config()
	if err != nil {
		return ticketservices.TicketSettings{}, err
	}

	return ticketservices.TicketSettings{
		NumberPrefix:         config.NumberPrefix,
		MainAssignment:       config.MainAssignment,
		MainNotification:     config.MainNotification,
		InternalAssignment:   config.InternalAssignment,
		InternalNotification: config.InternalNotification,
	}, nil
}

// proberDeCorreo traduce la prueba del correo saliente que pide el módulo de configuración a lo que
// ofrece el módulo de correo. Vive aquí, en el único sitio donde los dos módulos se conocen, y así
// **ninguno de los dos importa al otro** (docs/arquitectura.md, sección 4).
type proberDeCorreo struct {
	mail *services.Service
}

// ProbarCorreo entrega el mensaje técnico con los datos todavía no guardados.
func (p proberDeCorreo) ProbarCorreo(correo settingsservices.CorreoSaliente, destinatario, idioma, instalacion string) error {
	return p.mail.ProbarEnvio(services.CorreoSaliente{
		Host:             correo.Host,
		Port:             correo.Port,
		SecurityMode:     correo.SecurityMode,
		InsecureAccepted: correo.InsecureAccepted,
		User:             correo.User,
		Password:         correo.Password,
		FromName:         correo.FromName,
		FromEmail:        correo.FromEmail,
	}, destinatario, idioma, instalacion)
}

// resumidorDeIA traduce lo que `tickets` pide a lo que el módulo `ai` ofrece.
//
// Vive aquí, en el único sitio donde los dos módulos se conocen, y así **ninguno de los dos importa al
// otro** —la misma forma que `ajustesDeTickets`— (docs/arquitectura.md, sección 4 y
// docs/modules/ai.md, sección 5).
type resumidorDeIA struct {
	ai *aiservices.Service
}

func (r resumidorDeIA) Configured() bool { return r.ai.Configurado() }

func (r resumidorDeIA) ImproveDraft(draft, previousSuggestion, recipient, ticketType, language string) (ticketservices.WritingSuggestion, error) {
	result, err := r.ai.MejorarRedaccion(draft, previousSuggestion, recipient, ticketType, language)
	if errors.Is(err, aiservices.ErrSinMotor) {
		return ticketservices.WritingSuggestion{}, ticketservices.ErrWritingUnavailable
	}
	if errors.Is(err, aiservices.ErrRespuestaInvalida) {
		return ticketservices.WritingSuggestion{}, ticketservices.ErrWritingInvalid
	}
	return ticketservices.WritingSuggestion{Text: result.Texto}, err
}

// Pedir encola un resumen. **No espera al motor**: quien crea un ticket no puede quedarse mirando un
// contenedor (docs/modules/ai.md, decisión 2).
func (r resumidorDeIA) Pedir(entrada ticketservices.EntradaDeResumen) {
	r.ai.Pedir(aiservices.Entrada{
		Numero: entrada.Numero,
		Tipo:   aiservices.Tipo(entrada.Tipo),
		Texto:  entrada.Texto,
	})
}

// De devuelve los dos campos de esos tickets, en bloque.
func (r resumidorDeIA) De(numeros []string) (map[string]ticketservices.Resumenes, error) {
	resumenes, err := r.ai.De(numeros)
	if err != nil {
		return nil, err
	}

	convertidos := make(map[string]ticketservices.Resumenes, len(resumenes))
	for numero, dos := range resumenes {
		convertidos[numero] = ticketservices.Resumenes{
			Summary:      resumenDelMotor(dos.Summary),
			UltimaAccion: resumenDelMotor(dos.UltimaAccion),
		}
	}

	return convertidos, nil
}

// textosDeTickets le da al módulo `ai` el texto de un ticket, que lo arma `tickets`.
//
// Es el camino de vuelta del adaptador: `ai` declara que necesita un texto y aquí se le da, sin que
// los dos módulos se conozcan (docs/arquitectura.md, sección 4).
type textosDeTickets struct {
	tickets *ticketservices.Service
}

// TextoParaElMotor arma otra vez el texto de ese ticket.
func (t textosDeTickets) TextoParaElMotor(numero string) (string, error) {
	return t.tickets.TextoParaElMotor(numero)
}

func (t textosDeTickets) NumerosParaRegenerarInsights() ([]string, error) {
	return t.tickets.NumerosParaRegenerarInsights()
}

// resumenDelMotor traduce un resumen del módulo `ai` al que espera `tickets`.
func resumenDelMotor(resumen aiservices.Resumen) ticketservices.Resumen {
	return ticketservices.Resumen{
		Estado:   string(resumen.Estado),
		Text:     resumen.Text,
		Language: resumen.Language,
		ErrorKey: resumen.ErrorKey,
	}
}

func main() {
	if err := run(); err != nil {
		logs.LogError(err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// go-logs crea la carpeta por su cuenta y, si no puede escribir, NO falla: avisa en
	// rojo y sigue escribiendo sólo en terminal. Un LOGS_FOLDER mal puesto perdería el
	// log sin detener nada, así que aquí se comprueba de verdad.
	if err := os.MkdirAll(cfg.LogsFolder, 0o755); err != nil {
		return fmt.Errorf("no se puede escribir en LOGS_FOLDER (%s): %w", cfg.LogsFolder, err)
	}
	if probe, err := os.CreateTemp(cfg.LogsFolder, ".probe-*"); err != nil {
		return fmt.Errorf("no se puede escribir en LOGS_FOLDER (%s): %w", cfg.LogsFolder, err)
	} else {
		probe.Close()
		os.Remove(probe.Name())
	}

	logs.LogInfo("arrancando el backend en el entorno " + cfg.Environment)

	db, err := database.Connect(cfg)
	if err != nil {
		return fmt.Errorf("no se pudo conectar a la base de datos: %w", err)
	}
	logs.LogSuccess("conexión a la base de datos establecida")

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("no se pudo obtener la conexión a la base de datos: %w", err)
	}
	schemaReady, err := database.SchemaReady(context.Background(), db)
	if err != nil {
		return fmt.Errorf("no se pudo comprobar el esquema de la base de datos: %w", err)
	}
	if !schemaReady {
		logs.LogWarning("la migración de la base de datos está pendiente")
		handler := pendingSchemaHandler(sqlDB, func(ctx context.Context) (bool, error) {
			return database.SchemaReady(ctx, db)
		})
		return serve(cfg, middleware.Chain(handler, middleware.Recover), func() error {
			return sqlDB.Close()
		})
	}

	// El token de sesión: sin secreto no se firma nada, y en producción el arranque no sigue.
	tokens, err := auth.NewTokenManager(cfg.TokenSecret)
	if err != nil {
		return fmt.Errorf("no se puede firmar la sesión: %w", err)
	}

	// Los servicios, antes que las rutas: los middlewares que protegen cada ruta necesitan saber leer
	// quién llama, y eso vive en el módulo de cuentas.
	//
	// Los módulos `users` y `auth` se necesitan el uno al otro —`users` pide a `auth` el enlace del
	// alta, y `auth` pide a `users` la cuenta—, así que el círculo se rompe **aquí**, en un solo
	// sitio y a la vista: se construye el de cuentas y se le conecta después el de contraseñas. Se
	// rompe con una interfaz declarada por quien la usa, de modo que ninguno de los dos módulos
	// importa al otro (docs/arquitectura.md, sección 4).
	mailService := services.NewService(repositories.NewTemplateRepository(db), services.NewSender(), cfg.PublicAppURL)

	settingsService := settingsservices.NewService(settingsrepositories.NewSettingsRepository(db), cfg.FilesPath)
	settingsService.SetPublicEnvironment(settingsservices.PublicEnvironment{
		Shared: cfg.SharedEnvironment, Notice: cfg.SharedEnvironmentNotice, Reset: cfg.SharedEnvironmentReset,
	})
	settingsService.SetAICredentialKey(cfg.AICredentialKey)
	settingsService.SetAIManager("http://ai:8081", cfg.AIManagerToken)
	settingsService.SetCorreoInicial(settingsservices.MailInput{
		Host:             cfg.SetupMailHost,
		Port:             cfg.SetupMailPort,
		SecurityMode:     cfg.SetupMailSecurityMode,
		InsecureAccepted: cfg.SetupMailInsecureAccepted,
		User:             cfg.SetupMailUser,
		FromName:         cfg.SetupMailFromName,
		FromEmail:        cfg.SetupMailFromEmail,
	})

	usersService := userservices.NewService(userrepositories.NewUserRepository(db))
	authService := authservices.NewService(
		usersService,
		authrepositories.NewPasswordTokenRepository(db),
		mailService,
		tokens,
		authservices.Config{
			AdminPassword:        cfg.AdminPassword,
			PublicAppURL:         cfg.PublicAppURL,
			TokenSecret:          cfg.TokenSecret,
			ProtectedEmailSuffix: cfg.ProtectedEmailSuffix,
		},
	)
	usersService.SetPasswordLinks(authService)
	// **Los enlaces, la vuelta de Keycloak y la zona horaria salen de la configuración** (decisiones 14
	// y 15), con la variable de entorno como respaldo: cambiarlos en Configuración vale sin reiniciar nada.
	mailService.SetInstalacion(instalacionesDeLaConfiguracion{settings: settingsService})
	authService.SetEnlaces(instalacionesDeLaConfiguracion{settings: settingsService})
	authService.SetIdiomaGlobal(instalacionesDeLaConfiguracion{settings: settingsService})

	// **Cómo se entra en esta instalación sale de la base, no del entorno**: el método, el directorio y
	// el reino se guardan desde Configuración y se leen en cada intento, así que cambiarlos vale sin
	// reiniciar nada (docs/modules/settings.md, sección 5.8). Las dos interfaces se declaran en quien las
	// usa y se conectan aquí, que es el único sitio donde los módulos se conocen.
	authService.SetAccess(settingsService)

	// Las dos pruebas de conexión de Configuración las contesta `auth`, que es quien sabe hablar con un
	// directorio y con un reino: probar una conexión es hablar el protocolo, y eso no se duplica.
	settingsService.SetProber(authService)

	// Y la prueba del correo saliente la contesta `mail`, con la misma transacción que usa para enviar
	// el mensaje técnico al destinatario efímero escrito en la pantalla.
	// (docs/primer-arranque.md, sección 3).
	settingsService.SetProberDeCorreo(proberDeCorreo{mail: mailService})

	// Reactivar una cuenta de AD pregunta al directorio si esa persona sigue allí, y la pregunta la
	// contesta `auth` **con la configuración guardada**: la misma búsqueda y la misma cuenta de servicio
	// con las que se entra (docs/modules/users.md, sección 5, punto 4).
	usersService.SetDirectory(authService)
	// El alta de un solicitante desde un ticket necesita saber por dónde entra la instalación:
	// cuentas locales, AD o Keycloak (docs/modules/users.md, sección 18).
	usersService.SetAccess(settingsService)

	// El idioma de la instalación es el que se le pone a una cuenta cuando nadie le elige uno.

	// Los tickets: el turno y los nombres salen de `users`, la configuración de `settings` y los avisos
	// de `mail`. Los tres se conectan aquí, que es el único sitio donde los módulos se conocen
	// (docs/arquitectura.md, sección 4).
	ticketsService := ticketservices.NewService(
		ticketrepositories.NewTicketRepository(db),
		ticketrepositories.NewConversationRepository(db),
		ticketrepositories.NewCategoryRepository(db),
		cfg.FilesPath,
	)
	ticketsService.SetAccounts(usersService)
	ticketsService.SetMailer(mailService)
	ticketsService.SetConfiguration(ajustesDeTickets{settings: settingsService})
	ticketsService.SetGlobalLanguage(instalacionesDeLaConfiguracion{settings: settingsService})
	if cfg.AntivirusAddress != "" {
		ticketsService.SetAttachmentScanner(ticketservices.ClamAVScanner{Address: cfg.AntivirusAddress})
	}
	dashboardService := dashboardservices.NewService(ticketrepositories.NewReportRepository(db))
	dashboardController := dashboardcontrollers.NewDashboardController(dashboardService, settingsService.ZonaHoraria, settingsService.Language)

	// El motor de IA redacta el motivo y la última acción de cada ticket. La instalación exige una
	// configuración probada; una caída posterior no impide consultar ni trabajar con los tickets.
	aiService := aiservices.NewService(
		airepositories.NewAIRepository(db),
		aiservices.Ajustes{
			URL:      cfg.AIURL,
			Modelo:   cfg.AIModel,
			Contexto: 4096,
			Palabras: cfg.AIPalabras,
			Espera:   cfg.AIEspera,
		},
	)
	ticketsService.SetInsights(resumidorDeIA{ai: aiService})
	ticketsService.SetWritingAssistant(resumidorDeIA{ai: aiService})

	// **El motor sale de la configuración, no del entorno**: su dirección y su modelo se guardan
	// desde Configuración y se leen en cada petición, así que cambiarlos vale sin reiniciar nada. Lo
	// del entorno queda como respaldo para una instalación que ya lo tuviera puesto así
	// (docs/modules/ai.md).
	aiService.SetConfiguracion(instalacionesDeLaConfiguracion{settings: settingsService})

	// El motor también necesita poder **volver a armar el texto** de un ticket: es lo que hace la
	// puesta al día del arranque, cuando la cola se ha perdido y hay resúmenes a medias
	// (docs/modules/ai.md, decisión 10).
	aiService.SetFuente(textosDeTickets{tickets: ticketsService})

	// Al arrancar se vuelve a pedir lo que quedó a medias: la cola vive en memoria y se perdió al
	// parar (docs/modules/ai.md, decisión 10).
	aiService.Retomar()

	// Quién llama, en cada petición: el cargador lee la cuenta de la base.
	whoIsCalling := loadIdentity(usersService)
	globalSettingsHeaders := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if global, err := settingsService.PublicBrand(); err == nil {
				w.Header().Set("X-Catalina-Language", global.Language)
				w.Header().Set("X-Catalina-Settings-Version", strconv.FormatInt(global.SettingsVersion, 10))
			}
			next.ServeHTTP(w, r)
		})
	}

	// Los cuatro permisos que existen hoy: administrador, personal (Soporte o Administrador), y
	// cualquiera que haya entrado.
	admin := func(handler http.Handler) http.Handler {
		return middleware.Chain(handler,
			middleware.Auth(tokens, whoIsCalling),
			authz.RequireAdmin,
			globalSettingsHeaders,
		)
	}
	authenticated := func(handler http.Handler) http.Handler {
		return middleware.Chain(handler, middleware.Auth(tokens, whoIsCalling), globalSettingsHeaders)
	}
	rateLimiter := middleware.NewLimiter()
	authenticatedLimited := func(handler http.Handler, limit func(http.Handler) http.Handler) http.Handler {
		return middleware.Chain(handler, middleware.Auth(tokens, whoIsCalling), limit, globalSettingsHeaders)
	}
	aiConfigured := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			required, err := settingsService.AIConfigurationRequired()
			if err != nil {
				httpx.WriteError(w, http.StatusServiceUnavailable, "settings.unavailable")
				return
			}
			if required && !aiConfigurationRoute(r.URL.Path) {
				httpx.WriteError(w, http.StatusServiceUnavailable, "settings.ai.required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health(sqlDB, func(ctx context.Context) (bool, error) {
		return database.SchemaReady(ctx, db)
	}))

	// El editor de plantillas de correo: los cuatro endpoints son de administrador
	// (docs/modules/mail.md, sección 7).
	mailController := controllers.NewTemplateController(mailService)
	mailController.SetTranslator(aiService)

	mux.Handle("GET /api/mail/templates", admin(http.HandlerFunc(mailController.List)))
	mux.Handle("PUT /api/mail/templates/{key}/{language}", admin(http.HandlerFunc(mailController.Update)))
	mux.Handle("POST /api/mail/templates/{key}/{language}/reset", admin(http.HandlerFunc(mailController.Reset)))
	mux.Handle("POST /api/mail/templates/{key}/{language}/test", admin(http.HandlerFunc(mailController.Test)))
	// La vista previa la renderiza el backend, con los mismos datos de ejemplo que la prueba
	// (docs/modules/mail.md, decisión 17).
	mux.Handle("POST /api/mail/templates/{key}/{language}/preview", admin(http.HandlerFunc(mailController.Preview)))
	mux.Handle("POST /api/mail/language/drafts", admin(http.HandlerFunc(mailController.LanguageDrafts)))
	mux.Handle("POST /api/mail/language/apply", admin(http.HandlerFunc(mailController.ApplyLanguage)))

	usersController := usercontrollers.NewUserController(usersService)
	authController := authcontrollers.NewAuthController(authService)
	// El asistente exige probar y activar el motor; este cableado le da al módulo de configuración
	// la generación artificial con la que valida la opción elegida.
	settingsService.SetProberDeIA(aiService)
	setupController := settingscontrollers.NewSetupController(settingsService)
	settingsController := settingscontrollers.NewSettingsController(settingsService)

	// Entrar y pedir el enlace son públicos: son justo los sitios por los que se pasa cuando todavía
	// no se ha entrado (docs/modules/auth.md, sección 8).
	// Los caminos de entrada, que la pantalla lee antes de que nadie haya entrado: es público y no
	// lleva ningún dato de nadie.
	mux.HandleFunc("GET /api/auth/methods", authController.Methods)
	mux.Handle("POST /api/auth/login", rateLimiter.Middleware("login", int64(cfg.LoginPerMinute), time.Minute, middleware.IPKey, nil)(http.HandlerFunc(authController.Login)))
	mux.HandleFunc("POST /api/auth/password/forgot", authController.Forgot)
	mux.HandleFunc("POST /api/auth/password/reset", authController.Reset)

	// El camino de Keycloak: los dos son públicos a propósito. El primero porque lo pide el navegador
	// antes de entrar, y el segundo porque lo llama **Keycloak**, que no lleva nuestra cabecera de
	// sesión: lo que protege la vuelta es el `state` firmado, no un token
	// (docs/modules/auth.md, secciones 5.3 y 8).
	mux.HandleFunc("GET /api/auth/keycloak/start", authController.KeycloakStart)
	mux.HandleFunc("GET /api/auth/keycloak/callback", authController.KeycloakCallback)

	// **La vista de primer arranque**: no lleva sesión —todavía no hay puerta por la que entrar— y lo
	// que la protege es el sello: en cuanto la instalación está sellada, todas contestan 409
	// (docs/primer-arranque.md, sección 6).
	mux.HandleFunc("GET /api/setup", setupController.Show)
	mux.HandleFunc("POST /api/setup/installation", setupController.SaveInstallation)
	mux.HandleFunc("POST /api/setup/entry", setupController.SaveEntry)
	mux.HandleFunc("POST /api/setup/location", setupController.SaveLocation)
	mux.HandleFunc("POST /api/setup/mail", setupController.SaveMail)
	mux.HandleFunc("POST /api/setup/ai", setupController.SaveAI)
	mux.HandleFunc("GET /api/setup/ai/models", setupController.AIModels)
	mux.HandleFunc("POST /api/setup/ai/models/{id}/download", setupController.DownloadAIModel)
	mux.HandleFunc("DELETE /api/setup/ai/models/{id}/download", setupController.CancelAIModelDownload)
	mux.HandleFunc("DELETE /api/setup/ai/models/{id}/partial", setupController.DeleteAIModelPartial)
	mux.HandleFunc("POST /api/setup/ai/models/active/test", setupController.TestActiveAIModel)
	mux.HandleFunc("POST /api/setup/ai/models/{id}/activate", setupController.ActivateAIModel)
	mux.HandleFunc("POST /api/setup/ai/models/{id}/deactivate", setupController.DeactivateAIModel)
	mux.HandleFunc("DELETE /api/setup/ai/models/{id}", setupController.DeleteAIModel)
	mux.HandleFunc("POST /api/setup/brand/logo", setupController.UploadLogo)
	mux.HandleFunc("DELETE /api/setup/brand/logo", setupController.DeleteLogo)
	mux.HandleFunc("POST /api/setup/brand/site-icon", setupController.UploadSiteIcon)
	mux.HandleFunc("DELETE /api/setup/brand/site-icon", setupController.DeleteSiteIcon)
	// Las dos pruebas de conexión del asistente: se prueba **lo que hay en pantalla**, antes de
	// guardarlo, y por eso van por `POST` con los datos en el cuerpo y no tocan la base. El candado es
	// el mismo que el del resto del asistente: sellada la instalación, contestan **409**
	// (docs/primer-arranque.md, sección 6).
	mux.HandleFunc("POST /api/setup/entry/test", setupController.TestEntry)
	mux.HandleFunc("POST /api/setup/mail/test", setupController.TestMail)
	mux.HandleFunc("POST /api/setup/finish", setupController.Finish)

	// El resto de la sesión exige haber entrado, sin mirar el papel.
	mux.Handle("GET /api/auth/me", authenticated(http.HandlerFunc(authController.Me)))
	mux.Handle("POST /api/auth/logout", authenticated(http.HandlerFunc(authController.Logout)))
	mux.Handle("POST /api/auth/password/change", authenticated(http.HandlerFunc(authController.Change)))

	// La administración de cuentas, incluida la consulta de AD, exige capacidad Admin. Los
	// buscadores operativos de personas pertenecen a tickets y no pasan por estas rutas.
	mux.Handle("POST /api/users", admin(http.HandlerFunc(usersController.Create)))
	mux.Handle("GET /api/users/directory", admin(http.HandlerFunc(usersController.SearchDirectory)))
	mux.Handle("POST /api/users/directory", admin(http.HandlerFunc(usersController.CreateDirectory)))
	mux.Handle("POST /api/users/{id}/reset-password", admin(http.HandlerFunc(usersController.ResetPassword)))
	mux.Handle("GET /api/users", admin(http.HandlerFunc(usersController.List)))
	mux.Handle("GET /api/users/{id}", admin(http.HandlerFunc(usersController.Show)))
	mux.Handle("PATCH /api/users/{id}", admin(http.HandlerFunc(usersController.Update)))
	mux.Handle("POST /api/users/{id}/deactivate", admin(http.HandlerFunc(usersController.Deactivate)))
	mux.Handle("POST /api/users/{id}/activate", admin(http.HandlerFunc(usersController.Activate)))
	mux.Handle("POST /api/users/{id}/origin", admin(http.HandlerFunc(usersController.ChangeOrigin)))

	// El perfil propio lo cambia cualquiera que haya entrado, y sólo lo suyo.
	mux.Handle("PATCH /api/users/me", authenticated(http.HandlerFunc(usersController.UpdateProfile)))
	mux.Handle("GET /api/users/me/admin-events", authenticated(http.HandlerFunc(usersController.PendingAdminEvents)))
	mux.Handle("POST /api/users/me/admin-events/{id}/acknowledge", authenticated(http.HandlerFunc(usersController.AcknowledgeAdminEvent)))

	// Los tickets. Aquí la ruta sólo exige haber entrado: **quién puede qué depende del ticket** —un
	// usuario ve el suyo y no el de otro, y no ve ningún interno—, y eso lo decide el servicio, que es
	// quien ve el ticket y a quien lo pide (docs/usuarios-y-permisos.md, sección 3).
	ticketsController := ticketcontrollers.NewTicketController(ticketsService)

	mux.Handle("GET /api/tickets", authenticated(http.HandlerFunc(ticketsController.List)))
	mux.Handle("GET /api/dashboard/summary", authenticated(http.HandlerFunc(dashboardController.Summary)))
	mux.Handle("GET /api/dashboard/export", rateLimiter.Middleware("export", int64(cfg.ExportsPerHour), time.Hour, middleware.IPKey, nil)(authenticated(http.HandlerFunc(dashboardController.Export))))
	mux.Handle("POST /api/tickets", authenticated(http.HandlerFunc(ticketsController.Create)))
	// La lista de responsables posibles: la da `tickets` para que la pantalla no tenga que llamar a
	// `/api/users` (docs/arquitectura.md, sección 4).
	mux.Handle("GET /api/tickets/assignees", authenticated(http.HandlerFunc(ticketsController.Assignees)))
	mux.Handle("GET /api/systems", authenticated(http.HandlerFunc(ticketsController.Systems)))
	mux.Handle("POST /api/systems", authenticated(http.HandlerFunc(ticketsController.CreateSystem)))
	mux.Handle("PATCH /api/systems/{id}", authenticated(http.HandlerFunc(ticketsController.UpdateSystem)))
	mux.Handle("GET /api/systems/{id}/tags", authenticated(http.HandlerFunc(ticketsController.SystemTags)))
	mux.Handle("POST /api/systems/{id}/tags", authenticated(http.HandlerFunc(ticketsController.CreateSystemTag)))
	mux.Handle("PATCH /api/systems/tags/{id}", authenticated(http.HandlerFunc(ticketsController.RenameSystemTag)))
	mux.Handle("DELETE /api/systems/tags/{id}", authenticated(http.HandlerFunc(ticketsController.DeleteSystemTag)))
	mux.Handle("GET /api/tickets/types", authenticated(http.HandlerFunc(ticketsController.TicketTypes)))
	mux.Handle("PUT /api/tickets/types", admin(http.HandlerFunc(ticketsController.UpdateTicketTypes)))
	mux.Handle("GET /api/tickets/{number}", authenticated(http.HandlerFunc(ticketsController.Show)))
	mux.Handle("PATCH /api/tickets/{number}", authenticated(http.HandlerFunc(ticketsController.Update)))
	mux.Handle("PATCH /api/tickets/{number}/actions/priority", authenticated(http.HandlerFunc(ticketsController.Priority)))
	mux.Handle("POST /api/tickets/{number}/assign", authenticated(http.HandlerFunc(ticketsController.Assign)))
	mux.Handle("POST /api/tickets/{number}/state", authenticated(http.HandlerFunc(ticketsController.State)))
	mux.Handle("POST /api/tickets/{number}/escalate", authenticated(http.HandlerFunc(ticketsController.Escalate)))
	mux.Handle("POST /api/tickets/{number}/reopen", authenticated(http.HandlerFunc(ticketsController.Reopen)))
	mux.Handle("POST /api/tickets/{number}/reclassify", admin(http.HandlerFunc(ticketsController.Reclassify)))
	// La mejora de borradores pertenece a `tickets`, no a `ai`: la pantalla sólo habla con la API
	// de su módulo y `tickets` aplica permisos y construye el contexto autorizado.
	aiMinuteLimit := rateLimiter.Middleware("ai-minute", int64(cfg.AIPerMinute), time.Minute, middleware.AccountKey, nil)
	aiDayLimit := rateLimiter.Middleware("ai-day", int64(cfg.AIPerDay), 24*time.Hour, middleware.AccountKey, nil)
	mux.Handle("POST /api/tickets/{number}/writing/improve", authenticatedLimited(aiDayLimit(http.HandlerFunc(ticketsController.ImproveWriting)), aiMinuteLimit))
	// El catálogo de categorías y las etiquetas (docs/modules/tickets.md, decisiones 64 a 68). Los
	// caminos literales `categories` y `tags` **no chocan con `{number}`**: el enrutador de Go 1.22
	// elige el patrón más específico, y un segmento literal gana a un comodín.
	mux.Handle("GET /api/tickets/categories", authenticated(http.HandlerFunc(ticketsController.ListCategories)))
	mux.Handle("POST /api/tickets/categories", admin(http.HandlerFunc(ticketsController.CreateCategory)))
	mux.Handle("PATCH /api/tickets/categories/{id}", admin(http.HandlerFunc(ticketsController.RenameCategory)))
	mux.Handle("POST /api/tickets/categories/{id}/state", admin(http.HandlerFunc(ticketsController.CategoryState)))
	// Las subcategorías: el segundo nivel del catálogo. Se crean dentro de su categoría y se
	// renombran/retiran por su propio identificador. Todo el mantenimiento es del Administrador.
	mux.Handle("POST /api/tickets/categories/{id}/subcategories", admin(http.HandlerFunc(ticketsController.CreateSubcategory)))
	mux.Handle("PATCH /api/tickets/subcategories/{id}", admin(http.HandlerFunc(ticketsController.RenameSubcategory)))
	mux.Handle("POST /api/tickets/subcategories/{id}/state", admin(http.HandlerFunc(ticketsController.SubcategoryState)))
	mux.Handle("GET /api/tickets/tags", authenticated(http.HandlerFunc(ticketsController.Tags)))
	// El mantenimiento de las etiquetas: el catálogo se crea, se renombra —y el cambio vale para todos
	// los tickets que la llevan— y se retira —y se quita de ellos— (docs/modules/tickets.md, decisión
	// 72). El `{tag}` de la ruta es el nombre normalizado, que es único en el catálogo, y va en un
	// segmento: una etiqueta nunca lleva barra, así que no se come nada de la ruta.
	mux.Handle("POST /api/tickets/tags", admin(http.HandlerFunc(ticketsController.CreateTag)))
	mux.Handle("PATCH /api/tickets/tags/{tag}", admin(http.HandlerFunc(ticketsController.RenameTag)))
	mux.Handle("DELETE /api/tickets/tags/{tag}", admin(http.HandlerFunc(ticketsController.DeleteTag)))
	// Los observadores se añaden de dos maneras —una mención en un comentario o el botón de la ficha
	// desde el 2026-09-28— y las dos dejan lo mismo. Añadir y quitar son de Soporte y Desarrollo
	// (decisión 63), y el servicio comprueba las dos cosas: quién lo pide y que la cuenta valga.
	// **El `{id}` de la ruta de quitar es el identificador de la cuenta**, no el de la fila de la
	// tabla: quien se quita del ticket es una persona, y la fila es cosa de dentro
	// (`docs/modules/tickets.md`, decisiones 63 y 74).
	mux.Handle("POST /api/tickets/{number}/observers", authenticated(http.HandlerFunc(ticketsController.AddObserver)))
	mux.Handle("DELETE /api/tickets/{number}/observers/{id}", authenticated(http.HandlerFunc(ticketsController.RemoveObserver)))
	commentLimit := rateLimiter.Middleware("comment", int64(cfg.CommentsPerMinute), time.Minute, middleware.AccountKey, nil)
	mux.Handle("POST /api/tickets/{number}/comments", authenticatedLimited(http.HandlerFunc(ticketsController.Comment), commentLimit))
	mux.Handle("PATCH /api/tickets/{number}/comments/{id}", authenticated(http.HandlerFunc(ticketsController.EditComment)))
	mux.Handle("DELETE /api/tickets/{number}/comments/{id}", authenticated(http.HandlerFunc(ticketsController.DeleteComment)))
	attachmentLimit := rateLimiter.Middleware("attachment-bytes", int64(cfg.AttachmentBytesPerDay), 24*time.Hour, middleware.IPKey, middleware.ContentLengthCost)
	mux.Handle("POST /api/tickets/{number}/attachments", attachmentLimit(authenticated(http.HandlerFunc(ticketsController.Upload))))
	mux.Handle("GET /api/tickets/{number}/attachments/{id}", authenticated(http.HandlerFunc(ticketsController.Download)))

	// La configuración de la instalación y su marca. Lo que ve un administrador va detrás de `admin`.
	mux.Handle("GET /api/settings", admin(http.HandlerFunc(settingsController.Show)))
	mux.Handle("PUT /api/settings", admin(http.HandlerFunc(settingsController.Update)))
	mux.Handle("POST /api/settings/brand/logo", admin(http.HandlerFunc(settingsController.UploadLogo)))
	mux.Handle("POST /api/settings/brand/site-icon", admin(http.HandlerFunc(settingsController.UploadSiteIcon)))
	// Las dos pruebas de conexión: se prueba **lo que hay en pantalla**, antes de guardarlo, y por eso
	// van por `POST` con la configuración en el cuerpo y no leen nada de la base
	// (docs/modules/settings.md, sección 5.8).
	mux.Handle("POST /api/settings/directory/test", admin(http.HandlerFunc(settingsController.TestDirectory)))
	mux.Handle("POST /api/settings/keycloak/test", admin(http.HandlerFunc(settingsController.TestKeycloak)))
	mux.Handle("POST /api/settings/mail/test", admin(http.HandlerFunc(settingsController.TestMail)))
	// La prueba del motor de IA: pregunta a su comprobación de salud la dirección que se le manda, o
	// la que hay guardada si no llega ninguna (docs/modules/ai.md).
	mux.Handle("POST /api/settings/ai/test", admin(http.HandlerFunc(settingsController.TestAI)))
	mux.Handle("GET /api/settings/ai", admin(http.HandlerFunc(settingsController.AIConfiguration)))
	mux.Handle("POST /api/settings/ai/activate", admin(http.HandlerFunc(settingsController.ActivateAI)))
	mux.Handle("GET /api/settings/ai/models", admin(http.HandlerFunc(settingsController.AIModels)))
	mux.Handle("POST /api/settings/ai/models/{id}/download", admin(http.HandlerFunc(settingsController.DownloadAIModel)))
	mux.Handle("DELETE /api/settings/ai/models/{id}/download", admin(http.HandlerFunc(settingsController.CancelAIModelDownload)))
	mux.Handle("DELETE /api/settings/ai/models/{id}/partial", admin(http.HandlerFunc(settingsController.DeleteAIModelPartial)))
	mux.Handle("POST /api/settings/ai/models/active/test", admin(http.HandlerFunc(settingsController.TestActiveAIModel)))
	mux.Handle("POST /api/settings/ai/models/{id}/activate", admin(http.HandlerFunc(settingsController.ActivateAIModel)))
	mux.Handle("POST /api/settings/ai/models/{id}/deactivate", admin(http.HandlerFunc(settingsController.DeactivateAIModel)))
	mux.Handle("DELETE /api/settings/ai/models/{id}", admin(http.HandlerFunc(settingsController.DeleteAIModel)))
	mux.Handle("DELETE /api/settings/brand/logo", admin(http.HandlerFunc(settingsController.DeleteLogo)))
	mux.Handle("DELETE /api/settings/brand/site-icon", admin(http.HandlerFunc(settingsController.DeleteSiteIcon)))

	// Y la marca que necesita la aplicación **antes de que nadie entre**: el color institucional y el
	// logo. Son públicos a propósito, y sólo devuelven la marca de la institución
	// (docs/modules/settings.md, sección 5.4).
	mux.HandleFunc("GET /api/settings/brand", settingsController.Brand)
	mux.HandleFunc("GET /api/settings/brand/logo", settingsController.LogoFile)
	mux.HandleFunc("GET /api/settings/brand/site-icon", settingsController.SiteIconFile)

	return serve(cfg, middleware.Chain(mux, aiConfigured, middleware.Recover), func() error {
		// Se para la cola del motor antes de cerrar la base: un trabajo a medias escribiría en una conexión
		// cerrada.
		aiService.Parar()
		return sqlDB.Close()
	})
}

func serve(cfg config.Config, handler http.Handler, cleanup func() error) error {
	server := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// El servidor escucha en una goroutine para que main pueda esperar la señal de parada.
	serverErrors := make(chan error, 1)
	go func() {
		logs.LogSuccess("escuchando en el puerto " + cfg.AppPort)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		return fmt.Errorf("el servidor se detuvo: %w", err)
	case signalReceived := <-stop:
		logs.LogWarning("señal recibida (" + signalReceived.String() + "): cerrando")
	}

	// Se deja terminar las peticiones en curso antes de salir.
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("no se pudo cerrar el servidor con orden: %w", err)
	}

	if err := cleanup(); err != nil {
		return fmt.Errorf("no se pudo cerrar la conexión a la base de datos: %w", err)
	}

	logs.LogSuccess("backend detenido")
	return nil
}

// aiConfigurationRoute is the minimal surface that remains available while a sealed installation
// is being upgraded to the mandatory AI configuration.
func aiConfigurationRoute(path string) bool {
	return path == "/api/health" || path == "/api/setup" ||
		strings.HasPrefix(path, "/api/auth/") || strings.HasPrefix(path, "/api/settings")
}

// loadIdentity resuelve el `sub` de un token en la cuenta que hay detrás.
//
// Se lee la cuenta **en cada petición**, que es lo que hace que desactivar a alguien o cambiarle el
// papel surta efecto al instante, sin esperar a que caduque su token
// (docs/usuarios-y-permisos.md, sección 6).
//
// La cuenta de fábrica no se busca en la base: no está allí. Su token lleva el sujeto `admin` y su
// identidad sale de la configuración (docs/usuarios-y-permisos.md, sección 8).
func loadIdentity(users *userservices.Service) auth.IdentityLoader {
	return func(_ context.Context, subject string) (auth.Identity, error) {
		if subject == auth.FactorySubject {
			return auth.FactoryIdentity(), nil
		}

		id, err := strconv.ParseInt(subject, 10, 64)
		if err != nil {
			// Un sujeto que no es un identificador ni la cuenta de fábrica: el token no vale.
			return auth.Identity{}, auth.ErrIdentityNotFound
		}

		account, err := users.ByID(id)
		if errors.Is(err, auth.ErrAccountNotFound) {
			return auth.Identity{}, auth.ErrIdentityNotFound
		}
		if err != nil {
			return auth.Identity{}, err
		}

		// Desactivada es lo mismo que no existir: para quien la usa, su sesión ya no vale.
		if !account.IsActive {
			return auth.Identity{}, auth.ErrIdentityNotFound
		}

		identity := account.Identity()
		events, err := users.AdminEvents(account.ID, true)
		if err != nil {
			return auth.Identity{}, err
		}
		if len(events) > 0 {
			event := events[len(events)-1]
			identity.AdminEvent = &auth.AdminNotice{
				ID: event.ID, Action: event.Action, Actor: event.ActorLabel,
				CreatedAt: event.CreatedAt.UTC().Format(time.RFC3339),
			}
		}
		return identity, nil
	}
}

type databasePinger interface {
	PingContext(context.Context) error
}

type schemaProbe func(context.Context) (bool, error)

func pendingSchemaHandler(db databasePinger, schema schemaProbe) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health(db, schema))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "errorKey": "database.schema_pending"})
	})
	return mux
}

// health comprueba que el proceso responde, que PostgreSQL acepta conexiones y que
// ya tiene el esquema mínimo. La ausencia del esquema tiene una respuesta propia para
// distinguir una migración pendiente de una caída de la base.
func health(db databasePinger, schema schemaProbe) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		// La comprobación termina por su propio plazo. Un cliente de monitoreo puede cerrar
		// la conexión al enviar la petición; eso no debe cancelar ni dañar la conexión SQL.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			logs.LogError("health: la base de datos no responde: " + err.Error())
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "database": "error"})
			return
		}
		ready, err := schema(ctx)
		if err != nil {
			logs.LogError("health: no se pudo comprobar el esquema: " + err.Error())
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "database": "error"})
			return
		}
		if !ready {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "errorKey": "database.schema_pending"})
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "ok"})
	}
}

// instalacionesDeLaConfiguracion es el cableado entre el módulo de configuración y los módulos que
// necesitan saber **cómo es esta instalación**: su dirección pública y su zona horaria. Cada módulo
// declara lo que necesita (`Instalacion`, `Enlaces`) y aquí se le da, sin que ninguno importe al otro
// (docs/arquitectura.md, sección 4).
type instalacionesDeLaConfiguracion struct {
	settings *settingsservices.Service
}

func (i instalacionesDeLaConfiguracion) DireccionPublica() string {
	return i.settings.DireccionPublica()
}

func (i instalacionesDeLaConfiguracion) ZonaHoraria() string { return i.settings.ZonaHoraria() }

func (i instalacionesDeLaConfiguracion) Language() (string, error) { return i.settings.Language() }

// AI traduce el motor de la configuración al tipo que declara el módulo de IA, y **dice si hay uno
// puesto**: en falso, el módulo de IA usa el respaldo del entorno, que es como funcionaba antes
// (docs/modules/ai.md).
func (i instalacionesDeLaConfiguracion) AI() (aiservices.AIDatos, error) {
	motor, err := i.settings.AI()
	if err != nil {
		return aiservices.AIDatos{}, err
	}

	return aiservices.AIDatos{
		URL: motor.URL, Modelo: motor.Modelo, Hay: motor.Hay, Mode: motor.Mode, Provider: motor.Provider,
		AuthType: motor.AuthType, AuthHeader: motor.AuthHeader, Credential: motor.Credential,
		Language: motor.Language,
	}, nil
}

// SMTP traduce el correo saliente de la configuración al tipo que declara el módulo de correo, y
// **dice si hay alguno puesto**: en falso, el remitente usa el del entorno.
func (i instalacionesDeLaConfiguracion) SMTP() (services.CorreoSaliente, bool) {
	correo, err := i.settings.SMTP()
	if err != nil || !correo.Set {
		return services.CorreoSaliente{}, false
	}

	return services.CorreoSaliente{
		Host:             correo.Host,
		Port:             correo.Port,
		SecurityMode:     correo.SecurityMode,
		InsecureAccepted: correo.InsecureAccepted,
		User:             correo.User,
		Password:         correo.Password,
		FromName:         correo.FromName,
		FromEmail:        correo.FromEmail,
	}, true
}
