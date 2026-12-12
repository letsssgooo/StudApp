package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
)

const SessionCookie = "studapp_session"
const maxBodyBytes = 16 << 10

func SameOrigin(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			origins := r.Header.Values("Origin")
			if origin == "" || len(origins) != 1 || origins[0] != origin {
				WriteError(w, http.StatusForbidden, "Недопустимый источник запроса")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func Token(r *http.Request) string {
	cookie, err := r.Cookie(SessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func ReadJSON(w http.ResponseWriter, r *http.Request, body any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(body); err != nil || decoder.Decode(new(any)) != io.EOF {
		WriteError(w, http.StatusBadRequest, "Некорректные данные запроса")
		return false
	}
	return true
}

func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]string{"error": message})
}
