package controllers_test

import (
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/google/uuid"
)

// --- Helpers ---

const accountPath = "/api/v1/account"

var emailTokenPattern = regexp.MustCompile(`/account\?email=([A-Za-z0-9_-]+)`)

// species adds a species with a default and an alternative variety.
func (s *AccountTestSuite) species(name string) models.PokemonSpecies {
	name += "-" + uuid.NewString()
	// Explicit IDs: other suites insert theirs, which leaves the sequences behind.
	id := uint(1_000_000 + rand.IntN(1_000_000_000))
	species := models.PokemonSpecies{ID: id, Name: name}
	s.Require().NoError(models.DB.Create(&species).Error)
	varieties := []models.Pokemon{
		{ID: id, Name: name + "-mega", PokemonSpeciesId: species.ID, SpriteUrl: "/mega.png"},
		{ID: id + 1, Name: name, PokemonSpeciesId: species.ID, SpriteUrl: "/default.png", IsDefault: true},
	}
	s.Require().NoError(models.DB.Create(&varieties).Error)
	s.T().Cleanup(func() {
		models.DB.Where("pokemon_species_id = ?", species.ID).Delete(&models.Pokemon{})
		models.DB.Delete(&species)
	})
	return species
}

// newEmail returns a second address and removes whatever a test leaves at it.
func (s *AccountTestSuite) newEmail() string {
	email := "new-" + s.email
	s.T().Cleanup(func() {
		models.DB.Where("email = ?", email).Delete(&models.User{})
		models.DB.Where("email = ?", email).Delete(&models.Subscriber{})
	})
	return email
}

// changeEmail asks for a new address and returns the emailed token.
func (s *AccountTestSuite) changeEmail(session *http.Cookie, email, password string) string {
	r := s.do(http.MethodPost, accountPath+"/email", models.ChangeEmailRequest{Email: email, Password: password}, session)
	s.Require().Equal(http.StatusAccepted, r.code, r.body)
	s.Equal(email, r.account(s).PendingEmail)
	s.Equal(s.email, r.account(s).Email, "nothing changes until the link is used")
	sent := s.sender.Sent()
	msg := sent[len(sent)-1]
	s.Equal(email, msg.To)
	match := emailTokenPattern.FindStringSubmatch(msg.Text)
	s.Require().NotNil(match, msg.Text)
	return match[1]
}

func (s *AccountTestSuite) confirmEmail(session *http.Cookie, token string) accountResult {
	return s.do(http.MethodPost, accountPath+"/email/confirm", models.ConfirmEmailRequest{Token: token}, session)
}

// --- Tests: profile ---

