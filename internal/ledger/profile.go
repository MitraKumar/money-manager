package ledger

import (
	"context"
	"errors"
	"strings"
	"time"
	_ "time/tzdata"

	"golang.org/x/text/currency"
)

var ErrOnboardingConflict = errors.New("onboarding already completed with different preferences")

type Preferences struct {
	Currency string
	Timezone string
}

type Profile struct {
	ID string
	Preferences
}

type ProfileStore interface {
	Profile(ctx context.Context, issuer, subject string) (Profile, error)
	CreateProfile(ctx context.Context, issuer, subject string, preferences Preferences) (Profile, error)
}

type Profiles struct {
	store ProfileStore
}

func NewProfiles(store ProfileStore) *Profiles {
	return &Profiles{store: store}
}

func (s *Profiles) Get(ctx context.Context, issuer, subject string) (Profile, error) {
	return s.store.Profile(ctx, issuer, subject)
}

func (s *Profiles) Complete(ctx context.Context, issuer, subject string, preferences Preferences) (Profile, error) {
	unit, err := currency.ParseISO(preferences.Currency)
	if err != nil || unit == (currency.Unit{}) || preferences.Currency != strings.ToUpper(preferences.Currency) {
		return Profile{}, &ValidationError{"currency", "must be a supported uppercase ISO 4217 currency code"}
	}
	if _, err := time.LoadLocation(preferences.Timezone); err != nil ||
		preferences.Timezone == "" || preferences.Timezone == "Local" {
		return Profile{}, &ValidationError{"timezone", "must be an IANA time zone"}
	}
	profile, err := s.store.CreateProfile(ctx, issuer, subject, preferences)
	if err == nil && profile.Preferences != preferences {
		return Profile{}, ErrOnboardingConflict
	}
	return profile, err
}
