package health

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// LiveHandler отдаёт liveness-пробу (/livez).
func (h *Health) LiveHandler() http.Handler {
	return probeHandler(probeLive, func(r *http.Request) Report { return h.Live(r.Context()) })
}

// ReadyHandler отдаёт readiness-пробу (/readyz).
func (h *Health) ReadyHandler() http.Handler {
	return probeHandler(probeReady, func(r *http.Request) Report { return h.Ready(r.Context()) })
}

// StartupHandler отдаёт startup-пробу (/startupz).
func (h *Health) StartupHandler() http.Handler {
	return probeHandler(probeStartup, func(*http.Request) Report { return h.startup() })
}

func probeHandler(probe string, report func(*http.Request) Report) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rep := report(r)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if rep.OK {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		if !r.URL.Query().Has("verbose") {
			if rep.OK {
				_, _ = fmt.Fprintln(w, "ok")
			} else {
				_, _ = fmt.Fprintln(w, "fail")
			}
			return
		}
		_, _ = fmt.Fprint(w, verbose(probe, rep))
	})
}

func verbose(probe string, rep Report) string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(rep.Checks)) {
		res := rep.Checks[name]
		opt := ""
		if res.Optional {
			opt = " (optional)"
		}
		if res.Err == nil {
			fmt.Fprintf(&b, "[+]%s ok%s\n", name, opt)
		} else {
			// Многострочная ошибка (errors.Join) не должна ломать построчный формат.
			msg := strings.ReplaceAll(res.Err.Error(), "\n", "; ")
			fmt.Fprintf(&b, "[-]%s failed%s: %s\n", name, opt, msg)
		}
	}
	if rep.OK {
		fmt.Fprintf(&b, "%s check passed\n", probe)
	} else {
		fmt.Fprintf(&b, "%s check failed\n", probe)
	}
	return b.String()
}
