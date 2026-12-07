// Package i18n provides the application's message catalog.
package i18n

import (
	"fmt"
	"os"
	"strings"
)

type Locale string

func Detect(override string) Locale {
	if override != "" && override != "auto" {
		return fromTag(override)
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(key); value != "" {
			if value == "C" || value == "POSIX" || strings.HasPrefix(value, "C.") {
				return "en"
			}
			if language := os.Getenv("LANGUAGE"); language != "" && key != "LC_ALL" {
				return fromTag(strings.Split(language, ":")[0])
			}
			return fromTag(value)
		}
	}
	return "en"
}
func fromTag(tag string) Locale {
	if strings.HasPrefix(strings.ToLower(tag), "es") {
		return "es"
	}
	return "en"
}
func (l Locale) Text(key string, args ...any) string {
	pair, ok := catalog[key]
	if !ok {
		return key
	}
	s := pair[0]
	if l == "es" {
		s = pair[1]
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

var catalog = map[string][2]string{
	"refresh_failed":  {"Could not notify the tray to refresh:", "No se pudo avisar a la bandeja que actualice su estado:"},
	"checking":        {"Checking for updates…", "Buscando actualizaciones…"},
	"available":       {"%d updates available", "%d actualizaciones disponibles"},
	"current":         {"Your system is up to date", "Tu sistema está actualizado"},
	"failed":          {"Some sources could not be checked", "No se pudieron consultar algunas fuentes"},
	"open":            {"Open updater", "Abrir actualizador"},
	"check":           {"Check for updates", "Buscar actualizaciones"},
	"quit":            {"Quit", "Salir"},
	"repos":           {"Enabled repositories", "Repositorios habilitados"},
	"updates":         {"Available updates", "Actualizaciones disponibles"},
	"prompt":          {"Update now? [y/N]: ", "¿Actualizar ahora? [s/N]: "},
	"cancel":          {"Update cancelled.", "Actualización cancelada."},
	"partial":         {"The list is incomplete. Fix the errors and try again before updating.", "La lista está incompleta. Corregí los errores y volvé a intentar antes de actualizar."},
	"done":            {"Update commands completed successfully.", "Los comandos de actualización finalizaron correctamente."},
	"press":           {"Press Enter to close…", "Presioná Enter para cerrar…"},
	"flatpak_missing": {"Flatpak is not installed; skipping it.", "Flatpak no está instalado; se omite."},
	"columns":         {"PACKAGE / REF\tVERSION\tSOURCE\tSCOPE", "PAQUETE / REF\tVERSIÓN\tORIGEN\tÁMBITO"},
	"busy":            {"Another fedora-update operation is running.", "Ya hay otra operación de fedora-update en ejecución."},
	"waiting_check":   {"Waiting for the current update check to finish…", "Esperando a que termine la consulta de actualizaciones…"},
	"key_explanation": {"DNF needs approval to import a repository signing key into your metadata cache. DNF will display the fingerprint for review; signature verification remains enabled. No packages will be installed during this step.", "DNF necesita autorización para importar una clave de repositorio en tu caché de metadatos. DNF mostrará la huella para que la revises; la verificación de firmas seguirá habilitada. Este paso no instala paquetes."},
	"key_prompt":      {"Refresh repository metadata interactively? [y/N]: ", "¿Refrescar los metadatos de los repositorios de forma interactiva? [s/N]: "},
	"key_required":    {"A repository signing key needs approval. Open the updater to review it.", "Una clave de repositorio necesita autorización. Abrí el actualizador para revisarla."},
	"unsupported":     {"This app requires a traditional Fedora installation with DNF. Atomic desktops (Silverblue, Kinoite, etc.) are not supported.", "Esta app requiere Fedora tradicional con DNF. Los escritorios Atomic (Silverblue, Kinoite, etc.) no están soportados."},
	"terminal":        {"Cannot open the default terminal. Configure your desktop terminal, TERMINAL, xdg-terminals.list, or the terminal array in config.json.", "No se pudo abrir la terminal predeterminada. Configurá la terminal del escritorio, TERMINAL, xdg-terminals.list o el arreglo terminal en config.json."},
	"root":            {"Run fedora-update as your regular user; DNF will request administrator privileges when needed.", "Ejecutá fedora-update con tu usuario habitual; DNF pedirá permisos de administrador cuando los necesite."},
	"transaction":     {"DNF and Flatpak will show the final transaction and ask for confirmation again.", "DNF y Flatpak mostrarán la transacción final y volverán a pedir confirmación."},
}
