package newsletter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	pokemail "github.com/JacobPotter/poke-db/api/mail"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/refresh"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// fakeWriter answers with each reply in turn, repeating the last.
type fakeWriter struct {
	replies []Writeup
	err     error
	calls   int
	prompts []string
}

func (f *fakeWriter) Name() string { return "fake/tiny" }

func (f *fakeWriter) ChatJSON(_ context.Context, _, user string, _ json.RawMessage, out any) error {
	f.calls++
	f.prompts = append(f.prompts, user)
	if f.err != nil {
		return f.err
	}
	*out.(*Writeup) = f.replies[min(f.calls, len(f.replies))-1]
	return nil
}

var goodWriteup = Writeup{
	Headline:  "**Bulbasaur** blooms <script>alert(document.cookie)</script>",
	Intro:     "Bulbasaur carries a seed on its back from birth.",
	FunFacts:  []string{"It is 0.7 m tall.", "- It lives in grassland.", "Its best stats are Sp. Atk and Sp. Def.", "extra"},
	BattleTip: "Use its grass and poison typing to wear down water types.",
}

// isolatedService returns a service on a fresh database holding only the mock
// PokeAPI client's types and four species.
func isolatedService(t *testing.T) (*Service, *pokemail.MemorySender) {
	t.Helper()
	models.ConnectDatabase()
	name := os.Getenv("DB_NAME") + "_newsletter_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	quoted := `"` + name + `"`
	require.NoError(t, models.DB.Exec("CREATE DATABASE "+quoted).Error)
	port := os.Getenv("DB_PORT")
	if port == "" {
		port = "5432"
	}
	db, err := gorm.Open(postgres.Open(fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=UTC",
		os.Getenv("DB_HOST"), os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"), name, port)), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		_ = models.DB.Exec("DROP DATABASE IF EXISTS " + quoted + " WITH (FORCE)").Error
	})
	require.NoError(t, models.MigrateAll(db))

	r := refresh.RefreshDB{DB: db, API: refresh.NewMockPokeAPIClient()}
	// Types reference each other, so sync them twice to resolve every link.
	for range 2 {
		for _, typeName := range []string{"grass", "poison", "fire", "water", "rock"} {
			if err := r.SyncType(typeName); err != nil && !errors.Is(err, refresh.ErrDependencyMissing) {
				require.NoError(t, err)
			}
		}
	}
	for _, species := range []string{"bulbasaur", "ivysaur", "venusaur", "charmander"} {
		require.NoError(t, r.SyncPokemon(species))
	}

	sender := &pokemail.MemorySender{}
	svc, err := NewService(db, sender, "https://poke.example.com")
	require.NoError(t, err)
	return svc, sender
}

func TestWeekStart(t *testing.T) {
	monday := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	for _, in := range []time.Time{
		monday,
		time.Date(2026, 12, 16, 15, 4, 5, 0, time.UTC),
		time.Date(2026, 12, 20, 23, 59, 0, 0, time.UTC),
		// Monday 01:00 in Tokyo is still Sunday in UTC.
		time.Date(2026, 12, 21, 1, 0, 0, 0, time.FixedZone("JST", 9*3600)),
	} {
		require.Equal(t, monday, WeekStart(in), in.String())
	}
}

