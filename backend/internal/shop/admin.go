package shop

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"

	"vendrix/backend/internal/audit"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/notify"
)

// AdminRoutes (7.7, 11.8): store settings ar translation owner/admin, credential shudhu owner (11.2); shop shudhu
// session theke (Rule 3).
func (h *Handlers) AdminRoutes(mux *http.ServeMux, staff httpx.Middleware) {
	admin := func(f http.HandlerFunc) http.Handler { return staff(httpx.RequireRole("owner", "admin")(f)) }
	mux.Handle("GET /api/admin/settings", admin(h.AdminSettings))
	mux.Handle("PUT /api/admin/settings/draft", admin(h.SaveDraft))
	mux.Handle("POST /api/admin/settings/publish", admin(h.Publish))
	mux.Handle("GET /api/admin/settings/history", admin(h.History))
	mux.Handle("POST /api/admin/settings/rollback", admin(h.Rollback))
	mux.Handle("POST /api/admin/settings/preview-token", admin(h.PreviewToken))
	mux.Handle("GET /api/admin/translations", admin(h.AdminTranslations))
	mux.Handle("PUT /api/admin/translations/{locale}/{key}", admin(h.SetTranslation))
	mux.Handle("DELETE /api/admin/translations/{locale}/{key}", admin(h.DeleteTranslation))
	owner := func(f http.HandlerFunc) http.Handler { return staff(httpx.RequireRole("owner")(f)) }
	mux.Handle("GET /api/admin/credentials", owner(h.Credentials))
	mux.Handle("PUT /api/admin/credentials/{provider}", owner(h.PutCredential))
}

// Credentials: GET /api/admin/credentials, shudhu kon gulo set ache.
func (h *Handlers) Credentials(w http.ResponseWriter, r *http.Request) {
	st, _ := httpx.StaffFrom(r.Context())
	items, err := credentialList(r.Context(), h.db, st.ShopID)
	h.reply(w, r, map[string]any{"items": items}, err)
}

// PutCredential: PUT /api/admin/credentials/{provider}, body-i secret JSON object; write-only. Body, ba parse er
// error (tate body er ongsho thake), log ba response e jay na.
func (h *Handlers) PutCredential(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if !slices.Contains(providers, provider) {
		h.reply(w, r, nil, sql.ErrNoRows)
		return
	}
	secret, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxSecret))
	if !bodyOK(w, r, err) {
		return
	}
	// {} o bad: kajer secret er upore faka bosh-to
	if len(secretObject(secret)) == 0 || checkSecret(provider, secret) != nil {
		h.reply(w, r, nil, invalidSettings{"secret": "invalid"})
		return
	}
	h.noContent(w, r, setCredential(r.Context(), h.db, h.credKey, by(r), provider, secret))
}

// AdminSettings: GET /api/admin/settings.
func (h *Handlers) AdminSettings(w http.ResponseWriter, r *http.Request) {
	st, _ := httpx.StaffFrom(r.Context())
	s, err := readSettings(r.Context(), h.db, st.ShopID)
	h.reply(w, r, map[string]any{"draft": s.draft, "published": s.published, "version": s.version, "updated_at": stamp(s.updatedAt)}, err)
}

// SaveDraft: PUT /api/admin/settings/draft {draft, updated_at}.
func (h *Handlers) SaveDraft(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Draft     json.RawMessage `json:"draft"`
		UpdatedAt string          `json:"updated_at"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := saveDraft(r.Context(), h.db, by(r), in.Draft, in.UpdatedAt)
	h.reply(w, r, res, err)
}

// Publish: POST /api/admin/settings/publish {updated_at}.
func (h *Handlers) Publish(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UpdatedAt string `json:"updated_at"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := publish(r.Context(), h.db, by(r), in.UpdatedAt)
	h.reply(w, r, res, err)
}

// History: GET /api/admin/settings/history.
func (h *Handlers) History(w http.ResponseWriter, r *http.Request) {
	st, _ := httpx.StaffFrom(r.Context())
	items, err := history(r.Context(), h.db, st.ShopID)
	h.reply(w, r, map[string]any{"items": items}, err)
}

// Rollback: POST /api/admin/settings/rollback {version, updated_at}.
func (h *Handlers) Rollback(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version   int    `json:"version"`
		UpdatedAt string `json:"updated_at"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := rollback(r.Context(), h.db, by(r), in.Version, in.UpdatedAt)
	h.reply(w, r, res, err)
}

// AdminTranslations: GET /api/admin/translations?locale= → override ar sms.* er Go default.
func (h *Handlers) AdminTranslations(w http.ResponseWriter, r *http.Request) {
	st, _ := httpx.StaffFrom(r.Context())
	locale := r.URL.Query().Get("locale")
	if !knownLocale(locale) {
		h.reply(w, r, nil, invalidSettings{"locale": "invalid"})
		return
	}
	t, err := translations(r.Context(), h.db, st.ShopID, locale)
	h.reply(w, r, map[string]any{"overrides": t, "sms_defaults": notify.SMSDefaults(locale)}, err)
}

// SetTranslation: PUT /api/admin/translations/{locale}/{key} {value}.
func (h *Handlers) SetTranslation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Value string `json:"value"`
	}
	if !decode(w, r, &in) {
		return
	}
	h.noContent(w, r, setTranslation(r.Context(), h.db, by(r), r.PathValue("locale"), r.PathValue("key"), in.Value))
}

// DeleteTranslation: DELETE /api/admin/translations/{locale}/{key}, default e ferot.
func (h *Handlers) DeleteTranslation(w http.ResponseWriter, r *http.Request) {
	h.noContent(w, r, deleteTranslation(r.Context(), h.db, by(r), r.PathValue("locale"), r.PathValue("key")))
}

func (h *Handlers) noContent(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		h.reply(w, r, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// by: audit er ke (session), kon shop, IP.
func by(r *http.Request) audit.Entry {
	st, _ := httpx.StaffFrom(r.Context())
	return audit.Entry{ShopID: st.ShopID, StaffID: st.ID, IP: httpx.IP(r.Context())}
}

// decode: body (DisallowUnknownFields); bhul hole 400, boro hole 413 (7.1).
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	return bodyOK(w, r, httpx.DecodeJSON(w, r, v))
}

// bodyOK: body porar error er response; err nil hole true.
func bodyOK(w http.ResponseWriter, r *http.Request, err error) bool {
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		httpx.WriteError(w, r, http.StatusRequestEntityTooLarge, httpx.ErrorBody{Code: "validation_failed"})
	case err != nil:
		httpx.WriteError(w, r, http.StatusBadRequest, httpx.ErrorBody{Code: "validation_failed", Fields: map[string]string{"body": "invalid"}})
	}
	return err == nil
}

// reply: admin er response (no-store) ba error.
func (h *Handlers) reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	var bad invalidSettings
	switch {
	case err == nil:
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, v)
	case errors.Is(err, errConflict):
		httpx.WriteError(w, r, http.StatusConflict, httpx.ErrorBody{Code: "settings_conflict"})
	case errors.As(err, &bad):
		httpx.WriteError(w, r, http.StatusBadRequest, httpx.ErrorBody{Code: "validation_failed", Fields: bad})
	case errors.Is(err, sql.ErrNoRows):
		httpx.WriteError(w, r, http.StatusNotFound, httpx.ErrorBody{Code: "not_found"})
	default:
		h.fail(w, r, err)
	}
}
