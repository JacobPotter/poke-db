package refresh

import (
	"log"

	"github.com/JacobPotter/poke-db/api/models"
	"gorm.io/gorm/clause"
)

func (r RefreshDB) refreshLocations() {

	var count int

	if r.Test {
		count = 2
	} else {
		count = 100
	}

	resources, err := r.API.Resource("region", 0, count)

	if err != nil {
		log.Printf("Error: %v", err)
		return
	}
	log.Printf("Found %v regions", len(resources.Results))

	regions := make([]*models.Region, 0, len(resources.Results))

	for _, result := range resources.Results {
		clientRegion, err := r.API.Region(result.Name)

		if err != nil {
			log.Printf("Error: %v", err)
			continue
		}

		if clientRegion.ID == 0 {
			log.Printf("Skipping region %q: empty response", result.Name)
			continue
		}

		locations := make([]models.Location, 0, len(clientRegion.Locations))

		for _, location := range clientRegion.Locations {

			clientLocation, err := r.API.Location(location.Name)

			if err != nil {
				log.Printf("Error: %v", err)
				continue
			}

			if clientLocation.ID == 0 {
				log.Printf("Skipping location %q: empty response", location.Name)
				continue
			}

			locations = append(locations, models.Location{
				ID:   uint(clientLocation.ID),
				Name: clientLocation.Name,
			})
		}
		regions = append(regions, &models.Region{
			ID:        uint(clientRegion.ID),
			Name:      clientRegion.Name,
			Locations: locations,
		})
	}

	if len(regions) == 0 {
		return
	}

	tx := r.DB.Clauses(clause.OnConflict{
		UpdateAll: true,
	}).Create(regions)

	if tx.Error != nil {
		log.Printf("Error with creating regions: %v", tx.Error)
	}

	log.Printf("Created # of new regions: %v", tx.RowsAffected)
}