func TestWriteupClean(t *testing.T) {
	seeds := []string{"Seed one is 0.7 m.", "Seed two is 318.", "Seed three."}
	known := knownNumbers("0.7 6.9 318 45 49")
	cleaned, err := goodWriteup.clean("Bulbasaur", seeds, known)
	require.NoError(t, err)
	require.Equal(t, "Bulbasaur blooms <script>alert(document.cookie)</script>", cleaned.Headline, "markdown is stripped; HTML is escaped later")
	require.Equal(t, []string{"It is 0.7 m tall.", "It lives in grassland.", "Its best stats are Sp. Atk and Sp. Def."}, cleaned.FunFacts)

	cleaned, err = Writeup{Intro: "Hi.", FunFacts: []string{"One."}}.clean("Pikachu", seeds, known)
	require.NoError(t, err)
	require.Equal(t, "Meet Pikachu!", cleaned.Headline)
	require.Equal(t, []string{"One.", "Seed two is 318.", "Seed three."}, cleaned.FunFacts, "missing facts fall back to seeds")

	// Invented numbers: facts fall back to their seed, the tip is dropped,
	// and "1,000" isn't mistaken for 1.
	cleaned, err = Writeup{
		Headline:  "Swims at 80 km/h!",
		Intro:     "A fish 🐟 of 0.70 m.",
		FunFacts:  []string{"It swims at 80 km/h.", "It weighs 1,000 kg.", "It is 6.9 kg."},
		BattleTip: "Hit it 3 times.",
	}.clean("Basculin", seeds, known)
	require.NoError(t, err)
	require.Equal(t, "Meet Basculin!", cleaned.Headline)
	require.Equal(t, "A fish of 0.70 m.", cleaned.Intro, "emoji are removed")
	require.Equal(t, []string{"Seed one is 0.7 m.", "Seed two is 318.", "It is 6.9 kg."}, cleaned.FunFacts)
	require.Empty(t, cleaned.BattleTip)

	_, err = Writeup{Intro: "It is 12 m long.", FunFacts: []string{"a"}}.clean("x", seeds, known)
	require.ErrorContains(t, err, "intro cites 12")
	_, err = Writeup{Headline: "x", FunFacts: []string{"a"}}.clean("x", seeds, known)
	require.ErrorContains(t, err, "intro")
	_, err = Writeup{Intro: "x", FunFacts: []string{" ", ""}}.clean("x", nil, known)
	require.ErrorContains(t, err, "fun facts")

	long := tidy(strings.Repeat("Pokémon ", 40), 50)
	require.LessOrEqual(t, len(long), 50+len("…"))
	require.True(t, strings.HasSuffix(long, "Pokémon…"), long)
}

func TestHabitatName(t *testing.T) {
	for slug, want := range map[string]string{
		"waters-edge":   "water's edge",
		"rough-terrain": "rough terrain",
		"grassland":     "grassland",
		"":              "",
	} {
		require.Equal(t, want, habitatName(slug), slug)
	}
}

func TestFactSeeds(t *testing.T) {
	facts := Facts{PromptFacts: PromptFacts{
		Name: "Bulbasaur", HeightM: 0.7, WeightKg: 6.9, Habitat: "grassland", Generation: "Generation I",
		BaseStats: models.BaseStats{HP: 45, Attack: 49, Defense: 49, SpecialAttack: 65, SpecialDefense: 65, Speed: 45},
		StatTotal: 318, Types: []string{"grass", "poison"},
		Abilities: []Ability{{Name: "Overgrow"}, {Name: "Chlorophyll", Hidden: true}},
	}}
	require.Equal(t, []string{
		"Bulbasaur stands 0.7 m tall and weighs 6.9 kg.",
		"Its highest base stat is Sp. Atk at 65, out of a base stat total of 318.",
		"It lives in grassland habitats and was introduced in Generation I.",
	}, factSeeds(facts))

	facts.Habitat = "rare"
	require.Equal(t, "It is so rare that its habitat is a mystery, and it was introduced in Generation I.", factSeeds(facts)[2])

	facts.Habitat = ""
	require.Equal(t, "Its hidden ability is Chlorophyll.", factSeeds(facts)[2])
}

