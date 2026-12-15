package controllers_test

import (
	"encoding/json"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/routes"
	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
	"github.com/stretchr/testify/suite"
	"net/http"
	"net/http/httptest"
	"testing"
)

type PokmemonTestSuite struct {
	suite.Suite
	router *gin.Engine
}

func (s *PokmemonTestSuite) SetupTest() {
	// Setup code before each test
	models.ConnectDatabase()
	s.router = routes.SetupRouter(models.DB.Debug(), nil, nil)

}

func TestPokemonSuite(t *testing.T) {
	// Run the test suite
	suite.Run(t, new(PokmemonTestSuite))
}

// TestPokemonHandler_ListPokemon tests the ListPokemon function of the PokemonHandler.
// It sets up a test environment, mocks the database connection, and expects a SELECT query to be executed.
// The function sends a GET request to the "/pokemon" route, and asserts that the response code is 200.
// Finally, it checks if all the expectations of the mock database were met.
func (s *PokmemonTestSuite) TestPokemonHandler_ListPokemon_Basic() {

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/pokemon", nil)

	s.router.ServeHTTP(w, req)

	var response models.ListPokemonResponse

	err := json.Unmarshal(w.Body.Bytes(), &response)

	s.Require().NoError(err)

	s.Equal(http.StatusOK, w.Code)
	s.NotEmpty(response.Pokemon)
	s.NotEmpty(response.Pokemon[0].Varieties)
}

func (s *PokmemonTestSuite) TestPokemonHandler_ListPokemon_Pagination() {

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/pokemon?page=2&pageSize=12", nil)

	s.router.ServeHTTP(w, req)

	var response models.ListPokemonResponse

	err := json.Unmarshal(w.Body.Bytes(), &response)

	s.Require().NoError(err)

	s.Equal(http.StatusOK, w.Code)
	s.NotEmpty(response.Pokemon)
}

func (s *PokmemonTestSuite) TestPokemonHandler_ListPokemon_Query_Name() {

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/pokemon?pokemonName=bulba", nil)

	s.router.ServeHTTP(w, req)

	var response models.ListPokemonResponse

	err := json.Unmarshal(w.Body.Bytes(), &response)

	s.Require().NoError(err)

	s.Equal(http.StatusOK, w.Code)
	s.NotEmpty(response.Pokemon)
}

func (s *PokmemonTestSuite) TestPokemonHandler_ListPokemon_Query_Type_ID() {

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/pokemon?pokemonTypeId=10", nil)

	s.router.ServeHTTP(w, req)

	var response models.ListPokemonResponse

	err := json.Unmarshal(w.Body.Bytes(), &response)

	s.Require().NoError(err)

	s.Equal(http.StatusOK, w.Code)
	s.NotEmpty(response.Pokemon)

}

// TestPokemonHandler_GetPokemon_Details checks that the detail endpoint returns
// varieties with abilities and flavor texts, which the list leaves out.
func (s *PokmemonTestSuite) TestPokemonHandler_GetPokemon_Details() {
	var species models.PokemonSpecies
	s.Require().NoError(models.DB.Preload("Varieties").First(&species, 1).Error)
	s.Require().NotEmpty(species.Varieties)
	varietyID := species.Varieties[0].ID
	s.Require().NoError(models.DB.Model(&species).Update("flavor_texts", pq.StringArray{"Test entry."}).Error)
	ability := models.PokemonAbility{PokemonID: varietyID, Slot: 99, Name: "test-ability", IsHidden: true}
	s.Require().NoError(models.DB.Create(&ability).Error)
	s.T().Cleanup(func() {
		models.DB.Model(&species).Update("flavor_texts", species.FlavorTexts)
		models.DB.Delete(&ability)
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/pokemon/1", nil)
	s.router.ServeHTTP(w, req)
	s.Require().Equal(http.StatusOK, w.Code)
	var got models.PokemonSpecies
	s.Require().NoError(json.Unmarshal(w.Body.Bytes(), &got))
	s.Equal([]string{"Test entry."}, []string(got.FlavorTexts))
	s.Require().NotEmpty(got.Varieties)
	s.NotNil(got.Varieties[0].PrimaryType)
	s.Contains(got.Varieties[0].Abilities, models.PokemonAbility{Slot: 99, Name: "test-ability", IsHidden: true})

	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/pokemon?pageSize=1", nil)
	s.router.ServeHTTP(w, req)
	s.Require().Equal(http.StatusOK, w.Code)
	var list models.ListPokemonResponse
	s.Require().NoError(json.Unmarshal(w.Body.Bytes(), &list))
	s.Require().NotEmpty(list.Pokemon)
	s.Empty(list.Pokemon[0].FlavorTexts)
}
