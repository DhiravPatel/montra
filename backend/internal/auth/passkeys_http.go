package auth

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/httpx"
)

type passkeyOptionsBody struct {
	Email string `json:"email,omitempty" maxLength:"320" doc:"Optional hint: limits the request to that account's passkeys. Leave empty for the browser's own list of passkeys for this site"`
}

type passkeyAssertionBody struct {
	ChallengeID string         `json:"challenge_id" minLength:"16" maxLength:"128" doc:"From POST /auth/passkey/options"`
	Credential  map[string]any `json:"credential" doc:"The PublicKeyCredential from navigator.credentials.get() in its JSON form (toJSON())"`
}

func (b *passkeyAssertionBody) input() *PasskeyAssertionInput {
	if b == nil {
		return nil
	}
	return &PasskeyAssertionInput{ChallengeID: b.ChallengeID, Credential: b.Credential}
}

type passkeyLoginBody struct {
	ChallengeID string         `json:"challenge_id" minLength:"16" maxLength:"128" doc:"From POST /auth/passkey/options"`
	Credential  map[string]any `json:"credential" doc:"The PublicKeyCredential from navigator.credentials.get() in its JSON form (toJSON())"`
	DeviceName  string         `json:"device_name,omitempty" maxLength:"120"`
}

type passkeyRegisterBody struct {
	ChallengeID string         `json:"challenge_id" minLength:"16" maxLength:"128" doc:"From POST /me/passkeys/registration-options"`
	Credential  map[string]any `json:"credential" doc:"The PublicKeyCredential from navigator.credentials.create() in its JSON form (toJSON())"`
	Nickname    string         `json:"nickname" minLength:"1" maxLength:"60" doc:"A name the person recognises, e.g. “Work laptop”"`
}

type passkeyRenameBody struct {
	Nickname string `json:"nickname" minLength:"1" maxLength:"60"`
}

func (s *Service) passkeyRoutes(api huma.API, tag, meTag string, authRate func(huma.Operation) huma.Operation) {
	httpx.Public(api, httpx.Errs(authRate(httpx.Op("auth-passkey-options", http.MethodPost, "/auth/passkey/options",
		"Start a passkey sign-in (or, with a session, a passkey re-authentication): assertion options", tag)), http.StatusConflict),
		func(ctx context.Context, in *struct{ Body *passkeyOptionsBody }) (*httpx.Response[PasskeyOptions], error) {
			email := ""
			if in.Body != nil {
				email = in.Body.Email
			}
			out, err := s.BeginPasskeyLogin(ctx, email)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *out), nil
		})

	httpx.Public(api, httpx.Errs(authRate(httpx.Op("auth-passkey-login", http.MethodPost, "/auth/passkey",
		"Sign in with a passkey (counts as two-step verified)", tag)), http.StatusUnauthorized, http.StatusForbidden),
		func(ctx context.Context, in *struct{ Body passkeyLoginBody }) (*authOutput, error) {
			res, iss, err := s.FinishPasskeyLogin(ctx, PasskeyAssertionInput{ChallengeID: in.Body.ChallengeID, Credential: in.Body.Credential}, in.Body.DeviceName)
			if err != nil {
				return nil, err
			}
			return s.authResponse(ctx, res, iss), nil
		})

	httpx.Protected(api, httpx.Reauth(httpx.Op("me-passkeys-registration-options", http.MethodPost, "/me/passkeys/registration-options",
		"Start registering a passkey (creation options)", meTag)),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[PasskeyOptions], error) {
			out, err := s.BeginPasskeyRegistration(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *out), nil
		})

	httpx.Protected(api, httpx.Created(httpx.Reauth(httpx.Op("me-passkeys-register", http.MethodPost, "/me/passkeys",
		"Finish registering a passkey", meTag))),
		func(ctx context.Context, in *struct{ Body passkeyRegisterBody }) (*httpx.Response[PasskeyDTO], error) {
			out, err := s.FinishPasskeyRegistration(ctx, in.Body.ChallengeID, in.Body.Credential, in.Body.Nickname)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *out), nil
		})

	httpx.Protected(api, httpx.Op("me-passkeys-list", http.MethodGet, "/me/passkeys", "List passkeys", meTag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]PasskeyDTO], error) {
			list, err := s.ListPasskeys(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, list), nil
		})

	httpx.Protected(api, httpx.Op("me-passkeys-rename", http.MethodPatch, "/me/passkeys/{id}", "Rename a passkey", meTag),
		func(ctx context.Context, in *struct {
			ID   uuid.UUID `path:"id"`
			Body passkeyRenameBody
		}) (*httpx.Response[PasskeyDTO], error) {
			out, err := s.RenamePasskey(ctx, in.ID, in.Body.Nickname)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *out), nil
		})

	httpx.Protected(api, httpx.Reauth(httpx.Op("me-passkeys-delete", http.MethodDelete, "/me/passkeys/{id}", "Remove a passkey", meTag)),
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"id"`
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.DeletePasskey(ctx, in.ID); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
}
