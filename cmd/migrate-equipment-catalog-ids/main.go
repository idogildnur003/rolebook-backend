// Command migrate-equipment-catalog-ids rewrites stored references to
// equipment IDs that the catalog update removed, pointing them at their
// replacement catalog entries.
//
// It touches:
//   - players.inventory[].equipmentId (and the denormalised name / quantity)
//   - players.equipmentAssignments.{armor,weaponsArrowsThrowables,accessoriesConsumables}
//   - campaigns.disabledEquipment
//   - catalog_images (type "equipment"): the image override moves to the new id
//
// Dry run by default: it prints every change it would make. Pass -apply to
// write. Idempotent: once migrated, no old ids remain, so a re-run is a no-op.
//
//	MONGO_URI=... go run ./cmd/migrate-equipment-catalog-ids          # dry run
//	MONGO_URI=... go run ./cmd/migrate-equipment-catalog-ids -apply   # write
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/elad/rolebook-backend/internal/catalog"
	"github.com/elad/rolebook-backend/internal/model"
)

func main() {
	apply := flag.Bool("apply", false, "write changes (default is a dry run)")
	flag.Parse()

	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		log.Fatal("MONGO_URI required")
	}

	cat, err := catalog.Load()
	if err != nil {
		log.Fatalf("load catalog: %v", err)
	}
	if err := validateMappings(idMappings, func(id string) bool { return cat.GetEquipment(id) != nil }); err != nil {
		log.Fatal(err)
	}
	newName := func(id string) string { return cat.GetEquipment(id).Name }

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		log.Fatal(err)
	}
	defer client.Disconnect(ctx)
	db := client.Database("rolebook")

	mode := "DRY RUN"
	if *apply {
		mode = "APPLY"
	}
	fmt.Printf("== %s ==\n", mode)

	players, err := migratePlayers(ctx, db.Collection("players"), newName, *apply)
	if err != nil {
		log.Fatal(err)
	}
	campaigns, err := migrateCampaigns(ctx, db.Collection("campaigns"), *apply)
	if err != nil {
		log.Fatal(err)
	}
	images, err := migrateCatalogImages(ctx, db.Collection("catalog_images"), *apply)
	if err != nil {
		log.Fatal(err)
	}

	verb := "would update"
	if *apply {
		verb = "updated"
	}
	fmt.Printf("%s %d players, %d campaigns, %d catalog images\n", verb, players, campaigns, images)
}

// playerDoc holds only the fields this migration reads and rewrites.
type playerDoc struct {
	ID                   string                      `bson:"_id"`
	Name                 string                      `bson:"name"`
	Inventory            []model.PlayerInventoryItem `bson:"inventory"`
	EquipmentAssignments *model.EquipmentAssignments `bson:"equipmentAssignments"`
}

func migratePlayers(ctx context.Context, col *mongo.Collection, newName func(string) string, apply bool) (int, error) {
	cur, err := col.Find(ctx, bson.M{}, options.Find().SetProjection(bson.M{
		"name": 1, "inventory": 1, "equipmentAssignments": 1,
	}))
	if err != nil {
		return 0, err
	}
	defer cur.Close(ctx)

	updated := 0
	for cur.Next(ctx) {
		var p playerDoc
		if err := cur.Decode(&p); err != nil {
			return updated, err
		}

		set := bson.M{}
		inv, invChanges := rewriteInventory(p.Inventory, idMappings, newName)
		if len(invChanges) > 0 {
			set["inventory"] = inv
		}
		var asgChanges []string
		if a := p.EquipmentAssignments; a != nil {
			for _, f := range []struct {
				path string
				ids  []string
			}{
				{"equipmentAssignments.armor", a.Armor},
				{"equipmentAssignments.weaponsArrowsThrowables", a.WeaponsArrowsThrowables},
				{"equipmentAssignments.accessoriesConsumables", a.AccessoriesConsumables},
			} {
				ids, changes := rewriteIDList(f.ids, idMappings)
				if len(changes) > 0 {
					set[f.path] = ids
					for _, c := range changes {
						asgChanges = append(asgChanges, f.path+": "+c)
					}
				}
			}
		}
		if len(set) == 0 {
			continue
		}

		fmt.Printf("player %s (%s)\n", p.Name, p.ID)
		for _, c := range invChanges {
			fmt.Println("  inventory: " + c)
		}
		for _, c := range asgChanges {
			fmt.Println("  " + c)
		}
		if apply {
			if _, err := col.UpdateByID(ctx, p.ID, bson.M{"$set": set}); err != nil {
				return updated, fmt.Errorf("update player %s: %w", p.ID, err)
			}
		}
		updated++
	}
	return updated, cur.Err()
}