func TestWriteRetriesUnusableOutput(t *testing.T) {
	w := &fakeWriter{replies: []Writeup{{Headline: "x"}, {Intro: "It is 99 m tall.", FunFacts: []string{"a"}}, goodWriteup}}
	out, err := write(t.Context(), w, Facts{PromptFacts: PromptFacts{Name: "Bulbasaur", HeightM: 0.7}})
	require.NoError(t, err)
	require.Equal(t, 3, w.calls, "an empty intro and an invented number are both retried")
	require.Equal(t, goodWriteup.Intro, out.Intro)
	require.Contains(t, w.prompts[0], "1. Bulbasaur stands 0.7 m tall")

	w = &fakeWriter{replies: []Writeup{{}}}
	_, err = write(t.Context(), w, Facts{})
	require.ErrorContains(t, err, "no usable fact sheet")
	require.Equal(t, writeAttempts, w.calls)

	w = &fakeWriter{err: errors.New("ollama: HTTP 404: model not found")}
	_, err = write(t.Context(), w, Facts{})
	require.ErrorContains(t, err, "model not found")
	require.Equal(t, 1, w.calls, "the client already retried transport errors")
}

func TestLoadFacts(t *testing.T) {
	svc, _ := isolatedService(t)
	facts, err := svc.loadFacts(t.Context(), 1)
	require.NoError(t, err)
	require.Equal(t, "Bulbasaur", facts.Name)
	require.Equal(t, "Seed Pokémon", facts.Genus)
	require.Equal(t, "Generation I", facts.Generation)
	require.Equal(t, "grassland", facts.Habitat)
	require.Equal(t, []string{"grass", "poison"}, facts.Types)
	require.InDelta(t, 0.7, facts.HeightM, 0.001)
	require.InDelta(t, 6.9, facts.WeightKg, 0.001)
	require.Equal(t, 318, facts.StatTotal)
	require.Equal(t, []Ability{{Name: "Overgrow"}, {Name: "Chlorophyll", Hidden: true}}, facts.Abilities)
	require.Len(t, facts.FlavorTexts, 2)
	require.True(t, strings.HasPrefix(facts.ArtworkURL, "https://"), facts.ArtworkURL)
	require.Equal(t, "https://poke.example.com/pokemon/stats?pokemonId=1&pokemonName=bulbasaur", facts.PageURL)

	// The model sees the facts but no IDs or URLs.
	prompt, err := json.Marshal(facts.PromptFacts)
	require.NoError(t, err)
	require.NotContains(t, string(prompt), "https://")
	require.Contains(t, string(prompt), `"pokedex_entries"`)

	// Relative asset URLs become absolute for email clients.
	require.Equal(t, "https://poke.example.com/api/v1/assets/pokemon/1/a.png", svc.absoluteURL("/api/v1/assets/pokemon/1/a.png"))
}

func TestPickSpeciesSkipsRecentIssues(t *testing.T) {
	svc, _ := isolatedService(t)
	week := WeekStart(time.Now())
	for i, speciesID := range []uint{1, 2, 3} {
		require.NoError(t, svc.db.Create(&models.NewsletterIssue{
			WeekStart: week.AddDate(0, 0, -7*(i+1)), PokemonSpeciesID: speciesID, Subject: "s", Content: []byte("{}"),
		}).Error)
	}
	for range 5 {
		id, err := pickSpecies(t.Context(), svc.db)
		require.NoError(t, err)
		require.EqualValues(t, 4, id)
	}
	require.NoError(t, svc.db.Create(&models.NewsletterIssue{
		WeekStart: week.AddDate(0, 0, -28), PokemonSpeciesID: 4, Subject: "s", Content: []byte("{}"),
	}).Error)
	_, err := pickSpecies(t.Context(), svc.db)
	require.ErrorIs(t, err, ErrNoCandidates)
}

func subscribe(t *testing.T, svc *Service, email string, status models.SubscriberStatus) models.Subscriber {
	t.Helper()
	sub := models.Subscriber{Email: email, Status: status, UnsubscribeToken: "unsub-" + email}
	require.NoError(t, svc.db.Create(&sub).Error)
	return sub
}

