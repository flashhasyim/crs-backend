package seeders

import (
	"fmt"

	"github.com/CRS-Project/crs-backend/db/seeder/seeds"
	mylog "github.com/CRS-Project/crs-backend/internal/pkg/logger"
	"gorm.io/gorm"
)

func Seeding(db *gorm.DB) error {
	seeders := []func(*gorm.DB) error{
		seeds.SeederPackage,
		seeds.SeederUserDiscipline,
		seeds.SeederUser,
		// seeds.SeederDocument,
	}

	fmt.Println(mylog.ColorizeInfo("\n=========== Start Seeding ==========="))

	for _, seeder := range seeders {
		if err := seeder(db); err != nil {
			return fmt.Errorf("seeding failed: %w", err)
		}
	}

	fmt.Println(mylog.ColorizeInfo("=========== Seeding Completed ==========="))
	return nil
}
