package ops

import (
	"regexp"
	"strings"
)

type uaRule struct {
	name string
	re   *regexp.Regexp
}

// A ordem importa: Edge, Opera e Samsung também anunciam "Chrome/", e quase todos anunciam "Safari/".
var browserRules = []uaRule{
	{"Edge", regexp.MustCompile(`(?:Edg|EdgA|EdgiOS)/(\d+)`)},
	{"Opera", regexp.MustCompile(`(?:OPR|OPiOS)/(\d+)`)},
	{"Samsung Internet", regexp.MustCompile(`SamsungBrowser/(\d+)`)},
	{"Firefox", regexp.MustCompile(`(?:Firefox|FxiOS)/(\d+)`)},
	{"Chrome", regexp.MustCompile(`(?:Chrome|CriOS)/(\d+)`)},
	{"Safari", regexp.MustCompile(`Version/(\d+)[.\d]* (?:Mobile/\S+ )?Safari/`)},
}

var (
	androidRe = regexp.MustCompile(`Android (\d+)`)
	iosRe     = regexp.MustCompile(`(?:iPhone|CPU) OS (\d+)`)
	macRe     = regexp.MustCompile(`Mac OS X (\d+)[_.](\d+)`)
)

// ParseUserAgent extrai navegador (com a versão principal) e sistema do user-agent, para exibição no painel
// (RF-5814). Não é detecção de segurança: o user-agent é informado pelo próprio navegador.
func ParseUserAgent(ua string) (browser, os string) {
	browser = "Desconhecido"
	for _, r := range browserRules {
		if m := r.re.FindStringSubmatch(ua); m != nil {
			browser = r.name + " " + m[1]
			break
		}
	}
	return browser, parseOS(ua)
}

func parseOS(ua string) string {
	switch {
	case strings.Contains(ua, "Windows NT 10.0"):
		return "Windows 10/11"
	case strings.Contains(ua, "Windows NT 6.3"):
		return "Windows 8.1"
	case strings.Contains(ua, "Windows NT 6.1"):
		return "Windows 7"
	case strings.Contains(ua, "Windows"):
		return "Windows"
	case strings.Contains(ua, "Android"):
		if m := androidRe.FindStringSubmatch(ua); m != nil {
			return "Android " + m[1]
		}
		return "Android"
	case strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad") || strings.Contains(ua, "iPod"):
		if m := iosRe.FindStringSubmatch(ua); m != nil {
			return "iOS " + m[1]
		}
		return "iOS"
	case strings.Contains(ua, "CrOS"):
		return "ChromeOS"
	case strings.Contains(ua, "Mac OS X"):
		if m := macRe.FindStringSubmatch(ua); m != nil {
			return "macOS " + m[1] + "." + m[2]
		}
		return "macOS"
	case strings.Contains(ua, "Linux"):
		return "Linux"
	default:
		return "Desconhecido"
	}
}
