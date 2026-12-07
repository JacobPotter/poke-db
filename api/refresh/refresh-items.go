package refresh

import (
	"log"

	"github.com/JacobPotter/poke-db/api/models"
	"gorm.io/gorm/clause"
)

func (r RefreshDB) refreshItems() {

	var count int

	if r.Test {
		count = 50
	} else {
		count = 3000
	}

	resources, err := r.API.Resource("item", 0, count)
	if err != nil {
		log.Printf("Error getting resources: %v", err)
		return
	}

	items := make([]*models.Item, 0, len(resources.Results))

	log.Printf("Found %v items", len(resources.Results))

	log.Print("Processing items")

	for _, result := range resources.Results {
		clientItem, err := r.API.Item(result.Name)

		if err != nil {
			log.Printf("Error getting item: %v", err)
			continue
		}
		if clientItem.ID == 0 {
			log.Printf("Skipping item %q: empty response", result.Name)
			continue
		}
		items = append(items, &models.Item{
			GenericId: models.GenericId(uint(clientItem.ID)),
			Name:      clientItem.Name,
			SpriteUrl: clientItem.Sprites.Default,
		})

	}

	items = models.FilterDuplicates(items)
	if len(items) == 0 {
		return
	}

	tx := r.DB.Clauses(clause.OnConflict{
		UpdateAll: true,
	}).CreateInBatches(items, 50)

	if tx.Error != nil {
		log.Printf("Error with creating items: %v", tx.Error)
	}

	log.Printf("Created # of new items: %v", tx.RowsAffected)

}
