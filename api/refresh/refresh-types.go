package refresh

import (
	"fmt"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/pokeapi-go/structs"
	"github.com/lib/pq"
	"gorm.io/gorm/clause"
	"log"
	"reflect"
)

func (r RefreshDB) refreshTypes() error {
	types, err := r.API.Resource("type", 0, 100)
	if err != nil {
		return fmt.Errorf("getting move types: %w", err)
	}

	moveTypes := make([]*models.MoveType, 0, len(types.Results))
	clientTypes := make([]*structs.Type, 0, len(types.Results))

	log.Printf("Found %d types", len(types.Results))

	for _, result := range types.Results {
		clientType, err := r.API.Type(result.Name)
		if err != nil {
			log.Printf("Error with getting type: %v", err)
			continue
		}
		if clientType.ID == 0 {
			log.Printf("Skipping type %q: empty response", result.Name)
			continue
		}

		clientTypes = append(clientTypes, &clientType)

		moveTypes = append(moveTypes, &models.MoveType{
			GenericId: models.GenericId(uint(clientType.ID)),
			Name:      clientType.Name,
			ImgUrl:    clientType.Sprites.GenerationViii.LegendsArceus.NameIcon,
		})
	}

	if len(moveTypes) == 0 {
		return fmt.Errorf("getting move types: none of %d could be fetched", len(types.Results))
	}

	log.Print("Creating moveTypes")

	moveTypes = models.FilterDuplicates(moveTypes)

	tx := r.DB.Clauses(clause.OnConflict{
		UpdateAll: true,
	}).Create(moveTypes)

	if tx.Error != nil {
		return fmt.Errorf("creating move types: %w", tx.Error)
	}

	log.Printf("Created # of new moveTypes: %v", tx.RowsAffected)

	for _, clientType := range clientTypes {

		doubleDamageTo := r.linkDamage(clientType.DamageRelations.DoubleDamageTo)
		halfDamageTo := r.linkDamage(clientType.DamageRelations.HalfDamageTo)
		noDamageTo := r.linkDamage(clientType.DamageRelations.NoDamageTo)
		doubleDamageFrom := r.linkDamage(clientType.DamageRelations.DoubleDamageFrom)
		halfDamageFrom := r.linkDamage(clientType.DamageRelations.HalfDamageFrom)
		noDamageFrom := r.linkDamage(clientType.DamageRelations.NoDamageFrom)

		if len(doubleDamageTo) > 0 {
			tx = r.DB.Model(&models.MoveType{}).Where("name = ?", clientType.Name).Update("double_damage_to", pq.Int64Array(doubleDamageTo))
			if tx.Error != nil {
				log.Printf("Error with updating damage modifiers: %v", tx.Error)
			}
		}
		if len(halfDamageTo) > 0 {
			tx = r.DB.Model(&models.MoveType{}).Where("name = ?", clientType.Name).Update("half_damage_to", pq.Int64Array(halfDamageTo))
			if tx.Error != nil {
				log.Printf("Error with updating damage modifiers: %v", tx.Error)
			}
		}
		if len(noDamageTo) > 0 {
			tx = r.DB.Model(&models.MoveType{}).Where("name = ?", clientType.Name).Update("no_damage_to", pq.Int64Array(noDamageTo))
			if tx.Error != nil {
				log.Printf("Error with updating damage modifiers: %v", tx.Error)
			}
		}
		if len(doubleDamageFrom) > 0 {
			tx = r.DB.Model(&models.MoveType{}).Where("name = ?", clientType.Name).Update("double_damage_from", pq.Int64Array(doubleDamageFrom))
			if tx.Error != nil {
				log.Printf("Error with updating damage modifiers: %v", tx.Error)
			}
		}
		if len(halfDamageFrom) > 0 {
			tx = r.DB.Model(&models.MoveType{}).Where("name = ?", clientType.Name).Update("half_damage_from", pq.Int64Array(halfDamageFrom))
			if tx.Error != nil {
				log.Printf("Error with updating damage modifiers: %v", tx.Error)
			}
		}
		if len(noDamageFrom) > 0 {
			tx = r.DB.Model(&models.MoveType{}).Where("name = ?", clientType.Name).Update("no_damage_from", pq.Int64Array(noDamageFrom))
			if tx.Error != nil {
				log.Printf("Error with updating damage modifiers: %v", tx.Error)
			}
		}
	}
	return nil
}

func (r RefreshDB) linkDamage(damageModifiers interface{}) []int64 {

	var links []DamageLink

	switch damageModifiers.(type) {
	case []DamageLink:
		links = damageModifiers.([]DamageLink)
	case []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}:
		for _, link := range damageModifiers.([]struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		}) {
			links = append(links, DamageLink{
				Name: link.Name,
				URL:  link.URL,
			})
		}
	case []interface{}:
		for _, link := range damageModifiers.([]interface{}) {

			switch link.(type) {
			case DamageLink:
				links = append(links, link.(DamageLink))
			case struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			}:
				links = append(links, DamageLink{
					Name: link.(struct {
						Name string `json:"name"`
						URL  string `json:"url"`
					}).Name,
					URL: link.(struct {
						Name string `json:"name"`
						URL  string `json:"url"`
					}).URL,
				})
			case map[string]interface{}:
				links = append(links, DamageLink{
					Name: link.(map[string]interface{})["name"].(string),
					URL:  link.(map[string]interface{})["url"].(string),
				})
			default:
				log.Printf("Unknown damage type: %v", reflect.TypeOf(link))
			}
		}
	default:
		log.Printf("Unknown damage type: %v", reflect.TypeOf(damageModifiers))
	}

	var damageColumn = make([]int64, len(links))

	for i, damageLink := range links {
		var linkType models.MoveType
		tx := r.DB.Model(models.MoveType{}).Where("name = ?", damageLink.Name).Select([]string{"id", "name"}).First(&linkType)

		if tx.Error != nil {
			log.Printf("Error with getting type: %v", tx.Error)
		}

		damageColumn[i] = int64(linkType.GenericId)
	}

	return damageColumn
}
