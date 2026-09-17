package handler

import (
	"dental-app/internal/core/domain"
	"dental-app/internal/core/ports"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// PublicHandler expone endpoints sin autenticación para el landing page.
type PublicHandler struct {
	serviceSvc     ports.ServiceService
	patientSvc     ports.PatientService
	appointmentSvc ports.AppointmentService
	consentRepo    ports.DataConsentRepository
	referralRepo   ports.ReferralGraphRepository
}

func NewPublicHandler(
	serviceSvc ports.ServiceService,
	patientSvc ports.PatientService,
	appointmentSvc ports.AppointmentService,
	consentRepo ports.DataConsentRepository,
	referralRepo ports.ReferralGraphRepository,
) *PublicHandler {
	return &PublicHandler{
		serviceSvc:     serviceSvc,
		patientSvc:     patientSvc,
		appointmentSvc: appointmentSvc,
		consentRepo:    consentRepo,
		referralRepo:   referralRepo,
	}
}

// maskedPatientResponse es la respuesta pública con PII enmascarada (ISO 27001 A.8.11).
// Incluye has_consent para que el frontend sepa si debe mostrar el checkbox Ley 1581.
type maskedPatientResponse struct {
	FirstName   string  `json:"first_name"`
	LastName    string  `json:"last_name"`
	Phone       string  `json:"phone"`
	Email       string  `json:"email"`
	Exists      bool    `json:"exists"`
	HasConsent  bool    `json:"has_consent"`
	ConsentDate *string `json:"consent_date,omitempty"` // fecha legible para mostrar en UI
	// HasReferrer indica si el paciente YA tiene un referidor asignado en el grafo.
	// El landing usa esto para OCULTAR el campo "¿Quién te recomendó?": si ya
	// tiene referidor (set-once), no tiene sentido volver a preguntarlo.
	// Solo un booleano por privacidad — nunca se expone el nombre del referidor.
	HasReferrer bool `json:"has_referrer"`
	// IsActive indica si el paciente está habilitado para agendar en línea. Es false
	// cuando el paciente está fallecido o anonimizado. Deliberadamente NO revela el
	// motivo (Ley 1581 / ISO 27001): el landing solo sabe que no está habilitado.
	IsActive bool `json:"is_active"`
}

// maskName enmascara un nombre dejando el primer y último carácter visibles.
// "Manuel" → "M****l", "Ana" → "A*a", "Jo" → "J*"
func maskName(s string) string {
	runes := []rune(s)
	n := len(runes)
	if n == 0 {
		return ""
	}
	if n == 1 {
		return string(runes[0])
	}
	if n == 2 {
		return string(runes[0]) + "*"
	}
	return string(runes[0]) + strings.Repeat("*", n-2) + string(runes[n-1])
}

// maskPhone enmascara un teléfono dejando los primeros 3 y últimos 2 dígitos.
// "3226520483" → "322****83"
func maskPhone(s string) string {
	n := utf8.RuneCountInString(s)
	if n <= 5 {
		return strings.Repeat("*", n)
	}
	runes := []rune(s)
	middle := strings.Repeat("*", n-5)
	return string(runes[:3]) + middle + string(runes[n-2:])
}

// maskEmail enmascara el email dejando los primeros 2 chars del usuario y el dominio completo.
// "usuario@gmail.com" → "us***@gmail.com"
func maskEmail(s string) string {
	at := strings.Index(s, "@")
	if at < 0 {
		return "***"
	}
	user := []rune(s[:at])
	domain := s[at:] // incluye el @
	if len(user) <= 2 {
		return string(user) + "***" + domain
	}
	return string(user[:2]) + strings.Repeat("*", len(user)-2) + domain
}

// GetServices maneja GET /api/v1/public/services
// Retorna únicamente los servicios activos para mostrar en el landing page.
func (h *PublicHandler) GetServices(c *gin.Context) {
	services, err := h.serviceSvc.List()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, services)
}