func TestEnsureIssueAndSendAreIdempotent(t *testing.T) {
	svc, sender := isolatedService(t)
	ash := subscribe(t, svc, "ash@example.com", models.SubscriberConfirmed)
	misty := subscribe(t, svc, "misty@example.com", models.SubscriberConfirmed)
	subscribe(t, svc, "brock@example.com", models.SubscriberPending)
	subscribe(t, svc, "gary@example.com", models.SubscriberUnsubscribed)

	writer := &fakeWriter{replies: []Writeup{goodWriteup}}
	week := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	issue, err := svc.EnsureIssue(t.Context(), week, writer)
	require.NoError(t, err)
	require.Equal(t, "2026-12-14", issue.WeekStart.Format(time.DateOnly))
	require.Equal(t, "fake/tiny", issue.Model, "the issue records which model wrote it")
	require.Equal(t, 1, writer.calls)

	again, err := svc.EnsureIssue(t.Context(), week.AddDate(0, 0, 3), writer)
	require.NoError(t, err)
	require.Equal(t, issue.ID, again.ID, "same week, same issue")
	require.Equal(t, 1, writer.calls, "the model runs once per week")

	// Misty's mail server rejects the first attempt.
	failing := &failOnce{MemorySender: sender, failFor: misty.Email}
	svc.mail = failing
	report, err := svc.SendIssue(t.Context(), issue, 0)
	require.ErrorContains(t, err, fmt.Sprintf("subscriber %d", misty.ID))
	require.NotContains(t, err.Error(), misty.Email, "errors stay free of addresses")
	require.Equal(t, SendReport{Sent: 1, Failed: 1}, report)

	report, err = svc.SendIssue(t.Context(), issue, 0)
	require.NoError(t, err)
	require.Equal(t, SendReport{Sent: 1}, report, "only the failed recipient is retried")
	report, err = svc.SendIssue(t.Context(), issue, 0)
	require.NoError(t, err)
	require.Equal(t, SendReport{}, report)

	sent := sender.Sent()
	require.Len(t, sent, 2)
	require.Equal(t, []string{ash.Email, misty.Email}, []string{sent[0].To, sent[1].To})
	var deliveries int64
	require.NoError(t, svc.db.Model(&models.NewsletterDelivery{}).Count(&deliveries).Error)
	require.EqualValues(t, 2, deliveries)

	msg := sent[0]
	require.True(t, msg.Bulk)
	require.Contains(t, msg.Subject, ", the ")
	require.Equal(t, "<https://poke.example.com/api/v1/newsletter/unsubscribe?token=unsub-ash%40example.com>", msg.Headers["List-Unsubscribe"])
	require.Contains(t, msg.HTML, "https://poke.example.com/newsletter?unsubscribe=unsub-ash%40example.com")
	require.NotContains(t, msg.HTML, "<script>", "model output is escaped")
	require.Contains(t, msg.HTML, "&lt;script&gt;")
	require.Contains(t, msg.Text, "FUN FACTS")
	require.Contains(t, msg.Text, "BASE STATS")

	// A test send uses the saved issue but records nothing.
	require.NoError(t, svc.SendTest(t.Context(), issue, "Oak@Example.com"))
	test := sender.Sent()[2]
	require.Equal(t, "oak@example.com", test.To)
	require.Empty(t, test.Headers)
	require.Contains(t, test.Text, "Unsubscribe: https://poke.example.com/newsletter\n")
	require.NoError(t, svc.db.Model(&models.NewsletterDelivery{}).Count(&deliveries).Error)
	require.EqualValues(t, 2, deliveries)
}

func TestEnsureIssueFailsWithoutCandidates(t *testing.T) {
	svc, _ := isolatedService(t)
	require.NoError(t, svc.db.Exec("UPDATE pokemon_species SET genus = ''").Error)
	_, err := svc.EnsureIssue(t.Context(), time.Now(), &fakeWriter{replies: []Writeup{goodWriteup}})
	require.ErrorIs(t, err, ErrNoCandidates)
}

// failOnce fails the first send to one address.
type failOnce struct {
	*pokemail.MemorySender
	failFor string
	failed  bool
}

func (f *failOnce) Send(ctx context.Context, msg pokemail.Message) error {
	if msg.To == f.failFor && !f.failed {
		f.failed = true
		return errors.New("smtp: sending: server replied 451")
	}
	return f.MemorySender.Send(ctx, msg)
}
