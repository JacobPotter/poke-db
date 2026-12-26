package accounts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/newsletter"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// --- Config: limits and errors ---

// MaxDisplayNameLength bounds a display name in characters.
const MaxDisplayNameLength = 40

var (
	// ErrInvalidName means the display name is too long or has control characters.
	ErrInvalidName = fmt.Errorf("accounts: display name must be at most %d characters", MaxDisplayNameLength)
	// ErrUnknownPokemon means a chosen species doesn't exist.
	ErrUnknownPokemon = errors.New("accounts: unknown Pokémon")
	// ErrSameEmail means the new address is the one the account already has.
	ErrSameEmail = errors.New("accounts: already the account's address")
	// ErrEmailTaken means another account has the new address.
	ErrEmailTaken = errors.New("accounts: address belongs to another account")
	// ErrNotLinked means the account has no login from this provider.
	ErrNotLinked = errors.New("accounts: provider isn't linked")
	// ErrWrongAccount means the emailed link belongs to another account.
	ErrWrongAccount = errors.New("accounts: link belongs to another account")
	// ErrLastSignIn means unlinking would leave no way to sign in.
	ErrLastSignIn = errors.New("accounts: last way to sign in")
)

// --- Logic: profile ---

// SetProfile replaces the display name, avatar and favorite Pokémon.
func (s *Service) SetProfile(ctx context.Context, user models.User, req models.ProfileRequest) (models.User, error) {
	name := strings.TrimSpace(req.DisplayName)
	if utf8.RuneCountInString(name) > MaxDisplayNameLength || strings.ContainsFunc(name, unicode.IsControl) {
		return user, ErrInvalidName
	}
	db := s.db.WithContext(ctx)
	var ids []uint
	for _, id := range []*uint{req.AvatarSpeciesID, req.FavoriteSpeciesID} {
		if id != nil && !slices.Contains(ids, *id) {
			ids = append(ids, *id)
		}
	}
	if len(ids) > 0 {
		var found int64
		if err := db.Model(&models.PokemonSpecies{}).Where("id IN ?", ids).Count(&found).Error; err != nil {
			return user, fmt.Errorf("accounts: check species: %w", err)
		}
		if int(found) != len(ids) {
			return user, ErrUnknownPokemon
		}
	}
	if err := db.Model(&user).Updates(map[string]any{
		"display_name":        name,
		"avatar_species_id":   req.AvatarSpeciesID,
		"favorite_species_id": req.FavoriteSpeciesID,
	}).Error; err != nil {
		return user, fmt.Errorf("accounts: save profile: %w", err)
	}
	user.DisplayName, user.AvatarSpeciesID, user.FavoriteSpeciesID = name, req.AvatarSpeciesID, req.FavoriteSpeciesID
	return user, nil
}

// profilePokemon returns the Pokémon chosen on a profile, by species ID, each
// with its default variety's sprite.
func (s *Service) profilePokemon(ctx context.Context, user models.User) (map[uint]*models.ProfilePokemon, error) {
	chosen := map[uint]*models.ProfilePokemon{}
	if user.AvatarSpeciesID == nil && user.FavoriteSpeciesID == nil {
		return chosen, nil
	}
	var rows []models.ProfilePokemon
	err := s.db.WithContext(ctx).Table("pokemon_species AS s").
		Select("DISTINCT ON (s.id) s.id, s.name, COALESCE(p.sprite_url, '') AS sprite_url").
		Joins("LEFT JOIN pokemons AS p ON p.pokemon_species_id = s.id").
		Where("s.id IN ?", []uint{deref(user.AvatarSpeciesID), deref(user.FavoriteSpeciesID)}).
		Order("s.id, p.is_default DESC, p.id").Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("accounts: load profile Pokémon: %w", err)
	}
	for i := range rows {
		chosen[rows[i].ID] = &rows[i]
	}
	return chosen, nil
}

// deref returns the species ID, or 0, which no species has.
func deref(id *uint) uint {
	if id == nil {
		return 0
	}
	return *id
}

// --- Logic: password ---

// confirmPassword checks the password of a signed-in account before a
// sensitive change. An account without a password passes: its session is the
// only proof it has.
func confirmPassword(user models.User, password string) error {
	if user.PasswordHash == "" {
		return nil
	}
	ok, err := passwordMatches(user.PasswordHash, password)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidCredentials
	}
	return nil
}

// noPendingEmail is the update that drops an address change, so its emailed
// link stops working.
func noPendingEmail() map[string]any {
	return map[string]any{
		"pending_email":          "",
		"email_token_hash":       "",
		"email_token_sent_at":    nil,
		"email_token_expires_at": nil,
	}
}