func (s *AccountTestSuite) TestProfile() {
	session := s.signUp("pikachu-123")
	got := s.account(session)
	s.Empty(got.DisplayName)
	s.Nil(got.Avatar)
	s.Nil(got.Favorite)

	avatar, favorite := s.species("pikachu"), s.species("eevee")
	r := s.do(http.MethodPut, accountPath+"/profile", models.ProfileRequest{
		DisplayName: "  Ash  ", AvatarSpeciesID: &avatar.ID, FavoriteSpeciesID: &favorite.ID,
	}, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	got = s.account(session)
	s.Equal(r.account(s), got, "the response is the saved account")
	s.Equal("Ash", got.DisplayName)
	s.Equal(&models.ProfilePokemon{ID: avatar.ID, Name: avatar.Name, SpriteURL: "/default.png"}, got.Avatar)
	s.Equal(favorite.ID, got.Favorite.ID)

	// The same Pokémon can be both, and a species that is gone reads as unset.
	r = s.do(http.MethodPut, accountPath+"/profile",
		models.ProfileRequest{AvatarSpeciesID: &avatar.ID, FavoriteSpeciesID: &avatar.ID}, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.Equal(r.account(s).Avatar, r.account(s).Favorite)
	models.DB.Where("pokemon_species_id = ?", avatar.ID).Delete(&models.Pokemon{})
	models.DB.Delete(&avatar)
	s.Nil(s.account(session).Avatar)

	r = s.do(http.MethodPut, accountPath+"/profile", models.ProfileRequest{}, session)
	s.Equal(http.StatusOK, r.code)
	s.Nil(s.account(session).Favorite)
}

func (s *AccountTestSuite) TestProfileValidation() {
	session := s.signUp("pikachu-123")
	missing := uint(2_000_000_000)
	for _, req := range []models.ProfileRequest{
		{DisplayName: strings.Repeat("é", 41)},
		{DisplayName: "Ash\nKetchum"},
		{AvatarSpeciesID: &missing},
		{FavoriteSpeciesID: &missing},
	} {
		r := s.do(http.MethodPut, accountPath+"/profile", req, session)
		s.Equal(http.StatusBadRequest, r.code, r.body)
	}
	r := s.do(http.MethodPut, accountPath+"/profile", models.ProfileRequest{DisplayName: strings.Repeat("é", 40)}, session)
	s.Equal(http.StatusOK, r.code, "the limit counts characters, not bytes")
}

// --- Tests: password ---

func (s *AccountTestSuite) TestChangePassword() {
	session := s.signUp("pikachu-123")
	other := s.do(http.MethodPost, accountPath+"/login", models.LoginRequest{Email: s.email, Password: "pikachu-123"}, nil).session()

	change := func(current, next string) accountResult {
		return s.do(http.MethodPut, accountPath+"/password",
			models.ChangePasswordRequest{CurrentPassword: current, NewPassword: next}, session)
	}
	s.Equal(http.StatusUnauthorized, change("wrong-password", "raichu-456").code)
	s.Equal(http.StatusUnauthorized, change("", "raichu-456").code)
	s.Equal(http.StatusBadRequest, change("pikachu-123", "short").code)
	r := change("pikachu-123", "raichu-456")
	s.Require().Equal(http.StatusOK, r.code, r.body)

	s.account(session) // This browser stays signed in.
	s.Equal(http.StatusUnauthorized, s.do(http.MethodGet, accountPath, nil, other).code, "other browsers are signed out")
	r = s.do(http.MethodPost, accountPath+"/login", models.LoginRequest{Email: s.email, Password: "raichu-456"}, nil)
	s.Equal(http.StatusOK, r.code)
}

func (s *AccountTestSuite) TestPasswordlessAccountSetsAPasswordThenUnlinks() {
	f := s.withProviders()
	session := s.oauthSignIn(f, "google")

	unlink := func(provider string) accountResult {
		return s.do(http.MethodDelete, accountPath+"/identities/"+provider, nil, session)
	}
	s.Equal(http.StatusNotFound, unlink("github").code)
	r := unlink("google")
	s.Equal(http.StatusConflict, r.code, "it would leave no way to sign in")
	s.Contains(r.message(s), "Set a password first")

	r = s.do(http.MethodPut, accountPath+"/password", models.ChangePasswordRequest{NewPassword: "pikachu-123"}, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.True(r.account(s).HasPassword)

	r = unlink("google")
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.Empty(r.account(s).Providers)
}

func (s *AccountTestSuite) TestUnlinkOneOfTwoProviders() {
	f := s.withProviders()
	session := s.oauthSignIn(f, "google")
	s.link(f, session, "")
	r := s.do(http.MethodDelete, accountPath+"/identities/google", nil, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.Equal([]string{"github"}, r.account(s).Providers)
	s.Equal(http.StatusConflict, s.do(http.MethodDelete, accountPath+"/identities/github", nil, session).code)
}

// --- Tests: linking a provider while signed in ---

// startLink asks to link GitHub to the signed-in account.
func (s *AccountTestSuite) startLink(session *http.Cookie, password string) *httptest.ResponseRecorder {
	req, _ := http.NewRequest(http.MethodPost, accountPath+"/identities/github",
		strings.NewReader(`{"password":"`+password+`"}`))
	req.Host = "poke.example.com"
	req.Header.Set("Content-Type", "application/json")
	if session != nil {
		req.AddCookie(session)
	}
	w := httptest.NewRecorder()
	s.router.ServeHTTP(w, req)
	return w
}

// link runs a linking flow from the settings page.
func (s *AccountTestSuite) link(f *fakeProvider, session *http.Cookie, password string) redirect {
	w := s.startLink(session, password)
	s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	var response models.LinkProviderResponse
	s.Require().NoError(json.Unmarshal(w.Body.Bytes(), &response))
	location, err := url.Parse(response.URL)
	s.Require().NoError(err)
	f.challenge = location.Query().Get("code_challenge")
	return s.browse(accountPath+"/oauth/github/callback?code=good-code&state="+location.Query().Get("state"),
		w.Result().Cookies()[0], session)
}

func (s *AccountTestSuite) TestLinkProviderWithAnotherAddress() {
	f := s.withProviders()
	session := s.signUp("pikachu-123")
	f.email, f.verified = "elsewhere-"+s.email, false
	r := s.link(f, session, "pikachu-123")
	s.Equal("tab=settings", r.location.RawQuery)
	sent := s.sender.Sent()
	s.Equal("A new sign-in was added to your PokeDB account", sent[len(sent)-1].Subject)
	s.Equal([]string{"github"}, s.account(session).Providers)

	// The login now signs in to this account, whatever its address.
	s.Equal(s.email, s.account(s.oauthSignIn(f, "github")).Email)
}

func (s *AccountTestSuite) TestLinkProviderRefusals() {
	f := s.withProviders()
	other := "other-" + s.email
	s.T().Cleanup(func() { models.DB.Where("email = ?", other).Delete(&models.User{}) })
	f.email = other
	s.oauthSignIn(f, "github")

	session := s.signUp("pikachu-123")
	s.Equal("taken", s.link(f, session, "pikachu-123").location.Query().Get("oauthError"))
	s.Empty(s.account(session).Providers)

	s.Equal(http.StatusUnauthorized, s.startLink(nil, "").Code, "linking needs a session")
	s.Equal(http.StatusUnauthorized, s.startLink(session, "").Code, "and the password")
	s.Equal(http.StatusUnauthorized, s.startLink(session, "wrong-password").Code)
}

// --- Tests: email address ---

func (s *AccountTestSuite) TestChangeEmail() {
	session := s.signUp("pikachu-123")
	s.do(http.MethodPut, accountPath+"/newsletter", models.NewsletterPreferenceRequest{Subscribed: true}, session)
	email := s.newEmail()

	for _, req := range []models.ChangeEmailRequest{
		{Email: email, Password: "wrong-password"}, {Email: email},
	} {
		s.Equal(http.StatusUnauthorized, s.do(http.MethodPost, accountPath+"/email", req, session).code)
	}
	for _, address := range []string{"nonsense", strings.ToUpper(s.email)} {
		r := s.do(http.MethodPost, accountPath+"/email",
			models.ChangeEmailRequest{Email: address, Password: "pikachu-123"}, session)
		s.Equal(http.StatusBadRequest, r.code, r.body)
	}

	// An unused reset link in the old mailbox must not survive the change.
	s.do(http.MethodPost, accountPath+"/password-reset", models.EmailRequest{Email: s.email}, nil)
	reset, _ := s.lastLink()

	token := s.changeEmail(session, email, "pikachu-123")
	other := s.do(http.MethodPost, accountPath+"/login",
		models.LoginRequest{Email: s.email, Password: "pikachu-123"}, nil).session()
	s.Equal(http.StatusUnauthorized, s.confirmEmail(nil, token).code, "the link needs a session")
	var oldSub models.Subscriber
	s.Require().NoError(models.DB.Where("email = ?", s.email).Take(&oldSub).Error)
	r := s.confirmEmail(session, token)
	s.Require().Equal(http.StatusOK, r.code, r.body)

	got := s.account(session)
	s.Equal(email, got.Email)
	s.Empty(got.PendingEmail)
	s.Equal(models.NewsletterSubscribed, got.Newsletter, "the subscription moves along")
	var old int64
	models.DB.Model(&models.Subscriber{}).Where("email = ?", s.email).Count(&old)
	s.Zero(old)

	sent := s.sender.Sent()
	s.Equal(s.email, sent[len(sent)-1].To, "the old address is told")
	s.Equal("Your PokeDB email address changed", sent[len(sent)-1].Subject)

	s.Equal(http.StatusBadRequest, s.confirmEmail(session, token).code, "the link works once")
	s.Equal(http.StatusUnauthorized, s.do(http.MethodGet, accountPath, nil, other).code, "other browsers are signed out")
	var moved models.Subscriber
	s.Require().NoError(models.DB.Where("email = ?", email).Take(&moved).Error)
	s.NotEqual(oldSub.UnsubscribeToken, moved.UnsubscribeToken, "old unsubscribe links stop working")
	r = s.do(http.MethodPost, accountPath+"/password", models.SetPasswordRequest{Token: reset, Password: "stolen-123"}, nil)
	s.Equal(http.StatusBadRequest, r.code)
}

func (s *AccountTestSuite) TestChangeEmailToATakenAddress() {
	session := s.signUp("pikachu-123")
	email := s.newEmail()
	now := time.Now()
	taken := models.User{Email: email, EmailVerifiedAt: &now}
	s.Require().NoError(models.DB.Create(&taken).Error)

	token := s.changeEmail(session, email, "pikachu-123")
	s.Equal(http.StatusConflict, s.confirmEmail(session, token).code)
	s.Equal(s.email, s.account(session).Email)
	s.Empty(s.account(session).PendingEmail, "the link can't work, so nothing is pending")

	// An unfinished sign-up never proved the address, so it gives way.
	s.Require().NoError(models.DB.Model(&taken).Update("email_verified_at", nil).Error)
	token = s.changeEmail(session, email, "pikachu-123")
	s.Equal(http.StatusOK, s.confirmEmail(session, token).code)
	s.Equal(email, s.account(session).Email)
}

func (s *AccountTestSuite) TestChangeEmailLinkExpires() {
	session := s.signUp("pikachu-123")
	token := s.changeEmail(session, s.newEmail(), "pikachu-123")
	models.DB.Model(&models.User{}).Where("email = ?", s.email).
		Update("email_token_expires_at", time.Now().Add(-time.Minute))
	s.Empty(s.account(session).PendingEmail, "an expired change isn't pending")
	s.Equal(http.StatusGone, s.confirmEmail(session, token).code)
	s.Equal(http.StatusBadRequest, s.confirmEmail(session, "").code)
}

func (s *AccountTestSuite) TestChangeEmailKeepsTheConfirmedSubscription() {
	for _, tc := range []struct {
		name     string
		from, to models.SubscriberStatus
		want     models.NewsletterState
	}{
		{"only the new address", "", models.SubscriberConfirmed, models.NewsletterSubscribed},
		{"new address confirmed", models.SubscriberUnsubscribed, models.SubscriberConfirmed, models.NewsletterSubscribed},
		{"old address confirmed", models.SubscriberConfirmed, models.SubscriberPending, models.NewsletterSubscribed},
		{"neither confirmed", models.SubscriberUnsubscribed, models.SubscriberPending, models.NewsletterUnsubscribed},
	} {
		s.Run(tc.name, func() {
			s.SetupTest()
			session := s.signUp("pikachu-123")
			email := s.newEmail()
			for address, status := range map[string]models.SubscriberStatus{s.email: tc.from, email: tc.to} {
				if status != "" {
					s.Require().NoError(models.DB.Create(&models.Subscriber{
						Email: address, Status: status, UnsubscribeToken: uuid.NewString(),
					}).Error)
				}
			}
			s.Require().Equal(http.StatusOK, s.confirmEmail(session, s.changeEmail(session, email, "pikachu-123")).code)
			s.Equal(tc.want, s.account(session).Newsletter)
		})
	}
}

func (s *AccountTestSuite) TestPasswordChangeAndCancelDropAPendingAddress() {
	session := s.signUp("pikachu-123")
	email := s.newEmail()

	token := s.changeEmail(session, email, "pikachu-123")
	r := s.do(http.MethodDelete, accountPath+"/email", struct{}{}, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.Empty(r.account(s).PendingEmail)
	s.Equal(http.StatusBadRequest, s.confirmEmail(session, token).code)

	token = s.changeEmail(session, email, "pikachu-123")
	r = s.do(http.MethodPut, accountPath+"/password",
		models.ChangePasswordRequest{CurrentPassword: "pikachu-123", NewPassword: "raichu-456"}, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.Empty(r.account(s).PendingEmail)
	s.Equal(http.StatusBadRequest, s.confirmEmail(session, token).code)

	token = s.changeEmail(session, email, "raichu-456")
	s.do(http.MethodPost, accountPath+"/password-reset", models.EmailRequest{Email: s.email}, nil)
	reset, _ := s.lastLink()
	r = s.do(http.MethodPost, accountPath+"/password", models.SetPasswordRequest{Token: reset, Password: "pichu-789"}, nil)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.Equal(http.StatusBadRequest, s.confirmEmail(r.session(), token).code)
}

// --- Tests: export ---

func (s *AccountTestSuite) TestExport() {
	f := s.withProviders()
	password := s.signUp("pikachu-123")
	session := s.oauthSignIn(f, "google")
	s.do(http.MethodPut, accountPath+"/newsletter", models.NewsletterPreferenceRequest{Subscribed: true}, session)
	s.do(http.MethodPut, accountPath+"/profile", models.ProfileRequest{DisplayName: "Ash"}, session)
	var sub models.Subscriber
	s.Require().NoError(models.DB.Where("email = ?", s.email).Take(&sub).Error)
	week := time.Date(3000, 1, 6, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 7*rand.IntN(1_000_000))
	issue := models.NewsletterIssue{WeekStart: week, PokemonSpeciesID: 1, Subject: "Meet Pikachu", Content: []byte(`{}`)}
	s.Require().NoError(models.DB.Create(&issue).Error)
	s.T().Cleanup(func() { models.DB.Delete(&issue) })
	s.Require().NoError(models.DB.Create(&models.NewsletterDelivery{
		IssueID: issue.ID, SubscriberID: sub.ID, SentAt: time.Now(),
	}).Error)
	s.T().Cleanup(func() { models.DB.Where("issue_id = ?", issue.ID).Delete(&models.NewsletterDelivery{}) })

	r := s.do(http.MethodGet, accountPath+"/export", nil, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	var export models.AccountExport
	s.Require().NoError(json.Unmarshal([]byte(r.body), &export))
	s.Equal(s.email, export.Email)
	s.Equal("Ash", export.DisplayName)
	s.Len(export.Sessions, 2)
	if s.Len(export.Providers, 1) {
		s.Equal("google", export.Providers[0].Provider)
		s.False(export.Providers[0].LinkedAt.IsZero())
	}
	s.Equal(models.NewsletterSubscribed, export.Newsletter.Status)
	if s.Len(export.Newsletter.Deliveries, 1) {
		s.Equal("Meet Pikachu", export.Newsletter.Deliveries[0].Subject)
		s.Equal(week.Format(time.DateOnly), export.Newsletter.Deliveries[0].WeekStart)
	}

	var user models.User
	s.Require().NoError(models.DB.Where("email = ?", s.email).Take(&user).Error)
	for _, secret := range []string{user.PasswordHash, session.Value, password.Value, sub.UnsubscribeToken, "argon2id"} {
		s.NotContains(r.body, secret, "no secrets in the export")
	}
	s.Equal(http.StatusUnauthorized, s.do(http.MethodGet, accountPath+"/export", nil, nil).code)
}
