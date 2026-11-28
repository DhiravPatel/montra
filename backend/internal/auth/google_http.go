package auth

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"montra/backend/internal/platform/httpx"
)

type googleStartBody struct {
	Intent         string `json:"intent" enum:"sign_in,sign_up" doc:"sign_in: an existing linked account; sign_up: create an account when the email is new (consents below required)"`
	LoginHint      string `json:"login_hint,omitempty" maxLength:"320" doc:"Email to preselect at Google"`
	AcceptTerms    bool   `json:"accept_terms,omitempty" doc:"sign_up: must be true"`
	ConfirmAdult   bool   `json:"confirm_adult,omitempty" doc:"sign_up: confirms the minimum age policy"`
	TermsVersion   string `json:"terms_version,omitempty" maxLength:"40"`
	PrivacyVersion string `json:"privacy_version,omitempty" maxLength:"40"`
	Locale         string `json:"locale,omitempty" maxLength:"10" example:"en-IN"`
	Timezone       string `json:"timezone,omitempty" maxLength:"64" example:"Asia/Kolkata"`
	Currency       string `json:"currency,omitempty" pattern:"^[A-Z]{3}$" example:"INR"`
	Country        string `json:"country,omitempty" pattern:"^[A-Z]{2}$" example:"IN"`
}

type googleCallbackBody struct {
	Code       string `json:"code" minLength:"1" maxLength:"2048" doc:"The code query parameter Google appended to the callback URL"`
	State      string `json:"state" minLength:"16" maxLength:"128" doc:"The state query parameter (must be the one this client started)"`
	DeviceName string `json:"device_name,omitempty" maxLength:"120"`
}

type googleStartOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      httpx.Envelope[GoogleStart]
}

func (s *Service) googleStartOutput(ctx context.Context, start *GoogleStart) *googleStartOutput {
	out := &googleStartOutput{Body: httpx.Envelope[GoogleStart]{Data: *start, Meta: httpx.NewMeta(ctx)}}
	if httpx.Client(ctx).Kind == "web" {
		out.SetCookie = s.oauthCookie(start.State, oauthStateTTL)
	}
	return out
}

func (s *Service) googleRoutes(api huma.API, tag, meTag string, authRate func(huma.Operation) huma.Operation) {
	httpx.Public(api, httpx.Op("auth-providers", http.MethodGet, "/auth/providers", "Optional sign-in methods enabled in this deployment", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[ProvidersDTO], error) {
			return httpx.OK(ctx, s.Providers()), nil
		})

	httpx.Public(api, httpx.Errs(authRate(httpx.Op("auth-google-start", http.MethodPost, "/auth/google/start",
		"Start Continue with Google (404 when not configured)", tag)), http.StatusNotFound, http.StatusForbidden),
		func(ctx context.Context, in *struct{ Body googleStartBody }) (*googleStartOutput, error) {
			b := in.Body
			start, err := s.StartGoogle(ctx, GoogleStartInput(b))
			if err != nil {
				return nil, err
			}
			return s.googleStartOutput(ctx, start), nil
		})

	httpx.Public(api, httpx.Errs(authRate(httpx.Op("auth-google-callback", http.MethodPost, "/auth/google/callback",
		"Finish Continue with Google with the code and state from the callback URL", tag)),
		http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusGone),
		func(ctx context.Context, in *struct {
			Cookie string `cookie:"montra_oauth"`
			Body   googleCallbackBody
		}) (*authOutput, error) {
			res, iss, err := s.CompleteGoogle(ctx, in.Body.Code, in.Body.State, in.Cookie, in.Body.DeviceName)
			if err != nil {
				return nil, err
			}
			out := s.authResponse(ctx, res, iss)
			if httpx.Client(ctx).Kind == "web" {
				out.SetCookie = append(out.SetCookie, s.clearOAuthCookie()...)
			}
			return out, nil
		})

	httpx.Protected(api, httpx.Reauth(httpx.Errs(authRate(httpx.Op("me-identities-google-start", http.MethodPost, "/me/identities/google/start",
		"Start linking a Google account to this account (then POST /auth/google/callback)", meTag)), http.StatusNotFound)),
		func(ctx context.Context, _ *struct{}) (*googleStartOutput, error) {
			start, err := s.StartGoogleLink(ctx)
			if err != nil {
				return nil, err
			}
			return s.googleStartOutput(ctx, start), nil
		})

	httpx.Protected(api, httpx.Op("me-identities-list", http.MethodGet, "/me/identities", "List linked sign-in identities", meTag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]IdentityDTO], error) {
			list, err := s.ListIdentities(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, list), nil
		})

	httpx.Protected(api, httpx.Reauth(httpx.Op("me-identities-unlink", http.MethodDelete, "/me/identities/{provider}",
		"Unlink a sign-in identity (a password or passkey must remain)", meTag)),
		func(ctx context.Context, in *struct {
			Provider string `path:"provider" enum:"google"`
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.UnlinkIdentity(ctx, in.Provider); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
}