// ChangePassword sets a new password after checking the current one, or sets
// a first password on an account that has none. Every session except the one
// with sessionToken ends, a pending address change is dropped, and an unused
// emailed password link stops working.
func (s *Service) ChangePassword(
	ctx context.Context, user models.User, sessionToken string, req models.ChangePasswordRequest,
) (models.User, error) {
	if err := confirmPassword(user, req.CurrentPassword); err != nil {
		return user, err
	}
	if err := checkPassword(req.NewPassword); err != nil {
		return user, err
	}
	hash, err := hashPassword(req.NewPassword)
	if err != nil {
		return user, err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Matching the old hash makes a concurrent change or reset win.
		updates := noPendingEmail()
		maps.Copy(updates, map[string]any{
			"password_hash":             hash,
			"password_token_hash":       "",
			"password_token_sent_at":    nil,
			"password_token_expires_at": nil,
		})
		res := tx.Model(&models.User{}).Where("id = ? AND password_hash = ?", user.ID, user.PasswordHash).
			Updates(updates)
		if res.Error != nil {
			return fmt.Errorf("accounts: change password: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrInvalidCredentials
		}
		if err := tx.Where("user_id = ? AND token_hash <> ?", user.ID, hashToken(sessionToken)).
			Delete(&models.Session{}).Error; err != nil {
			return fmt.Errorf("accounts: end sessions: %w", err)
		}
		return nil
	})
	if err != nil {
		return user, err
	}
	user.PasswordHash, user.PendingEmail = hash, ""
	return user, nil
}

// --- Logic: email address ---

// CheckEmailChange checks the password and new address of a change request
// and returns the normalized address for SendEmailChange.
func (s *Service) CheckEmailChange(user models.User, req models.ChangeEmailRequest) (string, error) {
	email, err := newsletter.NormalizeEmail(req.Email)
	if err != nil {
		return "", err
	}
	if email == user.Email {
		return "", ErrSameEmail
	}
	return email, confirmPassword(user, req.Password)
}

// SendEmailChange emails a link to a new address that CheckEmailChange
// accepted. The account keeps its old address until the link is used. Whether
// the new address already has an account only comes out then, to whoever can
// read its mail.
func (s *Service) SendEmailChange(ctx context.Context, user models.User, email string) (models.User, error) {
	now := s.now().UTC()
	if email == user.PendingEmail && user.EmailTokenSentAt != nil && now.Sub(*user.EmailTokenSentAt) < EmailCooldown {
		return user, nil
	}
	token, err := newToken()
	if err != nil {
		return user, err
	}
	db := s.db.WithContext(ctx)
	if err := db.Model(&user).Updates(map[string]any{
		"pending_email":          email,
		"email_token_hash":       hashToken(token),
		"email_token_sent_at":    now,
		"email_token_expires_at": now.Add(ResetLinkTTL),
	}).Error; err != nil {
		return user, fmt.Errorf("accounts: save new address: %w", err)
	}
	expires := now.Add(ResetLinkTTL)
	user.PendingEmail, user.EmailTokenExpiresAt = email, &expires
	link := s.AccountURL(url.Values{"email": {token}})
	if err := s.mail.Send(ctx, s.linkMessage(email, link, linkChangeEmail)); err != nil {
		// Nothing went out, so there is nothing to wait for. This also lets the
		// person try again straight away.
		if clearErr := s.db.WithContext(context.WithoutCancel(ctx)).Model(&user).
			Updates(noPendingEmail()).Error; clearErr != nil {
			err = errors.Join(err, clearErr)
		}
		return user, fmt.Errorf("accounts: send %s email: %w", linkChangeEmail, err)
	}
	return user, nil
}

// CancelEmailChange drops a pending address change.
func (s *Service) CancelEmailChange(ctx context.Context, user models.User) (models.User, error) {
	if err := s.db.WithContext(ctx).Model(&user).Updates(noPendingEmail()).Error; err != nil {
		return user, fmt.Errorf("accounts: cancel address change: %w", err)
	}
	user.PendingEmail = ""
	return user, nil
}

