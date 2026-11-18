package utils

import (
	"bytes"
	"dental-app/internal/core/domain"
	"fmt"
	"time"

	"github.com/jung-kurt/gofpdf"
)

// Paleta alineada con el panel de administración y la landing.
type rgb struct{ r, g, b int }

var (
	colNavy   = rgb{15, 42, 71}    // #0F2A47
	colAccent = rgb{14, 116, 144}  // #0E7490
	colTeal   = rgb{63, 212, 197}  // #3FD4C5 (marca)
	colInk    = rgb{30, 41, 59}    // texto principal
	colMuted  = rgb{100, 116, 139} // texto secundario
	colLine   = rgb{226, 232, 240} // bordes
	colSoft   = rgb{243, 248, 250} // fondo de tarjetas
)

const (
	pdfPageW    = 210.0
	pdfPageH    = 297.0
	pdfML       = 16.0
	pdfMR       = 16.0
	pdfContentW = pdfPageW - pdfML - pdfMR
	pdfHeaderH  = 34.0
	pdfFooterH  = 14.0
	pdfFooterY  = pdfPageH - pdfFooterH
	pdfContentY = pdfHeaderH + 8.0
	pdfLogoPath = "assets/logo-dentaljc.png"
)

func fill(f *gofpdf.Fpdf, c rgb) { f.SetFillColor(c.r, c.g, c.b) }
func draw(f *gofpdf.Fpdf, c rgb) { f.SetDrawColor(c.r, c.g, c.b) }
func text(f *gofpdf.Fpdf, c rgb) { f.SetTextColor(c.r, c.g, c.b) }
func resetLine(f *gofpdf.Fpdf)   { draw(f, colLine); f.SetLineWidth(0.2) }

// drawHeader: encabezado claro con el logo, contacto a la derecha y franja de marca.
func drawHeader(f *gofpdf.Fpdf, tr func(string) string) {
	f.Image(pdfLogoPath, pdfML, 8, 58, 0, false, "", 0, "")

	f.SetFont("Helvetica", "B", 8)
	text(f, colNavy)
	f.SetXY(pdfPageW-pdfMR-80, 10)
	f.CellFormat(80, 4.5, tr("Técnica Dental JC"), "", 1, "R", false, 0, "")
	f.SetFont("Helvetica", "", 7.5)
	text(f, colMuted)
	f.SetX(pdfPageW - pdfMR - 80)
	f.CellFormat(80, 4.2, "Cali, Valle del Cauca - Colombia", "", 1, "R", false, 0, "")
	f.SetX(pdfPageW - pdfMR - 80)
	f.CellFormat(80, 4.2, "Tel: 317 819 3836", "", 1, "R", false, 0, "")

	// Franja de marca: azul marino con tramo turquesa
	fill(f, colNavy)
	f.Rect(0, pdfHeaderH-2.2, pdfPageW, 2.2, "F")
	fill(f, colTeal)
	f.Rect(0, pdfHeaderH-2.2, 46, 2.2, "F")

	text(f, colInk)
	resetLine(f)
}

func drawFooter(f *gofpdf.Fpdf, tr func(string) string) {
	draw(f, colLine)
	f.SetLineWidth(0.3)
	f.Line(pdfML, pdfFooterY, pdfPageW-pdfMR, pdfFooterY)

	f.SetFont("Helvetica", "", 7)
	text(f, colMuted)
	f.SetXY(pdfML, pdfFooterY+3.5)
	f.CellFormat(130, 4, tr("Documento confidencial · uso interno de Técnica Dental JC"), "", 1, "L", false, 0, "")
	f.SetX(pdfML)
	f.CellFormat(130, 4, fmt.Sprintf("Generado el %s", time.Now().Format("02/01/2006 15:04")), "", 0, "L", false, 0, "")

	f.SetFont("Helvetica", "B", 7.5)
	text(f, colAccent)
	f.SetXY(pdfPageW-pdfMR-40, pdfFooterY+3.5)
	f.CellFormat(40, 4, fmt.Sprintf(tr("Página %d de {nb}"), f.PageNo()), "", 0, "R", false, 0, "")

	text(f, colInk)
	resetLine(f)
}

