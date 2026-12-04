package ops

import (
	"net"
	"net/http"
	"os"
	"strings"
)

// TrustForwardedFromEnv diz se o X-Forwarded-For pode ser usado: só atrás de um proxy configurado (NGROK_URL ou
// PUBLIC_URL), como na ADR 0013 §4.
func TrustForwardedFromEnv() bool {
	return strings.TrimSpace(os.Getenv("NGROK_URL")) != "" || strings.TrimSpace(os.Getenv("PUBLIC_URL")) != ""
}

// ClientIP devolve o IP de quem fez a requisição. Com trustForwarded, usa a última entrada do X-Forwarded-For, a que o
// proxy confiável acrescentou (as anteriores podem ter vindo do próprio cliente); sem isso, o RemoteAddr.
func ClientIP(r *http.Request, trustForwarded bool) string {
	if trustForwarded {
		if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
			parts := strings.Split(xff[len(xff)-1], ",")
			if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
				return ip.String()
			}
		}
	}
	return remoteIP(r)
}

// IsLoopback diz se a requisição veio da própria máquina, sem passar por proxy (RF-5802, RF-5803). O túnel ngrok e o
// proxy do Vite chegam como loopback, mas com X-Forwarded-For, e por isso são recusados.
func IsLoopback(r *http.Request) bool {
	if len(r.Header.Values("X-Forwarded-For")) > 0 || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Real-Ip") != "" {
		return false
	}
	ip := net.ParseIP(remoteIP(r))
	return ip != nil && ip.IsLoopback()
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return host
}