// ConfirmEmailChange uses the token from a change-of-address email. The caller
// must be signed in to the account that asked: otherwise someone could put
// another person's address on their own account by getting them to click.
// Every session except the one with sessionToken ends, the newsletter
// subscription moves along, and the old address is told.
func (s *Service) ConfirmEmailChange(ctx context.Context, current models.User, sessionToken, token string) error {
	if token == "" {
		return ErrInvalidToken
	}
	now := s.now().UTC()
	var oldEmail string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user models.User
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("email_token_hash = ?", hashToken(token)).Take(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidToken
		}
		if err != nil {
			return fmt.Errorf("accounts: load user: %w", err)
		}
		if user.ID != current.ID {
			return ErrWrongAccount
		}
		if user.EmailTokenExpiresAt == nil || now.After(*user.EmailTokenExpiresAt) {
			return ErrTokenExpired
		}
		// An unfinished sign-up with the address has proved nothing, so it gives way.
		if err := tx.Where("email = ? AND email_verified_at IS NULL", user.PendingEmail).
			Delete(&models.User{}).Error; err != nil {
			return fmt.Errorf("accounts: delete unfinished sign-up: %w", err)
		}
		var taken int64
		if err := tx.Model(&models.User{}).Where("email = ?", user.PendingEmail).Count(&taken).Error; err != nil {
			return fmt.Errorf("accounts: check address: %w", err)
		}
		if taken > 0 {
			return ErrEmailTaken
		}
		oldEmail = user.Email
		if err := newsletter.MoveSubscriber(ctx, tx, user.Email, user.PendingEmail); err != nil {
			return err
		}
		// Links already sent to the old address stop working too.
		updates := noPendingEmail()
		maps.Copy(updates, map[string]any{
			"email":                     user.PendingEmail,
			"email_verified_at":         now,
			"password_token_hash":       "",
			"password_token_sent_at":    nil,
			"password_token_expires_at": nil,
		})
		if err := tx.Model(&user).Updates(updates).Error; err != nil {
			return fmt.Errorf("accounts: change address: %w", err)
		}
		if err := tx.Where("user_id = ? AND token_hash <> ?", user.ID, hashToken(sessionToken)).
			Delete(&models.Session{}).Error; err != nil {
			return fmt.Errorf("accounts: end sessions: %w", err)
		}
		return nil
	})
	if errors.Is(err, ErrEmailTaken) {
		// The link can't ever work, so stop showing it as pending.
		if clearErr := s.db.WithContext(ctx).Model(&current).Updates(noPendingEmail()).Error; clearErr != nil {
			return errors.Join(err, clearErr)
		}
	}
	if err != nil {
		return err
	}
	// The change is done; a failed notice must not undo it, and a client that
	// hangs up must not stop it.
	notice := s.linkMessage(oldEmail, s.baseURL.String(), linkEmailChanged)
	if err := s.mail.Send(context.WithoutCancel(ctx), notice); err != nil {
		slog.WarnContext(ctx, "address change notice failed", "error", err)
	}
	return nil
}

// --- Logic: linked providers ---

// StartLink begins an attempt to link a provider, after checking the password
// of an account that has one.
func (s *Service) StartLink(user models.User, provider, password string) (OAuthFlow, string, error) {
	if err := confirmPassword(user, password); err != nil {
		return OAuthFlow{}, "", err
	}
	flow, providerURL, err := s.StartOAuth(provider)
	flow.Link = true
	return flow, providerURL, err
}

// Unlink removes a provider from the account, unless it is the only way left
// to sign in.
func (s *Service) Unlink(ctx context.Context, user models.User, provider string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Lock the account so two requests can't each remove the other's fallback.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&user, user.ID).Error; err != nil {
			return fmt.Errorf("accounts: load user: %w", err)
		}
		var linked []string
		if err := tx.Model(&models.Identity{}).Where("user_id = ?", user.ID).
			Pluck("provider", &linked).Error; err != nil {
			return fmt.Errorf("accounts: load identities: %w", err)
		}
		if !slices.Contains(linked, provider) {
			return ErrNotLinked
		}
		other := func(p string) bool { return p != provider }
		if user.PasswordHash == "" && !slices.ContainsFunc(linked, other) {
			return ErrLastSignIn
		}
		if err := tx.Where("user_id = ? AND provider = ?", user.ID, provider).
			Delete(&models.Identity{}).Error; err != nil {
			return fmt.Errorf("accounts: unlink: %w", err)
		}
		return nil
	})
}

// --- Output: data export ---

// Export returns everything stored about the account except secrets.
func (s *Service) Export(ctx context.Context, user models.User) (models.AccountExport, error) {
	db := s.db.WithContext(ctx)
	pokemon, err := s.profilePokemon(ctx, user)
	if err != nil {
		return models.AccountExport{}, err
	}
	export := models.AccountExport{
		ExportedAt: s.now().UTC(), Email: user.Email, EmailVerifiedAt: user.EmailVerifiedAt,
		PendingEmail: user.PendingEmail, CreatedAt: user.CreatedAt, UpdatedAt: user.UpdatedAt,
		HasPassword: user.PasswordHash != "", DisplayName: user.DisplayName,
		Avatar: pokemon[deref(user.AvatarSpeciesID)], Favorite: pokemon[deref(user.FavoriteSpeciesID)],
		Providers: []models.ExportIdentity{}, Sessions: []models.ExportSession{},
	}
	if err := db.Model(&models.Identity{}).Select("provider, subject, email, created_at AS linked_at").
		Where("user_id = ?", user.ID).Order("created_at").Scan(&export.Providers).Error; err != nil {
		return export, fmt.Errorf("accounts: export identities: %w", err)
	}
	if err := db.Model(&models.Session{}).Select("created_at, expires_at").
		Where("user_id = ?", user.ID).Order("created_at").Scan(&export.Sessions).Error; err != nil {
		return export, fmt.Errorf("accounts: export sessions: %w", err)
	}
	export.Newsletter, err = newsletter.ExportSubscriber(ctx, s.db, user.Email)
	return export, err
}