func GenerateHistoryPDF(history domain.MedicalHistory) ([]byte, error) {
	f := gofpdf.New("P", "mm", "A4", "")
	f.SetMargins(pdfML, pdfContentY, pdfMR)
	f.SetAutoPageBreak(false, 0) // los saltos de página se manejan a mano
	f.AliasNbPages("{nb}")
	tr := f.UnicodeTranslatorFromDescriptor("")

	f.SetHeaderFunc(func() { drawHeader(f, tr); f.SetY(pdfContentY) })
	f.SetFooterFunc(func() { drawFooter(f, tr) })

	// --- Datos ---
	patientName, patientDoc := "N/A", "N/A"
	if history.Appointment.Patient.ID != 0 {
		patientName = tr(fmt.Sprintf("%s %s", history.Appointment.Patient.FirstName, history.Appointment.Patient.LastName))
		patientDoc = history.Appointment.Patient.DocumentNumber
	}
	doctorName, doctorLicense, doctorSpecialty := "N/A", "N/A", "N/A"
	if history.Appointment.Specialist.ID != 0 {
		doctorName = tr(fmt.Sprintf("%s %s", history.Appointment.Specialist.FirstName, history.Appointment.Specialist.LastName))
		doctorLicense = history.Appointment.Specialist.LicenseNumber
		doctorSpecialty = tr(history.Appointment.Specialist.Specialty)
	}
	consultDate := "N/A"
	if !history.Appointment.StartTime.IsZero() {
		consultDate = history.Appointment.StartTime.Format("02/01/2006 15:04")
	}
	serviceName := "Servicio"
	if history.Appointment.Service.Name != "" {
		serviceName = tr(history.Appointment.Service.Name)
	}
	nextAppt := ""
	if history.NextAppointmentDate != nil && !history.NextAppointmentDate.IsZero() {
		nextAppt = history.NextAppointmentDate.Format("02/01/2006")
	}

	f.AddPage()

	// ========================
	// TÍTULO
	// ========================
	y := f.GetY()
	f.SetFont("Helvetica", "B", 20)
	text(f, colNavy)
	f.SetXY(pdfML, y)
	f.Cell(100, 9, tr("Historia clínica"))

	f.SetFont("Helvetica", "", 10)
	text(f, colAccent)
	f.SetXY(pdfML, y+10)
	f.Cell(110, 5, serviceName)

	// Chips de referencia y fecha (derecha)
	chip := func(cy float64, label, value string) {
		w := 58.0
		x := pdfPageW - pdfMR - w
		fill(f, colSoft)
		draw(f, colLine)
		f.SetLineWidth(0.25)
		f.RoundedRect(x, cy, w, 8.2, 2.2, "1234", "FD")
		f.SetFont("Helvetica", "B", 6.5)
		text(f, colMuted)
		f.SetXY(x+3, cy+2)
		f.Cell(18, 4.2, label)
		f.SetFont("Helvetica", "B", 8.5)
		text(f, colNavy)
		f.SetXY(x+20, cy+2)
		f.CellFormat(w-23, 4.2, value, "", 0, "R", false, 0, "")
	}
	chip(y, "REF.", fmt.Sprintf("#%d", history.AppointmentID))
	chip(y+10, "FECHA", consultDate)

	f.SetY(y + 24)

	// ========================
	// TARJETAS PACIENTE / PROFESIONAL
	// ========================
	y = f.GetY()
	gap := 6.0
	colW := (pdfContentW - gap) / 2

	card := func(x float64, title string, rows [][2]string) float64 {
		rowH := 7.4
		h := 11.0 + float64(len(rows))*rowH + 2.0
		fill(f, colSoft)
		draw(f, colLine)
		f.SetLineWidth(0.25)
		f.RoundedRect(x, y, colW, h, 3, "1234", "FD")
		fill(f, colAccent)
		f.RoundedRect(x, y+4, 1.6, h-8, 0.8, "1234", "F")

		f.SetFont("Helvetica", "B", 7.5)
		text(f, colAccent)
		f.SetXY(x+6, y+4)
		f.Cell(colW-10, 4, title)
		for i, row := range rows {
			ry := y + 11.5 + float64(i)*rowH
			f.SetFont("Helvetica", "", 7.5)
			text(f, colMuted)
			f.SetXY(x+6, ry)
			f.Cell(24, 4, row[0])
			f.SetFont("Helvetica", "B", 9)
			text(f, colInk)
			f.SetXY(x+30, ry-0.3)
			f.CellFormat(colW-34, 4.6, row[1], "", 0, "L", false, 0, "")
		}
		return h
	}
	lh := card(pdfML, "PACIENTE", [][2]string{
		{"Nombre", patientName},
		{"Documento", patientDoc},
		{"ID", fmt.Sprintf("#%d", history.PatientID)},
	})
	rh := card(pdfML+colW+gap, tr("PROFESIONAL TRATANTE"), [][2]string{
		{"Dr(a).", doctorName},
		{"Licencia", doctorLicense},
		{"Especialidad", doctorSpecialty},
	})
	if rh > lh {
		lh = rh
	}
	f.SetY(y + lh + 9)

	// ========================
	// SECCIONES CLÍNICAS
	// ========================
	const lineH = 5.4
	const padY = 4.0
	bottom := pdfFooterY - 6

	section := func(title, content string, accent rgb) {
		if content == "" {
			return
		}
		// El título nunca queda solo al final de la página
		if f.GetY()+10+lineH*2+padY*2 > bottom {
			f.AddPage()
		}
		sy := f.GetY()
		fill(f, accent)
		f.RoundedRect(pdfML, sy+0.6, 3, 5, 1, "1234", "F")
		f.SetFont("Helvetica", "B", 10)
		text(f, colNavy)
		f.SetXY(pdfML+6, sy)
		f.Cell(pdfContentW-6, 6.2, tr(title))
		f.SetY(sy + 9)

		f.SetFont("Helvetica", "", 9.5)
		lines := f.SplitLines([]byte(tr(content)), pdfContentW-14)
		i := 0
		for i < len(lines) {
			avail := bottom - f.GetY() - padY*2
			n := int(avail / lineH)
			if n < 2 {
				f.AddPage()
				f.SetFont("Helvetica", "", 9.5)
				continue
			}
			if n > len(lines)-i {
				n = len(lines) - i
			}
			by := f.GetY()
			bh := float64(n)*lineH + padY*2
			fill(f, colSoft)
			draw(f, colLine)
			f.SetLineWidth(0.25)
			f.RoundedRect(pdfML, by, pdfContentW, bh, 2.5, "1234", "FD")
			fill(f, accent)
			f.Rect(pdfML+0.2, by+2.5, 1.4, bh-5, "F")
			text(f, colInk)
			for k := 0; k < n; k++ {
				f.SetXY(pdfML+7, by+padY+float64(k)*lineH)
				f.CellFormat(pdfContentW-14, lineH, string(lines[i+k]), "", 0, "L", false, 0, "")
			}
			i += n
			f.SetY(by + bh)
			if i < len(lines) {
				f.AddPage()
				f.SetFont("Helvetica", "", 9.5)
			}
		}
		f.SetY(f.GetY() + 8)
	}

	section("Diagnóstico", history.Diagnosis, colAccent)
	section("Procedimiento realizado", history.Treatment, colNavy)
	section("Notas y observaciones", history.DoctorNotes, colAccent)
	if history.Attachments != "" {
		section("Adjuntos y referencias", history.Attachments, colNavy)
	}
	if nextAppt != "" {
		section("Próxima cita", fmt.Sprintf("Fecha programada: %s", nextAppt), colTeal)
	}

	var buf bytes.Buffer
	if err := f.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