// FindPatientByDocument maneja GET /api/v1/public/patients/document/:document_number
// Retorna datos enmascarados (ISO 27001 A.8.11) e indica si ya tiene consentimiento Ley 1581.
func (h *PublicHandler) FindPatientByDocument(c *gin.Context) {
	documentNumber := c.Param("document_number")

	patient, err := h.patientSvc.FindByDocument(documentNumber)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "paciente no encontrado"})
		return
	}

	// Verificar si ya tiene consentimiento previo registrado
	hasConsent := false
	var consentDate *string
	if consent, err := h.consentRepo.FindByDocument(documentNumber); err == nil && consent != nil {
		hasConsent = true
		formatted := consent.AceptadoAt.Format("02/01/2006")
		consentDate = &formatted
	}

	// Verificar si ya tiene referidor en el grafo (set-once). No es fatal:
	// si Arango no responde, se asume que no tiene y el campo se mostrará.
	hasReferrer := false
	if h.referralRepo != nil {
		if status, err := h.referralRepo.GetPatientReferralStatus(documentNumber); err == nil && status != nil {
			hasReferrer = status.ReferredByName != ""
		}
	}

	// Un paciente fallecido (o anonimizado) queda inactivo: no habilitado para
	// agendar en línea. El motivo NO se expone (solo el booleano is_active).
	isActive := patient.AnonymizedAt == nil && !patient.IsDeceased

	c.JSON(http.StatusOK, maskedPatientResponse{
		FirstName:   maskName(patient.FirstName),
		LastName:    maskName(patient.LastName),
		Phone:       maskPhone(patient.Phone),
		Email:       maskEmail(patient.Email),
		Exists:      true,
		HasConsent:  hasConsent,
		ConsentDate: consentDate,
		HasReferrer: hasReferrer,
		IsActive:    isActive,
	})
}

// RequestAppointment maneja POST /api/v1/public/appointments
// Crea una solicitud de cita desde la landing page sin autenticación.
// Seguridad: status siempre "pending", specialist nunca asignado, end_time calculado automáticamente.
// Legal: requiere consentimiento explícito Ley 1581 — cita y consentimiento son atómicos.
func (h *PublicHandler) RequestAppointment(c *gin.Context) {
	var req domain.PublicAppointmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos incompletos: " + err.Error()})
		return
	}

	// Capturar IP real (detrás de proxy/Railway) y User-Agent para registro de consentimiento
	ip := c.GetHeader("X-Forwarded-For")
	if ip == "" {
		ip = c.ClientIP()
	} else {
		// X-Forwarded-For puede tener múltiples IPs separadas por coma — tomar la primera (origen real)
		if idx := strings.Index(ip, ","); idx != -1 {
			ip = strings.TrimSpace(ip[:idx])
		}
	}
	req.IPAddress = ip
	req.UserAgent = c.GetHeader("User-Agent")

	app, err := h.appointmentSvc.ScheduleFromWeb(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":        "Solicitud de cita recibida. Te contactaremos para confirmar.",
		"appointment_id": app.ID,
		"start_time":     app.StartTime,
		"end_time":       app.EndTime,
		"status":         app.Status,
	})
}

// GetAvailableSlots retorna los horarios libres para un servicio en una fecha.
// GET /api/v1/public/available-slots?date=2026-05-04&service_id=1
func (h *PublicHandler) GetAvailableSlots(c *gin.Context) {
	dateStr := strings.TrimSpace(c.Query("date"))
	if dateStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "parámetro 'date' requerido (YYYY-MM-DD)"})
		return
	}

	serviceIDStr := c.Query("service_id")
	serviceID64, err := strconv.ParseUint(serviceIDStr, 10, 32)
	if err != nil || serviceID64 == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "parámetro 'service_id' requerido"})
		return
	}

	result, err := h.appointmentSvc.GetAvailableSlots(dateStr, uint(serviceID64))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, result)
}