func migrateCampaigns(ctx context.Context, col *mongo.Collection, apply bool) (int, error) {
	cur, err := col.Find(ctx, bson.M{"disabledEquipment": bson.M{"$in": oldIDs(idMappings)}},
		options.Find().SetProjection(bson.M{"name": 1, "disabledEquipment": 1}))
	if err != nil {
		return 0, err
	}
	defer cur.Close(ctx)

	updated := 0
	for cur.Next(ctx) {
		var c struct {
			ID                string   `bson:"_id"`
			Name              string   `bson:"name"`
			DisabledEquipment []string `bson:"disabledEquipment"`
		}
		if err := cur.Decode(&c); err != nil {
			return updated, err
		}
		ids, changes := rewriteIDList(c.DisabledEquipment, idMappings)
		if len(changes) == 0 {
			continue
		}
		fmt.Printf("campaign %s (%s)\n", c.Name, c.ID)
		for _, ch := range changes {
			fmt.Println("  disabledEquipment: " + ch)
		}
		if apply {
			if _, err := col.UpdateByID(ctx, c.ID, bson.M{"$set": bson.M{"disabledEquipment": ids}}); err != nil {
				return updated, fmt.Errorf("update campaign %s: %w", c.ID, err)
			}
		}
		updated++
	}
	return updated, cur.Err()
}

// migrateCatalogImages moves each image override from "equipment:<old>" to
// "equipment:<new>". The S3 object is untouched; only the mapping moves. If
// the new id already has its own image, the old override is left in place and
// reported, so no uploaded image is silently dropped.
func migrateCatalogImages(ctx context.Context, col *mongo.Collection, apply bool) (int, error) {
	moved := 0
	for _, m := range idMappings {
		var img model.CatalogImage
		err := col.FindOne(ctx, bson.M{"_id": imageDocID(m.Old)}).Decode(&img)
		if errors.Is(err, mongo.ErrNoDocuments) {
			continue
		}
		if err != nil {
			return moved, err
		}
		n, err := col.CountDocuments(ctx, bson.M{"_id": imageDocID(m.New)})
		if err != nil {
			return moved, err
		}
		if n > 0 {
			fmt.Printf("catalog image %s: SKIPPED, %s already has an image (remove one by hand)\n", img.ID, imageDocID(m.New))
			continue
		}
		fmt.Printf("catalog image %s -> %s (key %s)\n", img.ID, imageDocID(m.New), img.ImageKey)
		if apply {
			img.ID = imageDocID(m.New)
			img.ItemID = m.New
			img.UpdatedAt = time.Now().UTC()
			if _, err := col.InsertOne(ctx, img); err != nil {
				return moved, fmt.Errorf("insert image %s: %w", img.ID, err)
			}
			if _, err := col.DeleteOne(ctx, bson.M{"_id": imageDocID(m.Old)}); err != nil {
				return moved, fmt.Errorf("delete image %s: %w", imageDocID(m.Old), err)
			}
		}
		moved++
	}
	return moved, nil
}

func imageDocID(itemID string) string {
	return string(model.CatalogImageEquipment) + ":" + itemID
}
